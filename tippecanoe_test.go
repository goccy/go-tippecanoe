package tippecanoe

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/goccy/go-tippecanoe/mbtiles"
	"github.com/goccy/go-tippecanoe/mvt"
)

func TestGenerateBasic(t *testing.T) {
	// Create a simple test GeoJSON file
	geojson := `{
		"type": "FeatureCollection",
		"features": [
			{
				"type": "Feature",
				"properties": {"name": "Test Point"},
				"geometry": {
					"type": "Point",
					"coordinates": [0, 0]
				}
			}
		]
	}`

	// Write to temp file
	tmpDir := t.TempDir()
	inputPath := filepath.Join(tmpDir, "input.json")
	outputPath := filepath.Join(tmpDir, "output.mbtiles")

	if err := os.WriteFile(inputPath, []byte(geojson), 0644); err != nil {
		t.Fatalf("Failed to write input file: %v", err)
	}

	// Generate tiles
	opts := DefaultOptions()
	opts.Output = outputPath
	opts.MinZoom = 0
	opts.MaxZoom = 2
	opts.Force = true

	if err := Generate([]string{inputPath}, opts); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	// Verify output file exists
	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Fatal("Output file was not created")
	}

	// Read the mbtiles file and verify it has tiles
	reader, err := mbtiles.OpenReader(outputPath)
	if err != nil {
		t.Fatalf("Failed to open output: %v", err)
	}
	defer func() { _ = reader.Close() }()

	// Check metadata
	metadata, err := reader.GetMetadata()
	if err != nil {
		t.Fatalf("GetMetadata() error = %v", err)
	}

	if metadata["format"] != "pbf" {
		t.Errorf("format = %s, want pbf", metadata["format"])
	}

	// Check that we have at least one tile
	hasTiles := false
	for z := 0; z <= 2; z++ {
		tiles, err := reader.GetTilesAtZoom(z)
		if err != nil {
			t.Fatalf("GetTilesAtZoom(%d) error = %v", z, err)
		}
		if len(tiles) > 0 {
			hasTiles = true
			break
		}
	}

	if !hasTiles {
		t.Error("No tiles were generated")
	}
}

func TestGenerateMultiplePoints(t *testing.T) {
	geojson := `{
		"type": "FeatureCollection",
		"features": [
			{
				"type": "Feature",
				"properties": {"name": "Point 1"},
				"geometry": {"type": "Point", "coordinates": [-122.4194, 37.7749]}
			},
			{
				"type": "Feature",
				"properties": {"name": "Point 2"},
				"geometry": {"type": "Point", "coordinates": [139.6917, 35.6895]}
			},
			{
				"type": "Feature",
				"properties": {"name": "Point 3"},
				"geometry": {"type": "Point", "coordinates": [-0.1276, 51.5074]}
			}
		]
	}`

	tmpDir := t.TempDir()
	inputPath := filepath.Join(tmpDir, "input.json")
	outputPath := filepath.Join(tmpDir, "output.mbtiles")

	if err := os.WriteFile(inputPath, []byte(geojson), 0644); err != nil {
		t.Fatalf("Failed to write input file: %v", err)
	}

	opts := DefaultOptions()
	opts.Output = outputPath
	opts.MinZoom = 0
	opts.MaxZoom = 4
	opts.LayerName = "places"
	opts.Force = true

	if err := Generate([]string{inputPath}, opts); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	reader, err := mbtiles.OpenReader(outputPath)
	if err != nil {
		t.Fatalf("Failed to open output: %v", err)
	}
	defer func() { _ = reader.Close() }()

	// Count total tiles
	totalTiles := 0
	for z := 0; z <= 4; z++ {
		tiles, err := reader.GetTilesAtZoom(z)
		if err != nil {
			t.Fatalf("GetTilesAtZoom(%d) error = %v", z, err)
		}
		totalTiles += len(tiles)
	}

	if totalTiles == 0 {
		t.Error("No tiles were generated")
	}

	t.Logf("Generated %d tiles total", totalTiles)
}

func TestGenerateLineString(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"properties": {"name": "Test Line"},
		"geometry": {
			"type": "LineString",
			"coordinates": [
				[-122.4194, 37.7749],
				[-73.9857, 40.7484],
				[-87.6298, 41.8781]
			]
		}
	}`

	tmpDir := t.TempDir()
	inputPath := filepath.Join(tmpDir, "input.json")
	outputPath := filepath.Join(tmpDir, "output.mbtiles")

	if err := os.WriteFile(inputPath, []byte(geojson), 0644); err != nil {
		t.Fatalf("Failed to write input file: %v", err)
	}

	opts := DefaultOptions()
	opts.Output = outputPath
	opts.MinZoom = 0
	opts.MaxZoom = 3
	opts.Force = true

	if err := Generate([]string{inputPath}, opts); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Fatal("Output file was not created")
	}
}

func TestGeneratePolygon(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"properties": {"name": "Test Polygon"},
		"geometry": {
			"type": "Polygon",
			"coordinates": [[
				[-10, -10],
				[10, -10],
				[10, 10],
				[-10, 10],
				[-10, -10]
			]]
		}
	}`

	tmpDir := t.TempDir()
	inputPath := filepath.Join(tmpDir, "input.json")
	outputPath := filepath.Join(tmpDir, "output.mbtiles")

	if err := os.WriteFile(inputPath, []byte(geojson), 0644); err != nil {
		t.Fatalf("Failed to write input file: %v", err)
	}

	opts := DefaultOptions()
	opts.Output = outputPath
	opts.MinZoom = 0
	opts.MaxZoom = 3
	opts.Force = true

	if err := Generate([]string{inputPath}, opts); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Fatal("Output file was not created")
	}
}

func TestDefaultOptions(t *testing.T) {
	opts := DefaultOptions()

	if opts.MinZoom != 0 {
		t.Errorf("MinZoom = %d, want 0", opts.MinZoom)
	}
	if opts.MaxZoom != 14 {
		t.Errorf("MaxZoom = %d, want 14", opts.MaxZoom)
	}
	if opts.Extent != 4096 {
		t.Errorf("Extent = %d, want 4096", opts.Extent)
	}
	if opts.LayerName != "default" {
		t.Errorf("LayerName = %s, want default", opts.LayerName)
	}
}

func TestGenerateInvalidInput(t *testing.T) {
	opts := DefaultOptions()
	opts.Output = "/tmp/test.mbtiles"

	err := Generate([]string{"/nonexistent/file.json"}, opts)
	if err == nil {
		t.Error("Expected error for nonexistent input file")
	}
}

func TestGenerateNoOutput(t *testing.T) {
	err := Generate([]string{}, &Options{})
	if err == nil {
		t.Error("Expected error when no output specified")
	}
}

// TestGolden runs golden tests against all test directories in testdata/.
func TestGolden(t *testing.T) {
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatalf("Failed to read testdata directory: %v", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		testDir := entry.Name()

		// Skip directories that don't have an out/ directory
		outDir := filepath.Join("testdata", testDir, "out")
		if _, err := os.Stat(outDir); os.IsNotExist(err) {
			continue
		}

		t.Run(testDir, func(t *testing.T) {
			runGoldenTest(t, testDir)
		})
	}
}

// runGoldenTest runs a single golden test for a test directory.
func runGoldenTest(t *testing.T, testDir string) {
	testPath := filepath.Join("testdata", testDir)
	outDir := filepath.Join(testPath, "out")

	// Find input files (all .json files in the test directory, excluding out/)
	inputFiles := findInputFiles(testPath)
	if len(inputFiles) == 0 {
		t.Skipf("No input files found in %s", testPath)
		return
	}

	// Find expected output files
	expectedFiles, err := filepath.Glob(filepath.Join(outDir, "*.json"))
	if err != nil {
		t.Fatalf("Failed to glob expected files: %v", err)
	}

	if len(expectedFiles) == 0 {
		t.Skipf("No expected output files found in %s", outDir)
		return
	}

	for _, expectedFile := range expectedFiles {
		baseName := filepath.Base(expectedFile)
		// Remove .json extension
		optStr := strings.TrimSuffix(baseName, ".json")

		t.Run(optStr, func(t *testing.T) {
			runSingleGoldenTest(t, inputFiles, expectedFile, optStr)
		})
	}
}

// findInputFiles finds all input .json files in a test directory.
func findInputFiles(testPath string) []string {
	var inputFiles []string

	entries, err := os.ReadDir(testPath)
	if err != nil {
		return nil
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		if strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".geojson") {
			inputFiles = append(inputFiles, filepath.Join(testPath, name))
		}
	}

	return inputFiles
}

// runSingleGoldenTest runs a single golden test case.
func runSingleGoldenTest(t *testing.T, inputFiles []string, expectedFile, optStr string) {
	// Parse options from filename
	opts, err := parseOptionsFromFilename(optStr)
	if err != nil {
		t.Skipf("Unsupported options in %s: %v", optStr, err)
		return
	}

	// Create temp output file
	tmpDir := t.TempDir()
	outputPath := filepath.Join(tmpDir, "out.mbtiles")
	opts.Output = outputPath
	opts.Force = true

	// Generate tiles
	err = Generate(inputFiles, opts)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	// Read and decode output
	reader, err := mbtiles.OpenReader(outputPath)
	if err != nil {
		t.Fatalf("Failed to open output: %v", err)
	}
	defer func() { _ = reader.Close() }()

	actual, err := reader.DecodeToJSON([]string{"generator", "generator_options", "name", "description"})
	if err != nil {
		t.Fatalf("Failed to decode output: %v", err)
	}

	// Read expected output
	expectedData, err := os.ReadFile(expectedFile)
	if err != nil {
		t.Fatalf("Failed to read expected file: %v", err)
	}

	var expected mvt.DecodedOutput
	if err := json.Unmarshal(expectedData, &expected); err != nil {
		t.Fatalf("Failed to parse expected JSON: %v", err)
	}

	// Remove non-deterministic fields from expected output for fair comparison
	// These fields depend on command line, file paths, or generator
	excludeFields := []string{"generator", "generator_options", "name", "description"}
	for _, field := range excludeFields {
		delete(expected.Properties, field)
	}

	// Compare
	if diff := compareGolden(&expected, actual); diff != "" {
		t.Errorf("Golden mismatch:\n%s", diff)
	}
}

// parseOptionsFromFilename parses tippecanoe options from a filename.
// Format: options are separated by _ and URL-encoded.
// e.g., "-z3_-B0.json" → Options{MaxZoom: 3, Buffer: 0}
func parseOptionsFromFilename(filename string) (*Options, error) {
	opts := DefaultOptions()

	// Split by underscore (which represents space in options)
	parts := strings.Split(filename, "_")

	for i := 0; i < len(parts); i++ {
		part, err := url.QueryUnescape(parts[i])
		if err != nil {
			return nil, err
		}

		// Skip empty parts
		if part == "" {
			continue
		}

		// Parse known options
		switch {
		case strings.HasPrefix(part, "-zg"):
			// Auto zoom - use default maxzoom
			opts.MaxZoom = 14

		case strings.HasPrefix(part, "-z"):
			val := strings.TrimPrefix(part, "-z")
			if z, err := strconv.Atoi(val); err == nil {
				opts.MaxZoom = z
			}

		case strings.HasPrefix(part, "-Z"):
			val := strings.TrimPrefix(part, "-Z")
			if z, err := strconv.Atoi(val); err == nil {
				opts.MinZoom = z
			}

		case strings.HasPrefix(part, "-B"):
			val := strings.TrimPrefix(part, "-B")
			// Handle -Bf, -Bg variants
			val = strings.TrimPrefix(val, "f")
			val = strings.TrimPrefix(val, "g")
			if b, err := strconv.ParseInt(val, 10, 64); err == nil {
				opts.Buffer = b
			}

		case strings.HasPrefix(part, "-b"):
			val := strings.TrimPrefix(part, "-b")
			if b, err := strconv.ParseInt(val, 10, 64); err == nil {
				opts.Buffer = b
			}

		case strings.HasPrefix(part, "-l"):
			opts.LayerName = strings.TrimPrefix(part, "-l")

		case strings.HasPrefix(part, "-n"):
			opts.Name = strings.TrimPrefix(part, "-n")

		case part == "-pC":
			opts.NoCompression = true

		// Options that we parse but don't fully implement yet (safe to ignore)
		case strings.HasPrefix(part, "-r"),  // rate
			strings.HasPrefix(part, "-d"),   // detail
			strings.HasPrefix(part, "-D"),   // low detail
			strings.HasPrefix(part, "-m"),   // simplification
			strings.HasPrefix(part, "-S"),   // scale
			strings.HasPrefix(part, "-g"),   // gamma
			strings.HasPrefix(part, "-K"),   // cluster distance
			strings.HasPrefix(part, "-k"),   // cluster maxzoom
			strings.HasPrefix(part, "-y"),   // include attribute
			strings.HasPrefix(part, "-x"),   // exclude attribute
			strings.HasPrefix(part, "-X"),   // exclude all
			strings.HasPrefix(part, "-P"),   // parallel read
			strings.HasPrefix(part, "-p"),   // preserve input order
			strings.HasPrefix(part, "-N"),   // name
			strings.HasPrefix(part, "-A"),   // attribution
			strings.HasPrefix(part, "-M"),   // max features
			strings.HasPrefix(part, "-O"),   // order
			strings.HasPrefix(part, "-R"),   // single tile
			strings.HasPrefix(part, "-a"),   // aggregate options
			part == "--coalesce",
			part == "--reorder",
			part == "--hilbert",
			part == "--prefer-radix-sort",
			part == "--no-clipping",
			part == "--no-duplication",
			part == "--detect-shared-borders",
			part == "--grid-low-zooms",
			part == "--no-tiny-polygon-reduction",
			part == "--no-tiny-polygon-reduction-at-maximum-zoom",
			strings.HasPrefix(part, "--drop-"),
			strings.HasPrefix(part, "--coalesce-"),
			strings.HasPrefix(part, "--cluster-"),
			strings.HasPrefix(part, "--force-"),
			strings.HasPrefix(part, "--extend-"),
			strings.HasPrefix(part, "--retain-"),
			strings.HasPrefix(part, "--preserve-"),
			strings.HasPrefix(part, "--order-"),
			strings.HasPrefix(part, "--simplification"),
			strings.HasPrefix(part, "--tiny-polygon-size"),
			strings.HasPrefix(part, "--no-simplification"),
			strings.HasPrefix(part, "--visvalingam"),
			strings.HasPrefix(part, "--calculate-"),
			strings.HasPrefix(part, "--limit-"),
			strings.HasPrefix(part, "--maximum-"),
			strings.HasPrefix(part, "--generate-"),
			strings.HasPrefix(part, "--convert-"):
			// Accept but ignore these options for now
			continue

		// Options that truly require different test setup (skip these tests)
		case strings.HasPrefix(part, "-E"),  // accumulate attribute
			strings.HasPrefix(part, "-T"),   // attribute type
			strings.HasPrefix(part, "-J"),   // filter file
			strings.HasPrefix(part, "-j"),   // filter JSON
			strings.HasPrefix(part, "-c"),   // calculate
			strings.HasPrefix(part, "-C"),   // line simplification with script
			strings.HasPrefix(part, "-Y"),   // include all with rename
			strings.HasPrefix(part, "-L"),   // layer JSON
			strings.HasPrefix(part, "-F"),   // feature filter
			strings.HasPrefix(part, "-e"),   // output to directory
			strings.HasPrefix(part, "-s"),   // projection
			strings.HasPrefix(part, "--accumulate-attribute"),
			strings.HasPrefix(part, "--set-attribute"),
			strings.HasPrefix(part, "--use-attribute-for-id"),
			strings.HasPrefix(part, "--detect-longitude-wraparound"),
			strings.HasPrefix(part, "--extra-detail"),
			strings.HasPrefix(part, "--clip-bounding-box"),
			strings.HasPrefix(part, "--smallest-maximum-zoom-guess"),
			strings.HasPrefix(part, "--tile-stats"),
			strings.HasPrefix(part, "--no-tile-stats"),
			strings.HasPrefix(part, "--reverse-"),
			strings.HasPrefix(part, "--use-source-"),
			strings.HasPrefix(part, "{"):
			return nil, &UnsupportedOptionError{Option: part}
		}
	}

	return opts, nil
}

// UnsupportedOptionError indicates an option that's not yet supported.
type UnsupportedOptionError struct {
	Option string
}

func (e *UnsupportedOptionError) Error() string {
	return "unsupported option: " + e.Option
}

// compareGolden compares two DecodedOutput structures.
func compareGolden(expected, actual *mvt.DecodedOutput) string {
	// Normalize both outputs for comparison
	normalizeOutput(expected)
	normalizeOutput(actual)

	// Compare as JSON
	expectedJSON, err := json.MarshalIndent(expected, "", "  ")
	if err != nil {
		return "failed to marshal expected: " + err.Error()
	}

	actualJSON, err := json.MarshalIndent(actual, "", "  ")
	if err != nil {
		return "failed to marshal actual: " + err.Error()
	}

	if string(expectedJSON) == string(actualJSON) {
		return ""
	}

	// Return a diff summary
	return generateDiff(expectedJSON, actualJSON)
}

// normalizeOutput normalizes a DecodedOutput for comparison.
func normalizeOutput(output *mvt.DecodedOutput) {
	if output == nil {
		return
	}

	// Sort tiles by z, x, y
	sort.Slice(output.Features, func(i, j int) bool {
		ti, tj := output.Features[i], output.Features[j]
		if ti.Properties.Zoom != tj.Properties.Zoom {
			return ti.Properties.Zoom < tj.Properties.Zoom
		}
		if ti.Properties.X != tj.Properties.X {
			return ti.Properties.X < tj.Properties.X
		}
		return ti.Properties.Y < tj.Properties.Y
	})

	// Sort layers within each tile, and features within each layer
	for i := range output.Features {
		tile := &output.Features[i]

		// Sort layers by name
		sort.Slice(tile.Features, func(a, b int) bool {
			return tile.Features[a].Properties.Layer < tile.Features[b].Properties.Layer
		})

		// Sort features within each layer by properties
		for j := range tile.Features {
			layer := &tile.Features[j]
			sortFeatures(layer.Features)
		}
	}
}

// sortFeatures sorts GeoJSON features for comparison.
func sortFeatures(features []mvt.GeoJSONFeature) {
	sort.Slice(features, func(i, j int) bool {
		// First sort by geometry type
		if features[i].Geometry != nil && features[j].Geometry != nil {
			if features[i].Geometry.Type != features[j].Geometry.Type {
				return features[i].Geometry.Type < features[j].Geometry.Type
			}
		}

		// Then sort by properties as JSON string
		pi, _ := json.Marshal(features[i].Properties)
		pj, _ := json.Marshal(features[j].Properties)
		return string(pi) < string(pj)
	})
}

// generateDiff generates a simple diff between two JSON outputs.
func generateDiff(expected, actual []byte) string {
	expLines := strings.Split(string(expected), "\n")
	actLines := strings.Split(string(actual), "\n")

	var diff strings.Builder
	diff.WriteString("Expected vs Actual:\n")

	maxLines := len(expLines)
	if len(actLines) > maxLines {
		maxLines = len(actLines)
	}

	diffCount := 0
	for i := 0; i < maxLines && diffCount < 20; i++ {
		exp := ""
		act := ""
		if i < len(expLines) {
			exp = expLines[i]
		}
		if i < len(actLines) {
			act = actLines[i]
		}

		if exp != act {
			diff.WriteString("--- expected line ")
			diff.WriteString(strconv.Itoa(i + 1))
			diff.WriteString(":\n")
			diff.WriteString(exp)
			diff.WriteString("\n+++ actual line ")
			diff.WriteString(strconv.Itoa(i + 1))
			diff.WriteString(":\n")
			diff.WriteString(act)
			diff.WriteString("\n")
			diffCount++
		}
	}

	if diffCount >= 20 {
		diff.WriteString("... (more differences truncated)\n")
	}

	return diff.String()
}
