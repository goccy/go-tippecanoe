package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/goccy/go-tippecanoe/mvt"
	"github.com/jessevdk/go-flags"
	_ "modernc.org/sqlite"
)

type options struct {
	Layer      []string `short:"l" long:"layer" description:"Include the specified layer (may be repeated)"`
	Tag        bool     `short:"t" long:"tag" description:"Include tags (attributes)"`
	Stats      bool     `short:"s" long:"stats" description:"Just report statistics"`
	Force      bool     `short:"f" long:"force" description:"Decode tiles even if they appear invalid"`
	Progress   bool     `short:"p" long:"progress" description:"Report progress"`
	Zoom       int      `short:"z" long:"zoom" default:"-1" description:"Zoom level for coordinates"`
	X          int      `short:"x" long:"x" default:"-1" description:"X coordinate of tile"`
	Y          int      `short:"y" long:"y" default:"-1" description:"Y coordinate of tile"`
	Projection string   `long:"projection" description:"Projection"`
	Args       struct {
		Source string `positional-arg-name:"source" description:"Source file (MBTiles, PBF, or directory)"`
	} `positional-args:"yes"`
}

func main() {
	var opts options
	parser := flags.NewParser(&opts, flags.Default)
	_, err := parser.Parse()
	if err != nil {
		if flagsErr, ok := err.(*flags.Error); ok && flagsErr.Type == flags.ErrHelp {
			os.Exit(0)
		}
		os.Exit(1)
	}

	if opts.Args.Source == "" {
		fmt.Fprintf(os.Stderr, "Usage: tippecanoe-decode [options] source\n")
		os.Exit(1)
	}

	if err := run(&opts); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(opts *options) error {
	source := opts.Args.Source

	// Check if source is a single PBF file
	if strings.HasSuffix(source, ".pbf") || strings.HasSuffix(source, ".mvt") {
		return decodePBF(source, opts)
	}

	// Check if source is an MBTiles file
	if strings.HasSuffix(source, ".mbtiles") {
		return decodeMBTiles(source, opts)
	}

	// Try to detect file type
	info, err := os.Stat(source)
	if err != nil {
		return fmt.Errorf("cannot access source: %w", err)
	}

	if info.IsDir() {
		return fmt.Errorf("directory tiles not yet supported")
	}

	// Assume MBTiles if not a recognized extension
	return decodeMBTiles(source, opts)
}

func decodePBF(path string, opts *options) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read file: %w", err)
	}

	tile := mvt.NewTile()
	_, err = tile.Decode(data)
	if err != nil {
		return fmt.Errorf("failed to decode tile: %w", err)
	}

	z, x, y := opts.Zoom, opts.X, opts.Y
	if z < 0 {
		z = 0
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}

	return outputTile(os.Stdout, tile, z, x, y, opts)
}

func decodeMBTiles(path string, opts *options) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return fmt.Errorf("failed to open mbtiles: %w", err)
	}
	defer func() { _ = db.Close() }()

	// Get metadata
	var metadata map[string]string
	if opts.Stats {
		metadata = make(map[string]string)
		rows, err := db.Query("SELECT name, value FROM metadata")
		if err == nil {
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var name, value string
				_ = rows.Scan(&name, &value)
				metadata[name] = value
			}
		}
	}

	// Query tiles
	query := `SELECT zoom_level, tile_column, tile_row, tile_data FROM tiles`
	var args []any

	if opts.Zoom >= 0 {
		query += " WHERE zoom_level = ?"
		args = append(args, opts.Zoom)

		if opts.X >= 0 && opts.Y >= 0 {
			query += " AND tile_column = ? AND tile_row = ?"
			// MBTiles uses TMS y coordinate
			tmsY := (1 << opts.Zoom) - 1 - opts.Y
			args = append(args, opts.X, tmsY)
		}
	}

	query += " ORDER BY zoom_level, tile_column, tile_row"

	rows, err := db.Query(query, args...)
	if err != nil {
		return fmt.Errorf("failed to query tiles: %w", err)
	}
	defer func() { _ = rows.Close() }()

	if opts.Stats {
		return printStats(rows, metadata)
	}

	// Output as GeoJSON FeatureCollection
	fmt.Println(`{ "type": "FeatureCollection", "features": [`)
	first := true

	for rows.Next() {
		var z, x, tmsY int
		var data []byte
		if err := rows.Scan(&z, &x, &tmsY, &data); err != nil {
			return fmt.Errorf("failed to scan row: %w", err)
		}

		// Convert TMS y to standard y
		y := (1 << z) - 1 - tmsY

		tile := mvt.NewTile()
		if _, err := tile.Decode(data); err != nil {
			if !opts.Force {
				return fmt.Errorf("failed to decode tile z=%d x=%d y=%d: %w", z, x, y, err)
			}
			continue
		}

		if !first {
			fmt.Print(",\n")
		}
		first = false

		_ = outputTile(os.Stdout, tile, z, x, y, opts)
	}

	fmt.Println("\n] }")
	return nil
}

func outputTile(w io.Writer, tile *mvt.Tile, z, x, y int, opts *options) error {
	// Filter layers if specified
	layers := tile.Layers
	if len(opts.Layer) > 0 {
		layerSet := make(map[string]bool)
		for _, l := range opts.Layer {
			layerSet[l] = true
		}
		var filtered []mvt.Layer
		for _, l := range layers {
			if layerSet[l.Name] {
				filtered = append(filtered, l)
			}
		}
		layers = filtered
	}

	first := true
	for _, layer := range layers {
		for _, feature := range layer.Features {
			if !first {
				_, _ = fmt.Fprint(w, ",\n")
			}
			first = false

			if err := outputFeature(w, &layer, &feature, z, x, y, opts); err != nil {
				return err
			}
		}
	}

	return nil
}

func outputFeature(w io.Writer, layer *mvt.Layer, feature *mvt.Feature, z, x, y int, opts *options) error {
	// Convert geometry to GeoJSON coordinates
	geomType, coords := geometryToGeoJSON(feature, layer.Extent, z, x, y)
	if geomType == "" {
		return nil
	}

	// Build properties
	properties := make(map[string]any)
	if opts.Tag {
		for i := 0; i+1 < len(feature.Tags); i += 2 {
			keyIdx := feature.Tags[i]
			valIdx := feature.Tags[i+1]

			if int(keyIdx) >= len(layer.Keys) || int(valIdx) >= len(layer.Values) {
				continue
			}

			key := layer.Keys[keyIdx]
			val := layer.Values[valIdx]

			switch val.Type {
			case mvt.ValueTypeString:
				properties[key] = val.StringValue
			case mvt.ValueTypeFloat:
				properties[key] = val.FloatValue
			case mvt.ValueTypeDouble:
				properties[key] = val.DoubleValue
			case mvt.ValueTypeInt:
				properties[key] = val.IntValue
			case mvt.ValueTypeUint:
				properties[key] = val.UintValue
			case mvt.ValueTypeSint:
				properties[key] = val.SintValue
			case mvt.ValueTypeBool:
				properties[key] = val.BoolValue
			case mvt.ValueTypeNull:
				properties[key] = nil
			}
		}
	}

	// Add tippecanoe metadata
	tippecanoe := map[string]any{
		"layer": layer.Name,
	}

	// Build feature
	out := map[string]any{
		"type":       "Feature",
		"properties": properties,
		"tippecanoe": tippecanoe,
		"geometry": map[string]any{
			"type":        geomType,
			"coordinates": coords,
		},
	}

	if feature.HasID {
		out["id"] = feature.ID
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "")
	return enc.Encode(out)
}

func geometryToGeoJSON(feature *mvt.Feature, extent uint32, z, x, y int) (string, any) {
	if len(feature.Geometry) == 0 {
		return "", nil
	}

	// Use default extent if not set
	if extent == 0 {
		extent = 4096
	}

	switch feature.Type {
	case mvt.GeomTypePoint:
		return pointToGeoJSON(feature.Geometry, extent, z, x, y)
	case mvt.GeomTypeLineString:
		return lineToGeoJSON(feature.Geometry, extent, z, x, y)
	case mvt.GeomTypePolygon:
		return polygonToGeoJSON(feature.Geometry, extent, z, x, y)
	default:
		return "", nil
	}
}

func pointToGeoJSON(geometry []mvt.Geometry, extent uint32, z, x, y int) (string, any) {
	if len(geometry) == 0 {
		return "", nil
	}

	if len(geometry) == 1 {
		lon, lat := tileCoordsToLonLat(geometry[0].X, geometry[0].Y, extent, z, x, y)
		return "Point", []float64{roundCoord(lon), roundCoord(lat)}
	}

	// MultiPoint
	var coords [][]float64
	for _, g := range geometry {
		lon, lat := tileCoordsToLonLat(g.X, g.Y, extent, z, x, y)
		coords = append(coords, []float64{roundCoord(lon), roundCoord(lat)})
	}
	return "MultiPoint", coords
}

func lineToGeoJSON(geom []mvt.Geometry, extent uint32, z, x, y int) (string, any) {
	var lines [][][]float64
	var currentLine [][]float64

	for _, g := range geom {
		switch g.Op {
		case mvt.OpMoveTo:
			if len(currentLine) > 0 {
				lines = append(lines, currentLine)
			}
			lon, lat := tileCoordsToLonLat(g.X, g.Y, extent, z, x, y)
			currentLine = [][]float64{{roundCoord(lon), roundCoord(lat)}}
		case mvt.OpLineTo:
			lon, lat := tileCoordsToLonLat(g.X, g.Y, extent, z, x, y)
			currentLine = append(currentLine, []float64{roundCoord(lon), roundCoord(lat)})
		}
	}

	if len(currentLine) > 0 {
		lines = append(lines, currentLine)
	}

	if len(lines) == 0 {
		return "", nil
	}

	if len(lines) == 1 {
		return "LineString", lines[0]
	}

	return "MultiLineString", lines
}

func polygonToGeoJSON(geom []mvt.Geometry, extent uint32, z, x, y int) (string, any) {
	var polygons [][][][]float64
	var rings [][][]float64
	var currentRing [][]float64

	for _, g := range geom {
		switch g.Op {
		case mvt.OpMoveTo:
			if len(currentRing) > 0 {
				rings = append(rings, currentRing)
			}
			lon, lat := tileCoordsToLonLat(g.X, g.Y, extent, z, x, y)
			currentRing = [][]float64{{roundCoord(lon), roundCoord(lat)}}

		case mvt.OpLineTo:
			lon, lat := tileCoordsToLonLat(g.X, g.Y, extent, z, x, y)
			currentRing = append(currentRing, []float64{roundCoord(lon), roundCoord(lat)})

		case mvt.OpClosePath:
			if len(currentRing) > 0 {
				// Close the ring
				currentRing = append(currentRing, currentRing[0])
				rings = append(rings, currentRing)

				// Check if this completes a polygon (exterior ring + holes)
				if len(rings) > 0 && isExteriorRing(rings[0]) {
					// Start new polygon
					polygons = append(polygons, rings)
					rings = nil
				}

				currentRing = nil
			}
		}
	}

	if len(rings) > 0 {
		polygons = append(polygons, rings)
	}

	if len(polygons) == 0 {
		return "", nil
	}

	if len(polygons) == 1 {
		return "Polygon", polygons[0]
	}

	return "MultiPolygon", polygons
}

func isExteriorRing(ring [][]float64) bool {
	// Calculate signed area
	// Positive = counter-clockwise (exterior in right-hand rule)
	// MVT uses left-hand rule, so positive = exterior
	sum := 0.0
	for i := 0; i < len(ring)-1; i++ {
		sum += (ring[i+1][0] - ring[i][0]) * (ring[i+1][1] + ring[i][1])
	}
	return sum >= 0
}

func tileCoordsToLonLat(px, py int64, extent uint32, z, x, y int) (float64, float64) {
	n := float64(int64(1) << z)

	lonTile := float64(x) + float64(px)/float64(extent)
	latTile := float64(y) + float64(py)/float64(extent)

	lon := lonTile/n*360.0 - 180.0
	lat := 180.0 / 3.141592653589793 * atan2(sinh(3.141592653589793*(1.0-2.0*latTile/n)))

	return lon, lat
}

func sinh(x float64) float64 {
	return (exp2(x) - exp2(-x)) / 2.0
}

func exp2(x float64) float64 {
	if x > 700 {
		return 1e308
	}
	if x < -700 {
		return 0
	}
	// Use math package indirectly through iterative computation
	result := 1.0
	term := 1.0
	for i := 1; i < 50; i++ {
		term *= x / float64(i)
		result += term
		if term < 1e-15 && term > -1e-15 {
			break
		}
	}
	return result
}

func atan2(x float64) float64 {
	// atan(x) using Taylor series
	if x > 1 {
		return 3.141592653589793/2.0 - atan2(1.0/x)
	}
	if x < -1 {
		return -3.141592653589793/2.0 - atan2(1.0/x)
	}

	result := x
	term := x
	for i := 1; i < 50; i++ {
		term *= -x * x * float64(2*i-1) / float64(2*i+1)
		result += term
		if term < 1e-15 && term > -1e-15 {
			break
		}
	}
	return result
}

func roundCoord(v float64) float64 {
	// Round to 6 decimal places
	return float64(int64(v*1e6+0.5)) / 1e6
}

func printStats(rows *sql.Rows, metadata map[string]string) error {
	stats := make(map[int]map[string]int) // zoom -> layer -> count

	for rows.Next() {
		var z, x, tmsY int
		var data []byte
		if err := rows.Scan(&z, &x, &tmsY, &data); err != nil {
			return err
		}

		tile := mvt.NewTile()
		if _, err := tile.Decode(data); err != nil {
			continue
		}

		if stats[z] == nil {
			stats[z] = make(map[string]int)
		}

		for _, layer := range tile.Layers {
			stats[z][layer.Name] += len(layer.Features)
		}
	}

	fmt.Println("Metadata:")
	keys := make([]string, 0, len(metadata))
	for k := range metadata {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %s: %s\n", k, metadata[k])
	}

	fmt.Println("\nFeature counts by zoom and layer:")
	zooms := make([]int, 0, len(stats))
	for z := range stats {
		zooms = append(zooms, z)
	}
	sort.Ints(zooms)

	for _, z := range zooms {
		fmt.Printf("  Zoom %d:\n", z)
		layerNames := make([]string, 0, len(stats[z]))
		for l := range stats[z] {
			layerNames = append(layerNames, l)
		}
		sort.Strings(layerNames)
		for _, l := range layerNames {
			fmt.Printf("    %s: %s features\n", l, formatNumber(stats[z][l]))
		}
	}

	return nil
}

func formatNumber(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}

	var result []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, byte(c))
	}
	return string(result)
}
