package main

import (
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/goccy/go-tippecanoe/mbtiles"
	"github.com/goccy/go-tippecanoe/mvt"
	"github.com/goccy/go-tippecanoe/pmtiles"
	flags "github.com/jessevdk/go-flags"
)

// Options defines command-line options for tile-join.
type Options struct {
	Output          string   `short:"o" long:"output" description:"Output file" required:"true"`
	Force           bool     `short:"f" long:"force" description:"Overwrite output file if it exists"`
	NoTileCompression bool   `short:"pC" long:"no-tile-compression" description:"Don't compress tiles"`
	MinZoom         int      `short:"z" long:"minimum-zoom" description:"Minimum zoom level" default:"-1"`
	MaxZoom         int      `short:"Z" long:"maximum-zoom" description:"Maximum zoom level" default:"-1"`
	KeepLayers      []string `short:"l" long:"layer" description:"Include only specified layer(s)"`
	ExcludeLayers   []string `short:"L" long:"exclude-layer" description:"Exclude specified layer(s)"`
	Quiet           bool     `short:"q" long:"quiet" description:"Quiet mode"`
	Inputs          struct {
		Files []string `positional-arg-name:"input" description:"Input MBTiles/PMTiles files"`
	} `positional-args:"yes" required:"yes"`
}

func main() {
	var opts Options
	parser := flags.NewParser(&opts, flags.Default)
	parser.Usage = "[OPTIONS] -o OUTPUT INPUT..."

	_, err := parser.Parse()
	if err != nil {
		if flagsErr, ok := err.(*flags.Error); ok && flagsErr.Type == flags.ErrHelp {
			os.Exit(0)
		}
		os.Exit(1)
	}

	if len(opts.Inputs.Files) == 0 {
		fmt.Fprintln(os.Stderr, "Error: no input files specified")
		os.Exit(1)
	}

	if err := run(opts); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(opts Options) error {
	// Check if output exists
	if !opts.Force {
		if _, err := os.Stat(opts.Output); err == nil {
			return fmt.Errorf("output file %s already exists (use -f to overwrite)", opts.Output)
		}
	} else {
		_ = os.Remove(opts.Output)
	}

	// Determine output format
	isPMTiles := pmtiles.HasSuffix(opts.Output)

	// Open all input files
	var readers []tileReader
	for _, input := range opts.Inputs.Files {
		reader, err := openReader(input)
		if err != nil {
			return fmt.Errorf("failed to open %s: %w", input, err)
		}
		readers = append(readers, reader)
		defer func() { _ = reader.Close() }()
	}

	if len(readers) == 0 {
		return fmt.Errorf("no valid input files")
	}

	// Get metadata from first input
	metadata, err := readers[0].GetMetadata()
	if err != nil {
		return fmt.Errorf("failed to get metadata: %w", err)
	}

	// Determine zoom range
	minZoom := opts.MinZoom
	maxZoom := opts.MaxZoom
	if minZoom < 0 {
		minZoom = 0
	}
	if maxZoom < 0 {
		maxZoom = 14
	}

	// Build layer filters
	keepLayers := make(map[string]bool)
	excludeLayers := make(map[string]bool)
	for _, l := range opts.KeepLayers {
		keepLayers[l] = true
	}
	for _, l := range opts.ExcludeLayers {
		excludeLayers[l] = true
	}

	// Collect all tile coordinates
	tileSet := make(map[string]bool)
	for _, reader := range readers {
		coords, err := reader.GetAllTileCoords()
		if err != nil {
			return fmt.Errorf("failed to get tile coordinates: %w", err)
		}
		for _, c := range coords {
			if c.Z >= minZoom && c.Z <= maxZoom {
				key := fmt.Sprintf("%d/%d/%d", c.Z, c.X, c.Y)
				tileSet[key] = true
			}
		}
	}

	if !opts.Quiet {
		fmt.Fprintf(os.Stderr, "Joining %d tiles from %d inputs\n", len(tileSet), len(readers))
	}

	// Create output writer
	if isPMTiles {
		return writePMTiles(opts, readers, tileSet, metadata, keepLayers, excludeLayers)
	}
	return writeMBTiles(opts, readers, tileSet, metadata, keepLayers, excludeLayers)
}

func writeMBTiles(opts Options, readers []tileReader, tileSet map[string]bool,
	metadata map[string]string, keepLayers, excludeLayers map[string]bool) error {

	writer, err := mbtiles.Open(opts.Output, opts.Force)
	if err != nil {
		return fmt.Errorf("failed to create output: %w", err)
	}
	defer func() { _ = writer.Close() }()

	// Write metadata
	meta := &mbtiles.Metadata{
		Name:    metadata["name"],
		Format:  "pbf",
		Version: 1,
	}
	if err := writer.WriteMetadata(meta); err != nil {
		return fmt.Errorf("failed to write metadata: %w", err)
	}

	// Process each tile
	processed := 0
	for key := range tileSet {
		var z, x, y int
		if _, err := fmt.Sscanf(key, "%d/%d/%d", &z, &x, &y); err != nil {
			continue
		}

		// Merge tiles from all readers
		mergedTile, err := mergeTiles(readers, z, x, y, keepLayers, excludeLayers)
		if err != nil {
			return fmt.Errorf("failed to merge tile %s: %w", key, err)
		}

		if mergedTile == nil {
			continue
		}

		// Encode and compress
		data, err := mergedTile.Encode()
		if err != nil {
			return fmt.Errorf("failed to encode tile %s: %w", key, err)
		}

		if !opts.NoTileCompression {
			data, err = gzipCompress(data)
			if err != nil {
				return fmt.Errorf("failed to compress tile %s: %w", key, err)
			}
		}

		if err := writer.WriteTile(z, x, y, data); err != nil {
			return fmt.Errorf("failed to write tile %s: %w", key, err)
		}

		processed++
		if !opts.Quiet && processed%1000 == 0 {
			fmt.Fprintf(os.Stderr, "  Processed %d tiles\r", processed)
		}
	}

	if !opts.Quiet {
		fmt.Fprintf(os.Stderr, "  Processed %d tiles\n", processed)
	}

	return nil
}

func writePMTiles(opts Options, readers []tileReader, tileSet map[string]bool,
	metadata map[string]string, keepLayers, excludeLayers map[string]bool) error {

	meta := pmtiles.Metadata{
		Name:   metadata["name"],
		Format: "pbf",
	}

	writer := pmtiles.NewWriter(opts.Output, meta)
	if opts.NoTileCompression {
		writer.SetCompression(false)
	}

	// Process each tile
	processed := 0
	for key := range tileSet {
		var z, x, y int
		if _, err := fmt.Sscanf(key, "%d/%d/%d", &z, &x, &y); err != nil {
			continue
		}

		// Merge tiles from all readers
		mergedTile, err := mergeTiles(readers, z, x, y, keepLayers, excludeLayers)
		if err != nil {
			return fmt.Errorf("failed to merge tile %s: %w", key, err)
		}

		if mergedTile == nil {
			continue
		}

		// Encode
		data, err := mergedTile.Encode()
		if err != nil {
			return fmt.Errorf("failed to encode tile %s: %w", key, err)
		}

		if !opts.NoTileCompression {
			data, err = gzipCompress(data)
			if err != nil {
				return fmt.Errorf("failed to compress tile %s: %w", key, err)
			}
		}

		writer.AddTile(z, x, y, data)

		processed++
		if !opts.Quiet && processed%1000 == 0 {
			fmt.Fprintf(os.Stderr, "  Processed %d tiles\r", processed)
		}
	}

	if !opts.Quiet {
		fmt.Fprintf(os.Stderr, "  Processed %d tiles\n", processed)
	}

	return writer.Close()
}

func mergeTiles(readers []tileReader, z, x, y int, keepLayers, excludeLayers map[string]bool) (*mvt.Tile, error) {
	outTile := &mvt.Tile{}

	for _, reader := range readers {
		data, err := reader.GetTile(z, x, y)
		if err != nil {
			return nil, err
		}
		if data == nil {
			continue
		}

		// Decompress if needed
		data, err = maybeDecompress(data)
		if err != nil {
			return nil, err
		}

		// Decode tile
		tile := &mvt.Tile{}
		if _, err := tile.Decode(data); err != nil {
			return nil, err
		}

		// Merge layers
		for _, layer := range tile.Layers {
			// Apply layer filters
			if len(keepLayers) > 0 && !keepLayers[layer.Name] {
				continue
			}
			if excludeLayers[layer.Name] {
				continue
			}

			// Find or create output layer
			var outLayer *mvt.Layer
			for i := range outTile.Layers {
				if outTile.Layers[i].Name == layer.Name {
					outLayer = &outTile.Layers[i]
					break
				}
			}
			if outLayer == nil {
				outTile.Layers = append(outTile.Layers, mvt.Layer{
					Name:    layer.Name,
					Version: layer.Version,
					Extent:  layer.Extent,
				})
				outLayer = &outTile.Layers[len(outTile.Layers)-1]
			}

			// Merge features
			outLayer.Features = append(outLayer.Features, layer.Features...)
		}
	}

	if len(outTile.Layers) == 0 {
		return nil, nil
	}

	return outTile, nil
}

// tileReader is an interface for reading tiles from various sources.
type tileReader interface {
	GetTile(z, x, y int) ([]byte, error)
	GetMetadata() (map[string]string, error)
	GetAllTileCoords() ([]tileCoord, error)
	Close() error
}

type tileCoord struct {
	Z, X, Y int
}

func openReader(path string) (tileReader, error) {
	ext := strings.ToLower(filepath.Ext(path))

	switch ext {
	case ".mbtiles":
		r, err := mbtiles.OpenReader(path)
		if err != nil {
			return nil, err
		}
		return &mbtilesReader{r}, nil
	case ".pmtiles":
		r, err := pmtiles.OpenReader(path)
		if err != nil {
			return nil, err
		}
		return &pmtilesReader{r}, nil
	default:
		// Try MBTiles first
		r, err := mbtiles.OpenReader(path)
		if err == nil {
			return &mbtilesReader{r}, nil
		}
		return nil, fmt.Errorf("unknown file format: %s", path)
	}
}

// mbtilesReader wraps mbtiles.Reader.
type mbtilesReader struct {
	r *mbtiles.Reader
}

func (r *mbtilesReader) GetTile(z, x, y int) ([]byte, error) {
	return r.r.GetTile(z, x, y)
}

func (r *mbtilesReader) GetMetadata() (map[string]string, error) {
	return r.r.GetMetadata()
}

func (r *mbtilesReader) GetAllTileCoords() ([]tileCoord, error) {
	coords, err := r.r.GetAllTiles()
	if err != nil {
		return nil, err
	}
	result := make([]tileCoord, len(coords))
	for i, c := range coords {
		result[i] = tileCoord{Z: c.Z, X: c.X, Y: c.Y}
	}
	return result, nil
}

func (r *mbtilesReader) Close() error {
	return r.r.Close()
}

// pmtilesReader wraps pmtiles.Reader.
type pmtilesReader struct {
	r *pmtiles.Reader
}

func (r *pmtilesReader) GetTile(z, x, y int) ([]byte, error) {
	return r.r.GetTile(z, x, y)
}

func (r *pmtilesReader) GetMetadata() (map[string]string, error) {
	meta, err := r.r.GetMetadata()
	if err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for k, v := range meta {
		if s, ok := v.(string); ok {
			result[k] = s
		}
	}
	return result, nil
}

func (r *pmtilesReader) GetAllTileCoords() ([]tileCoord, error) {
	// PMTiles doesn't have a simple method to enumerate all tiles
	// For now, return empty - this is a limitation
	return nil, nil
}

func (r *pmtilesReader) Close() error {
	return r.r.Close()
}

func maybeDecompress(data []byte) ([]byte, error) {
	if len(data) < 2 {
		return data, nil
	}

	// Check for gzip magic number
	if data[0] == 0x1f && data[1] == 0x8b {
		return pmtiles.DecompressGzip(data)
	}

	return data, nil
}

func gzipCompress(data []byte) ([]byte, error) {
	var buf strings.Builder
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}
