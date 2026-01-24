package main

import (
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/goccy/go-tippecanoe/mvt"
	"github.com/goccy/go-tippecanoe/pmtiles"
	flags "github.com/jessevdk/go-flags"
)

// Options defines command-line options for tippecanoe-overzoom.
type Options struct {
	Output            string   `short:"o" long:"output" description:"Output tile file" required:"true"`
	SourceTile        string   `short:"t" long:"source-tile" description:"Output tile coordinates nz/nx/ny for multiple inputs"`
	Detail            int      `short:"d" long:"full-detail" description:"Detail level" default:"12"`
	Buffer            int      `short:"b" long:"buffer" description:"Buffer size" default:"5"`
	Include           []string `short:"y" long:"include" description:"Include only specified attribute(s)"`
	Exclude           []string `short:"x" long:"exclude" description:"Exclude specified attribute(s)"`
	NoTileCompression bool     `long:"no-tile-compression" description:"Don't compress output"`
	Quiet             bool     `short:"q" long:"quiet" description:"Quiet mode"`
	Inputs            struct {
		Files []string `positional-arg-name:"args" description:"Input tile and coordinates"`
	} `positional-args:"yes" required:"yes"`
}

// InputTile represents an input tile with its coordinates.
type InputTile struct {
	File string
	Z    int
	X    int
	Y    int
}

func main() {
	var opts Options
	parser := flags.NewParser(&opts, flags.Default)
	parser.Usage = "[OPTIONS] -o OUTPUT tile.pbf oz/ox/oy nz/nx/ny"

	_, err := parser.Parse()
	if err != nil {
		if flagsErr, ok := err.(*flags.Error); ok && flagsErr.Type == flags.ErrHelp {
			os.Exit(0)
		}
		os.Exit(1)
	}

	if err := run(opts); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(opts Options) error {
	var inputs []InputTile
	var nz, nx, ny int

	args := opts.Inputs.Files

	if opts.SourceTile != "" {
		// Multiple inputs mode: -t nz/nx/ny tile1.pbf oz1/ox1/oy1 tile2.pbf oz2/ox2/oy2 ...
		if _, err := fmt.Sscanf(opts.SourceTile, "%d/%d/%d", &nz, &nx, &ny); err != nil {
			return fmt.Errorf("invalid source tile format: %s", opts.SourceTile)
		}

		if len(args)%2 != 0 {
			return fmt.Errorf("unpaired arguments")
		}

		for i := 0; i+1 < len(args); i += 2 {
			var oz, ox, oy int
			if _, err := fmt.Sscanf(args[i+1], "%d/%d/%d", &oz, &ox, &oy); err != nil {
				return fmt.Errorf("invalid coordinates: %s", args[i+1])
			}
			inputs = append(inputs, InputTile{
				File: args[i],
				Z:    oz,
				X:    ox,
				Y:    oy,
			})
		}
	} else {
		// Single input mode: tile.pbf oz/ox/oy nz/nx/ny
		if len(args) != 3 {
			return fmt.Errorf("expected 3 arguments: tile.pbf oz/ox/oy nz/nx/ny")
		}

		var oz, ox, oy int
		if _, err := fmt.Sscanf(args[1], "%d/%d/%d", &oz, &ox, &oy); err != nil {
			return fmt.Errorf("invalid source coordinates: %s", args[1])
		}
		if _, err := fmt.Sscanf(args[2], "%d/%d/%d", &nz, &nx, &ny); err != nil {
			return fmt.Errorf("invalid target coordinates: %s", args[2])
		}

		inputs = append(inputs, InputTile{
			File: args[0],
			Z:    oz,
			X:    ox,
			Y:    oy,
		})
	}

	if len(inputs) == 0 {
		return fmt.Errorf("no input tiles specified")
	}

	// Build include/exclude sets
	includeSet := make(map[string]bool)
	excludeSet := make(map[string]bool)
	for _, a := range opts.Include {
		includeSet[a] = true
	}
	for _, a := range opts.Exclude {
		excludeSet[a] = true
	}

	// Process tiles
	outTile := &mvt.Tile{}

	for _, input := range inputs {
		if err := processInput(input, nz, nx, ny, opts.Detail, outTile, includeSet, excludeSet); err != nil {
			return fmt.Errorf("failed to process %s: %w", input.File, err)
		}
	}

	// Encode output
	data, err := outTile.Encode()
	if err != nil {
		return fmt.Errorf("failed to encode output: %w", err)
	}

	// Compress if needed
	if !opts.NoTileCompression {
		data, err = pmtiles.CompressGzip(data)
		if err != nil {
			return fmt.Errorf("failed to compress output: %w", err)
		}
	}

	// Write output
	if err := os.WriteFile(opts.Output, data, 0644); err != nil {
		return fmt.Errorf("failed to write output: %w", err)
	}

	if !opts.Quiet {
		fmt.Fprintf(os.Stderr, "Wrote %s (%d bytes)\n", opts.Output, len(data))
	}

	return nil
}

func processInput(input InputTile, nz, nx, ny, detail int, outTile *mvt.Tile, includeSet, excludeSet map[string]bool) error {
	// Read input file
	data, err := os.ReadFile(input.File)
	if err != nil {
		return err
	}

	// Decompress if gzipped
	data, err = maybeDecompress(data)
	if err != nil {
		return err
	}

	// Decode tile
	tile := &mvt.Tile{}
	if _, err := tile.Decode(data); err != nil {
		return err
	}

	// Calculate the relationship between input and output tiles
	// Input tile is at (input.Z, input.X, input.Y)
	// Output tile is at (nz, nx, ny)
	//
	// If nz > input.Z (zooming in), the output tile covers a subset of the input tile
	// If nz < input.Z (zooming out), the output tile covers a larger area

	extent := uint32(1 << detail) // 4096 for detail=12

	for _, layer := range tile.Layers {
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
				Version: layer.Version,
				Name:    layer.Name,
				Extent:  extent,
			})
			outLayer = &outTile.Layers[len(outTile.Layers)-1]
		}

		// Process features
		for _, f := range layer.Features {
			// Transform geometry
			newGeom := transformGeometry(f.Geometry, int64(layer.Extent), int64(extent), input.Z, input.X, input.Y, nz, nx, ny)
			if len(newGeom) == 0 {
				continue // Geometry completely outside output tile
			}

			// Filter properties and build new tags
			newTags := filterTags(f.Tags, layer.Keys, layer.Values, outLayer, includeSet, excludeSet)

			outLayer.Features = append(outLayer.Features, mvt.Feature{
				ID:       f.ID,
				HasID:    f.HasID,
				Type:     f.Type,
				Geometry: newGeom,
				Tags:     newTags,
			})
		}
	}

	return nil
}

// transformGeometry transforms geometry from input tile coordinates to output tile coordinates.
func transformGeometry(geom []mvt.Geometry, srcExtent, dstExtent int64, oz, ox, oy, nz, nx, ny int) []mvt.Geometry {
	if len(geom) == 0 {
		return nil
	}

	result := make([]mvt.Geometry, 0, len(geom))

	for _, g := range geom {
		// Transform coordinates
		tx, ty := transformPoint(g.X, g.Y, srcExtent, dstExtent, oz, ox, oy, nz, nx, ny)
		result = append(result, mvt.Geometry{
			Op: g.Op,
			X:  tx,
			Y:  ty,
		})
	}

	return result
}

// transformPoint transforms a single point from input tile coordinates to output tile coordinates.
func transformPoint(x, y, srcExtent, dstExtent int64, oz, ox, oy, nz, nx, ny int) (int64, int64) {
	// Convert from input tile pixel coords to world coords
	// then to output tile pixel coords

	zdiff := nz - oz
	scale := int64(1 << abs(zdiff))

	var outX, outY int64

	if zdiff >= 0 {
		// Zooming in: output tile is a subset of input tile
		// Find which sub-tile of the input tile the output corresponds to
		xOffset := int64(nx - (ox << zdiff))
		yOffset := int64(ny - (oy << zdiff))

		outX = (x * scale) - (xOffset * dstExtent)
		outY = (y * scale) - (yOffset * dstExtent)
	} else {
		// Zooming out: input tile is a subset of output tile
		scale = int64(1 << abs(zdiff))
		xOffset := int64(ox - (nx << abs(zdiff)))
		yOffset := int64(oy - (ny << abs(zdiff)))

		outX = (x / scale) + (xOffset * dstExtent / scale)
		outY = (y / scale) + (yOffset * dstExtent / scale)
	}

	// Adjust for extent differences
	if srcExtent != dstExtent {
		outX = outX * dstExtent / srcExtent
		outY = outY * dstExtent / srcExtent
	}

	return outX, outY
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// filterTags filters and re-maps tags from the source layer to the output layer.
func filterTags(tags []uint32, srcKeys []string, srcValues []mvt.Value, outLayer *mvt.Layer, includeSet, excludeSet map[string]bool) []uint32 {
	if len(tags) == 0 {
		return nil
	}

	// Initialize key/value dedup maps if needed
	if outLayer.Keys == nil {
		outLayer.Keys = make([]string, 0)
	}
	if outLayer.Values == nil {
		outLayer.Values = make([]mvt.Value, 0)
	}

	var newTags []uint32

	for i := 0; i+1 < len(tags); i += 2 {
		keyIdx := tags[i]
		valIdx := tags[i+1]

		if int(keyIdx) >= len(srcKeys) || int(valIdx) >= len(srcValues) {
			continue
		}

		key := srcKeys[keyIdx]
		value := srcValues[valIdx]

		// Apply filters
		if len(includeSet) > 0 && !includeSet[key] {
			continue
		}
		if excludeSet[key] {
			continue
		}

		// Add to output layer
		newKeyIdx := addKey(outLayer, key)
		newValIdx := addValue(outLayer, value)

		newTags = append(newTags, uint32(newKeyIdx), uint32(newValIdx))
	}

	return newTags
}

func addKey(layer *mvt.Layer, key string) int {
	for i, k := range layer.Keys {
		if k == key {
			return i
		}
	}
	idx := len(layer.Keys)
	layer.Keys = append(layer.Keys, key)
	return idx
}

func addValue(layer *mvt.Layer, value mvt.Value) int {
	for i, v := range layer.Values {
		if valueEqual(v, value) {
			return i
		}
	}
	idx := len(layer.Values)
	layer.Values = append(layer.Values, value)
	return idx
}

func valueEqual(a, b mvt.Value) bool {
	if a.Type != b.Type {
		return false
	}
	switch a.Type {
	case mvt.ValueTypeString:
		return a.StringValue == b.StringValue
	case mvt.ValueTypeFloat:
		return a.FloatValue == b.FloatValue
	case mvt.ValueTypeDouble:
		return a.DoubleValue == b.DoubleValue
	case mvt.ValueTypeInt:
		return a.IntValue == b.IntValue
	case mvt.ValueTypeUint:
		return a.UintValue == b.UintValue
	case mvt.ValueTypeSint:
		return a.SintValue == b.SintValue
	case mvt.ValueTypeBool:
		return a.BoolValue == b.BoolValue
	default:
		return true // null values are equal
	}
}

func maybeDecompress(data []byte) ([]byte, error) {
	if len(data) < 2 {
		return data, nil
	}

	// Check for gzip magic number
	if data[0] == 0x1f && data[1] == 0x8b {
		r, err := gzip.NewReader(strings.NewReader(string(data)))
		if err != nil {
			return nil, err
		}
		defer func() { _ = r.Close() }()
		return io.ReadAll(r)
	}

	return data, nil
}
