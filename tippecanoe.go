package tippecanoe

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/goccy/go-tippecanoe/geometry"
	"github.com/goccy/go-tippecanoe/encoding/geojson"
	"github.com/goccy/go-tippecanoe/mbtiles"
	"github.com/goccy/go-tippecanoe/serial"
	"github.com/goccy/go-tippecanoe/tile"
)

// Options configures the tile generation process.
type Options struct {
	// Output settings
	Output string // Output file path
	Force  bool   // Overwrite existing output

	// Zoom levels
	MinZoom int
	MaxZoom int

	// Layer settings
	LayerName string

	// Tile settings
	Extent     uint32
	Buffer     int64
	LineDetail int

	// Compression
	NoCompression bool

	// Attribution
	Attribution string
	Name        string
	Description string

	// Performance
	Parallel   bool // Enable parallel tile generation
	NumWorkers int  // Number of parallel workers (0 = auto)
}

// DefaultOptions returns default options for tile generation.
func DefaultOptions() *Options {
	return &Options{
		MinZoom:    0,
		MaxZoom:    14,
		LayerName:  "default",
		Extent:     tile.DefaultExtent,
		Buffer:     tile.DefaultBuffer,
		LineDetail: tile.DefaultLineDetail,
	}
}

// Generate generates vector tiles from the given input files.
func Generate(inputs []string, opts *Options) error {
	if opts == nil {
		opts = DefaultOptions()
	}

	// Validate options
	if opts.Output == "" {
		return fmt.Errorf("output path is required")
	}

	if opts.MinZoom < 0 || opts.MinZoom > 24 {
		return fmt.Errorf("minzoom must be between 0 and 24")
	}

	if opts.MaxZoom < opts.MinZoom || opts.MaxZoom > 24 {
		return fmt.Errorf("maxzoom must be between minzoom and 24")
	}

	// Parse all input features
	var features []*serial.Feature
	var minLon, minLat, maxLon, maxLat float64 = 180, 90, -180, -90

	for _, input := range inputs {
		parsed, err := parseInput(input)
		if err != nil {
			return fmt.Errorf("failed to parse %s: %w", input, err)
		}

		for _, pf := range parsed {
			sf := convertToSerial(&pf)
			sf.CalculateBBox()
			features = append(features, sf)

			// Update bounds
			lon1, lat1 := geometry.TileToLonLat(sf.BBox[0], sf.BBox[1], 32)
			lon2, lat2 := geometry.TileToLonLat(sf.BBox[2], sf.BBox[3], 32)
			if lon1 < minLon {
				minLon = lon1
			}
			if lat1 < minLat {
				minLat = lat1
			}
			if lon2 > maxLon {
				maxLon = lon2
			}
			if lat2 > maxLat {
				maxLat = lat2
			}
		}
	}

	if len(features) == 0 {
		return fmt.Errorf("no features found in input")
	}

	// Sort features by Hilbert index for better spatial locality
	for _, f := range features {
		cx := uint32((f.BBox[0] + f.BBox[2]) / 2 >> 1)
		cy := uint32((f.BBox[1] + f.BBox[3]) / 2 >> 1)
		f.Index = geometry.EncodeHilbert(cx, cy)
	}
	sort.Slice(features, func(i, j int) bool {
		return features[i].Index < features[j].Index
	})

	// Create output
	if opts.Force {
		_ = os.Remove(opts.Output)
	}

	writer, err := mbtiles.Open(opts.Output, opts.Force)
	if err != nil {
		return fmt.Errorf("failed to create output: %w", err)
	}
	defer func() { _ = writer.Close() }()

	// Build tile set
	tileSet := tile.NewTileSet(opts.MinZoom, opts.MaxZoom)
	for _, f := range features {
		tileSet.AddFeature(f)
	}

	// Generate tiles
	tiles := tileSet.GetTiles()

	if opts.Parallel {
		// Parallel tile generation
		if err := generateTilesParallel(writer, tiles, features, opts); err != nil {
			return err
		}
	} else {
		// Sequential tile generation
		if err := generateTilesSequential(writer, tiles, features, opts); err != nil {
			return err
		}
	}

	// Write metadata
	name := opts.Name
	if name == "" {
		name = filepath.Base(opts.Output)
	}

	metadata := &mbtiles.Metadata{
		Name:        name,
		Description: opts.Description,
		Version:     2,
		Type:        "overlay",
		Format:      "pbf",
		MinZoom:     opts.MinZoom,
		MaxZoom:     opts.MaxZoom,
		MinLon:      minLon,
		MinLat:      minLat,
		MaxLon:      maxLon,
		MaxLat:      maxLat,
		CenterLon:   (minLon + maxLon) / 2,
		CenterLat:   (minLat + maxLat) / 2,
		CenterZoom:  (opts.MinZoom + opts.MaxZoom) / 2,
		Attribution: opts.Attribution,
		Generator:   "go-tippecanoe",
	}

	if err := writer.WriteMetadata(metadata); err != nil {
		return fmt.Errorf("failed to write metadata: %w", err)
	}

	return nil
}

func parseInput(path string) ([]geojson.ParsedFeature, error) {
	ext := filepath.Ext(path)

	switch ext {
	case ".json", ".geojson":
		parser := geojson.NewParser(32)
		return parser.ParseFile(path)
	default:
		// Try as GeoJSON
		parser := geojson.NewParser(32)
		return parser.ParseFile(path)
	}
}

func convertToSerial(pf *geojson.ParsedFeature) *serial.Feature {
	sf := serial.NewFeature()
	sf.Geometry = pf.Geometry
	sf.T = int8(pf.GeomType)

	// Handle ID
	if pf.ID != nil {
		switch id := pf.ID.(type) {
		case float64:
			sf.ID = uint64(id)
			sf.HasID = true
		case int:
			sf.ID = uint64(id)
			sf.HasID = true
		case int64:
			sf.ID = uint64(id)
			sf.HasID = true
		case uint64:
			sf.ID = id
			sf.HasID = true
		}
	}

	// Convert properties
	for key, value := range pf.Properties {
		var val serial.Val
		switch v := value.(type) {
		case string:
			val = serial.NewStringVal(v)
		case float64:
			val = serial.NewDoubleVal(v)
		case int:
			val = serial.NewDoubleVal(float64(v))
		case bool:
			val = serial.NewBoolVal(v)
		case nil:
			val = serial.NewNullVal()
		default:
			val = serial.NewStringVal(fmt.Sprintf("%v", v))
		}
		sf.SetProperty(key, val)
	}

	return sf
}

// ParseGeoJSON parses GeoJSON from a reader and returns serial features.
func ParseGeoJSON(r io.Reader) ([]*serial.Feature, error) {
	parser := geojson.NewParser(32)
	parsed, err := parser.Parse(r)
	if err != nil {
		return nil, err
	}

	var features []*serial.Feature
	for i := range parsed {
		sf := convertToSerial(&parsed[i])
		sf.CalculateBBox()
		features = append(features, sf)
	}

	return features, nil
}

// generateTilesSequential generates tiles sequentially.
func generateTilesSequential(writer *mbtiles.Writer, tiles []tile.TileID, features []*serial.Feature, opts *Options) error {
	builder := tile.NewBuilder()
	builder.Extent = opts.Extent
	builder.Buffer = opts.Buffer
	builder.LineDetail = opts.LineDetail
	builder.Compress = !opts.NoCompression

	for _, id := range tiles {
		tileFeatures := tile.FeaturesForTile(features, id, opts.Buffer)
		if len(tileFeatures) == 0 {
			continue
		}

		data, err := builder.BuildTile(id, tileFeatures, opts.LayerName)
		if err != nil {
			return fmt.Errorf("failed to build tile %d/%d/%d: %w", id.Z, id.X, id.Y, err)
		}

		if err := writer.WriteTile(id.Z, id.X, id.Y, data); err != nil {
			return fmt.Errorf("failed to write tile %d/%d/%d: %w", id.Z, id.X, id.Y, err)
		}
	}

	return nil
}

// generateTilesParallel generates tiles in parallel.
func generateTilesParallel(writer *mbtiles.Writer, tiles []tile.TileID, features []*serial.Feature, opts *Options) error {
	// Build spatial index for faster feature lookups
	featureIndex := tile.NewFeatureIndex(features, 8)

	// Create jobs
	jobs := make([]tile.TileJob, 0, len(tiles))
	for _, id := range tiles {
		tileFeatures := featureIndex.FeaturesForTile(id, opts.Buffer)
		if len(tileFeatures) == 0 {
			continue
		}

		jobs = append(jobs, tile.TileJob{
			ID:        id,
			Features:  tileFeatures,
			LayerName: opts.LayerName,
		})
	}

	// Create parallel builder
	pb := tile.NewParallelBuilder(opts.NumWorkers)
	pb.Extent = opts.Extent
	pb.Buffer = opts.Buffer
	pb.LineDetail = opts.LineDetail
	pb.Compress = !opts.NoCompression

	// Process tiles in parallel
	for result := range pb.BuildTilesParallel(jobs) {
		if result.Err != nil {
			return fmt.Errorf("failed to build tile %d/%d/%d: %w",
				result.ID.Z, result.ID.X, result.ID.Y, result.Err)
		}

		if len(result.Data) > 0 {
			if err := writer.WriteTile(result.ID.Z, result.ID.X, result.ID.Y, result.Data); err != nil {
				return fmt.Errorf("failed to write tile %d/%d/%d: %w",
					result.ID.Z, result.ID.X, result.ID.Y, err)
			}
		}
	}

	return nil
}
