package tippecanoe

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/goccy/go-tippecanoe/encoding/geojson"
	"github.com/goccy/go-tippecanoe/geometry"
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

	if opts.MinZoom < 0 || opts.MinZoom > 30 {
		return fmt.Errorf("minzoom must be between 0 and 30")
	}

	if opts.MaxZoom < opts.MinZoom || opts.MaxZoom > 30 {
		return fmt.Errorf("maxzoom must be between minzoom and 30")
	}

	// Parse all input features and track layer info
	var features []*serial.Feature
	var minLon, minLat, maxLon, maxLat float64 = 180, 90, -180, -90

	// Track layer names (index -> name)
	layerNames := make([]string, 0)
	layerIndex := int64(0)
	unknownLayerCount := 0

	for _, input := range inputs {
		parsed, err := parseInput(input)
		if err != nil {
			return fmt.Errorf("failed to parse %s: %w", input, err)
		}

		// Derive layer name from input filename
		var layerName string
		if opts.LayerName != "" && opts.LayerName != "default" && len(inputs) == 1 {
			// Use explicit layer name only when there's a single input
			layerName = opts.LayerName
		} else {
			base := filepath.Base(input)
			layerName = strings.TrimSuffix(base, filepath.Ext(base))
		}

		// Sanitize layer name - replace invalid names with "unknownN"
		layerName = sanitizeLayerName(layerName, &unknownLayerCount)
		layerNames = append(layerNames, layerName)

		for j, pf := range parsed {
			sf := convertToSerial(&pf)
			sf.Layer = layerIndex // Assign layer index to feature
			sf.Seq = int64(j)     // Track original input order within layer
			sf.CalculateBBox()
			features = append(features, sf)

			// Update bounds
			// Note: In tile coordinates, Y increases downward (north to south)
			// So BBox[1] (min Y) is max lat, and BBox[3] (max Y) is min lat
			lon1, lat1 := geometry.TileToLonLat(sf.BBox[0], sf.BBox[1], 32)
			lon2, lat2 := geometry.TileToLonLat(sf.BBox[2], sf.BBox[3], 32)

			// Find actual min/max from both corners
			if lon1 < minLon {
				minLon = lon1
			}
			if lon2 < minLon {
				minLon = lon2
			}
			if lon1 > maxLon {
				maxLon = lon1
			}
			if lon2 > maxLon {
				maxLon = lon2
			}
			if lat1 < minLat {
				minLat = lat1
			}
			if lat2 < minLat {
				minLat = lat2
			}
			if lat1 > maxLat {
				maxLat = lat1
			}
			if lat2 > maxLat {
				maxLat = lat2
			}
		}
		layerIndex++
	}

	// Sort features by Hilbert index for better spatial locality (if any features exist)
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
		if err := generateTilesParallel(writer, tiles, features, layerNames, opts); err != nil {
			return err
		}
	} else {
		// Sequential tile generation
		if err := generateTilesSequential(writer, tiles, features, layerNames, opts); err != nil {
			return err
		}
	}

	// Collect per-layer statistics for tilestats
	layerStats := make(map[int64]*layerStat)
	for _, f := range features {
		stat, ok := layerStats[f.Layer]
		if !ok {
			stat = &layerStat{
				attributes: make(map[string]*attrType),
			}
			layerStats[f.Layer] = stat
		}
		stat.count++

		switch f.T {
		case int8(geometry.GeomTypePoint):
			stat.geomType = "Point"
		case int8(geometry.GeomTypeLine):
			stat.geomType = "LineString"
		case int8(geometry.GeomTypePolygon):
			stat.geomType = "Polygon"
		}

		for i, k := range f.FullKeys {
			at := stat.attributes[k]
			if at == nil {
				at = &attrType{
					values: make(map[string]any),
				}
				stat.attributes[k] = at
			}
			at.count++

			if i < len(f.FullValues) {
				v := f.FullValues[i]
				switch v.Type {
				case serial.ValueTypeString:
					at.hasString = true
					str := v.S
					if len(at.values) < 1000 { // Limit unique values
						// Use type prefix to distinguish "0" (string) from 0 (number)
						at.values["s:"+str] = str
					}
				case serial.ValueTypeDouble, serial.ValueTypeFloat,
					serial.ValueTypeInt, serial.ValueTypeUint, serial.ValueTypeSint:
					at.hasNumber = true
					// Convert to float32 to match tippecanoe's MVT encoding precision
					numVal := float64(float32(v.ToDouble()))
					// Track min/max
					if at.min == nil || numVal < *at.min {
						minCopy := numVal
						at.min = &minCopy
					}
					if at.max == nil || numVal > *at.max {
						maxCopy := numVal
						at.max = &maxCopy
					}
					// Add to values
					if len(at.values) < 1000 {
						// Use type prefix with float32 string representation
						// This ensures correct sorting (5.599999904632568 < "5.6" lexicographically)
						numStr := strconv.FormatFloat(numVal, 'g', -1, 64)
						at.values["n:"+numStr] = numVal
					}
				case serial.ValueTypeBool:
					at.hasBool = true
					boolVal := v.S == "true"
					if len(at.values) < 1000 {
						// Use type prefix for boolean values
						at.values["b:"+v.S] = boolVal
					}
				}
			}
		}
	}

	// Build JSON metadata with vector_layers and tilestats for all layers
	vectorLayerJSON := buildMultiLayerJSON(layerNames, opts.MinZoom, opts.MaxZoom, layerStats)

	// Write metadata
	name := opts.Name
	if name == "" {
		name = filepath.Base(opts.Output)
	}

	// Center calculation: use the midpoint of the bounding box
	centerLon := (minLon + maxLon) / 2
	centerLat := (minLat + maxLat) / 2

	metadata := &mbtiles.Metadata{
		Name:                       name,
		Description:                opts.Description,
		Version:                    2,
		Type:                       "overlay",
		Format:                     "pbf",
		MinZoom:                    opts.MinZoom,
		MaxZoom:                    opts.MaxZoom,
		MinLon:                     minLon,
		MinLat:                     minLat,
		MaxLon:                     maxLon,
		MaxLat:                     maxLat,
		CenterLon:                  centerLon,
		CenterLat:                  centerLat,
		CenterZoom:                 opts.MaxZoom,
		Attribution:                opts.Attribution,
		Generator:                  "go-tippecanoe",
		JSON:                       vectorLayerJSON,
		AntimeridianAdjustedBounds: fmt.Sprintf("%f,%f,%f,%f", minLon, minLat, maxLon, maxLat),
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

	// Handle ID - only set HasID if ID is a valid non-negative integer
	// Very large numbers that overflow are excluded (they become NaN or Inf)
	if pf.ID != nil {
		switch id := pf.ID.(type) {
		case float64:
			// Only use if it's a valid finite non-negative number
			if id >= 0 && id <= 18446744073709551615 && !math.IsInf(id, 0) && !math.IsNaN(id) {
				sf.ID = uint64(id)
				sf.HasID = true
			}
		case int:
			if id >= 0 {
				sf.ID = uint64(id)
				sf.HasID = true
			}
		case int64:
			if id >= 0 {
				sf.ID = uint64(id)
				sf.HasID = true
			}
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
			// For arrays, objects, etc. - serialize as JSON
			if jsonBytes, err := json.Marshal(v); err == nil {
				val = serial.NewStringVal(string(jsonBytes))
			} else {
				val = serial.NewStringVal(fmt.Sprintf("%v", v))
			}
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
func generateTilesSequential(writer *mbtiles.Writer, tiles []tile.TileID, features []*serial.Feature, layerNames []string, opts *Options) error {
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

		data, err := builder.BuildTileMultiLayer(id, tileFeatures, layerNames)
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
func generateTilesParallel(writer *mbtiles.Writer, tiles []tile.TileID, features []*serial.Feature, layerNames []string, opts *Options) error {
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
			ID:         id,
			Features:   tileFeatures,
			LayerNames: layerNames,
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

// vectorLayerJSON represents the JSON structure for vector layer metadata.
type vectorLayerJSON struct {
	VectorLayers []vectorLayer `json:"vector_layers"`
	Tilestats    tilestats     `json:"tilestats"`
}

type vectorLayer struct {
	ID          string            `json:"id"`
	Description string            `json:"description"`
	MinZoom     int               `json:"minzoom"`
	MaxZoom     int               `json:"maxzoom"`
	Fields      map[string]string `json:"fields"`
}

type tilestats struct {
	LayerCount int              `json:"layerCount"`
	Layers     []tilestatsLayer `json:"layers"`
}

type tilestatsLayer struct {
	Layer          string           `json:"layer"`
	Count          int              `json:"count"`
	Geometry       string           `json:"geometry"`
	AttributeCount int              `json:"attributeCount"`
	Attributes     []attributeEntry `json:"attributes"`
}

type attributeEntry struct {
	Attribute string `json:"attribute"`
	Count     int    `json:"count"`
	Type      string `json:"type"`
	Values    []any  `json:"values"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
}

// buildVectorLayerJSON builds the JSON metadata string with vector_layers and tilestats.
func buildVectorLayerJSON(layerName string, minZoom, maxZoom int, attributes map[string]bool, featureCount int, geomType string) string {
	// Build fields map (empty for no attributes)
	fields := make(map[string]string)
	for k := range attributes {
		fields[k] = "String"
	}

	// Build attributes list for tilestats
	attrList := make([]attributeEntry, 0, len(attributes))
	for k := range attributes {
		attrList = append(attrList, attributeEntry{
			Attribute: k,
			Type:      "string",
		})
	}

	result := vectorLayerJSON{
		VectorLayers: []vectorLayer{
			{
				ID:          layerName,
				Description: "",
				MinZoom:     minZoom,
				MaxZoom:     maxZoom,
				Fields:      fields,
			},
		},
		Tilestats: tilestats{
			LayerCount: 1,
			Layers: []tilestatsLayer{
				{
					Layer:          layerName,
					Count:          featureCount,
					Geometry:       geomType,
					AttributeCount: len(attributes),
					Attributes:     attrList,
				},
			},
		},
	}

	jsonBytes, err := json.Marshal(result)
	if err != nil {
		return ""
	}

	return string(jsonBytes)
}

// layerStat holds statistics for a single layer.
type layerStat struct {
	count      int
	geomType   string
	attributes map[string]*attrType // attribute name -> type info
}

// attrType tracks the type and statistics of an attribute across all features
type attrType struct {
	hasString bool
	hasNumber bool
	hasBool   bool
	count     int            // number of features with this attribute
	values    map[string]any // unique values (string key for dedup, any for actual value)
	min       *float64       // minimum numeric value
	max       *float64       // maximum numeric value
}

// getFieldType returns the field type name for vector_layers (capitalized).
func getFieldType(at *attrType) string {
	typeCount := 0
	if at.hasString {
		typeCount++
	}
	if at.hasNumber {
		typeCount++
	}
	if at.hasBool {
		typeCount++
	}

	if typeCount > 1 {
		return "Mixed"
	}
	if at.hasBool {
		return "Boolean"
	}
	if at.hasNumber {
		return "Number"
	}
	return "String"
}

// getTilestatsType returns the type name for tilestats (lowercase).
func getTilestatsType(at *attrType) string {
	typeCount := 0
	if at.hasString {
		typeCount++
	}
	if at.hasNumber {
		typeCount++
	}
	if at.hasBool {
		typeCount++
	}

	if typeCount > 1 {
		return "mixed"
	}
	if at.hasBool {
		return "boolean"
	}
	if at.hasNumber {
		return "number"
	}
	return "string"
}

// getTypeSortOrder returns a sort order for value type prefixes.
// string (s:) < number (n:) < bool (b:)
func getTypeSortOrder(typePrefix byte) int {
	switch typePrefix {
	case 's':
		return 0
	case 'n':
		return 1
	case 'b':
		return 2
	default:
		return 3
	}
}

// buildMultiLayerJSON builds the JSON metadata string for multiple layers.
func buildMultiLayerJSON(layerNames []string, minZoom, maxZoom int, layerStats map[int64]*layerStat) string {
	vectorLayers := make([]vectorLayer, 0, len(layerNames))
	tileLayers := make([]tilestatsLayer, 0, len(layerNames))

	for i, name := range layerNames {
		stat := layerStats[int64(i)]
		if stat == nil {
			continue
		}

		// Build fields map with correct type names (only include attributes with values)
		fields := make(map[string]string)
		for k, at := range stat.attributes {
			if len(at.values) > 0 {
				fields[k] = getFieldType(at)
			}
		}

		vectorLayers = append(vectorLayers, vectorLayer{
			ID:          name,
			Description: "",
			MinZoom:     minZoom,
			MaxZoom:     maxZoom,
			Fields:      fields,
		})

		// Build attributes list for tilestats (only include attributes with values)
		attrList := make([]attributeEntry, 0, len(stat.attributes))
		for k, at := range stat.attributes {
			// Skip attributes with no values
			if len(at.values) == 0 {
				continue
			}

			// Collect unique values with their type-prefixed keys for proper sorting
			type keyValue struct {
				key   string
				value any
			}
			kvs := make([]keyValue, 0, len(at.values))
			for key, v := range at.values {
				kvs = append(kvs, keyValue{key: key, value: v})
			}
			// Sort by key: this ensures proper ordering
			// Priority: string < number < bool for same base value (matches tippecanoe)
			sort.Slice(kvs, func(i, j int) bool {
				// Extract the base value (without type prefix) for comparison
				baseI := kvs[i].key[2:]
				baseJ := kvs[j].key[2:]
				if baseI != baseJ {
					return baseI < baseJ
				}
				// Same base value, sort by type: string (s:) < number (n:) < bool (b:)
				typeOrderI := getTypeSortOrder(kvs[i].key[0])
				typeOrderJ := getTypeSortOrder(kvs[j].key[0])
				return typeOrderI < typeOrderJ
			})

			values := make([]any, 0, len(kvs))
			for _, kv := range kvs {
				values = append(values, kv.value)
			}

			entry := attributeEntry{
				Attribute: k,
				Count:     len(values), // Count is the number of unique values
				Type:      getTilestatsType(at),
				Values:    values,
			}

			// Add min/max if any numeric values exist
			if at.hasNumber {
				entry.Min = at.min
				entry.Max = at.max
			}

			attrList = append(attrList, entry)
		}

		// Sort attributes alphabetically for deterministic output
		sort.Slice(attrList, func(i, j int) bool {
			return attrList[i].Attribute < attrList[j].Attribute
		})

		tileLayers = append(tileLayers, tilestatsLayer{
			Layer:          name,
			Count:          stat.count,
			Geometry:       stat.geomType,
			AttributeCount: len(attrList), // Only count attributes with values
			Attributes:     attrList,
		})
	}

	result := vectorLayerJSON{
		VectorLayers: vectorLayers,
		Tilestats: tilestats{
			LayerCount: len(vectorLayers),
			Layers:     tileLayers,
		},
	}

	jsonBytes, err := json.Marshal(result)
	if err != nil {
		return ""
	}

	return string(jsonBytes)
}

// sanitizeLayerName validates a layer name and replaces invalid names with "unknownN".
// A valid layer name must start with a letter or underscore, and contain only
// letters, digits, underscores, and hyphens.
func sanitizeLayerName(name string, unknownCount *int) string {
	if len(name) == 0 {
		result := fmt.Sprintf("unknown%d", *unknownCount)
		*unknownCount++
		return result
	}

	// Build sanitized name by removing invalid characters (matching tippecanoe behavior)
	var sanitized strings.Builder
	for i, r := range name {
		if i == 0 {
			// First character must be letter, underscore, or Unicode letter
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || r > 127 {
				sanitized.WriteRune(r)
			}
		} else {
			// Subsequent characters can be letter, digit, underscore, or Unicode (no hyphen)
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') || r == '_' || r > 127 {
				sanitized.WriteRune(r)
			}
		}
	}

	result := sanitized.String()
	if len(result) == 0 {
		result = fmt.Sprintf("unknown%d", *unknownCount)
		*unknownCount++
	}
	return result
}
