package tile

import (
	"runtime"
	"testing"

	"github.com/goccy/go-tippecanoe/geometry"
	"github.com/goccy/go-tippecanoe/serial"
)

func makeTestFeatures(n int) []*serial.Feature {
	features := make([]*serial.Feature, n)
	for i := range n {
		// Create points distributed around the world
		// Use a grid pattern within valid lat/lon ranges
		lon := float64((i%36)*10) - 175 // -175 to 175
		lat := float64(((i/36)%18)*10) - 85 // -85 to 85

		x, y := geometry.LonLatToTile(lon, lat, 32)
		geom := geometry.DrawVec{
			geometry.NewDraw(geometry.OpMoveTo, x, y),
		}

		f := serial.NewFeature()
		f.Geometry = geom
		f.T = int8(geometry.GeomTypePoint)
		f.SetProperty("id", serial.NewDoubleVal(float64(i)))
		f.SetProperty("name", serial.NewStringVal("test"))
		f.CalculateBBox()
		features[i] = f
	}
	return features
}

func TestNewParallelBuilder(t *testing.T) {
	pb := NewParallelBuilder(0)
	if pb.NumWorkers != runtime.NumCPU() {
		t.Errorf("NumWorkers = %d, want %d", pb.NumWorkers, runtime.NumCPU())
	}

	pb = NewParallelBuilder(4)
	if pb.NumWorkers != 4 {
		t.Errorf("NumWorkers = %d, want 4", pb.NumWorkers)
	}
}

func TestParallelBuilder_BuildTilesParallel(t *testing.T) {
	features := makeTestFeatures(100)

	// Create tile set
	ts := NewTileSet(0, 2)
	for _, f := range features {
		ts.AddFeature(f)
	}

	// Create jobs
	tiles := ts.GetTiles()
	jobs := make([]TileJob, 0)
	for _, id := range tiles {
		tileFeatures := FeaturesForTile(features, id, DefaultBuffer)
		if len(tileFeatures) > 0 {
			jobs = append(jobs, TileJob{
				ID:        id,
				Features:  tileFeatures,
				LayerNames: []string{"test"},
			})
		}
	}

	// Build tiles in parallel
	pb := NewParallelBuilder(2)
	results := pb.BuildTilesBatch(jobs)

	if results.FailedTiles > 0 {
		t.Errorf("Failed tiles: %d", results.FailedTiles)
	}

	if len(results.Tiles) == 0 {
		t.Error("No tiles generated")
	}
}

func TestFeatureIndex(t *testing.T) {
	features := makeTestFeatures(1000)

	idx := NewFeatureIndex(features, 8)

	numCells, avgPerCell := idx.Stats()
	if numCells == 0 {
		t.Error("Index has no cells")
	}
	t.Logf("Index stats: %d cells, avg %d features/cell", numCells, avgPerCell)

	// Test feature lookup
	id := TileID{Z: 5, X: 16, Y: 16}
	found := idx.FeaturesForTile(id, DefaultBuffer)
	t.Logf("Found %d features for tile %d/%d/%d", len(found), id.Z, id.X, id.Y)
}

func TestCompressPooled(t *testing.T) {
	data := []byte("Hello, World! This is test data for compression.")

	compressed, err := compressPooled(data)
	if err != nil {
		t.Fatalf("compressPooled error: %v", err)
	}

	if len(compressed) == 0 {
		t.Error("Compressed data is empty")
	}

	// Verify it's actually gzip compressed
	if compressed[0] != 0x1f || compressed[1] != 0x8b {
		t.Error("Compressed data doesn't have gzip magic number")
	}
}

// Benchmark sequential vs parallel tile building

func BenchmarkBuildTile(b *testing.B) {
	features := makeTestFeatures(1000)
	builder := NewBuilder()

	ts := NewTileSet(0, 5)
	for _, f := range features {
		ts.AddFeature(f)
	}
	tiles := ts.GetTiles()

	// Pick a tile with features
	var testTile TileID
	var testFeatures []*serial.Feature
	for _, id := range tiles {
		tf := FeaturesForTile(features, id, DefaultBuffer)
		if len(tf) > 10 {
			testTile = id
			testFeatures = tf
			break
		}
	}

	b.ResetTimer()
	for b.Loop() {
		_, _ = builder.BuildTile(testTile, testFeatures, "test")
	}
}

func BenchmarkBuildTilesSequential(b *testing.B) {
	features := makeTestFeatures(500)

	ts := NewTileSet(0, 4)
	for _, f := range features {
		ts.AddFeature(f)
	}

	tiles := ts.GetTiles()
	jobs := make([]TileJob, 0)
	for _, id := range tiles {
		tileFeatures := FeaturesForTile(features, id, DefaultBuffer)
		if len(tileFeatures) > 0 {
			jobs = append(jobs, TileJob{
				ID:        id,
				Features:  tileFeatures,
				LayerNames: []string{"test"},
			})
		}
	}

	builder := NewBuilder()

	b.ResetTimer()
	for b.Loop() {
		for _, job := range jobs {
			_, _ = builder.BuildTile(job.ID, job.Features, job.LayerNames[0])
		}
	}
}

func BenchmarkBuildTilesParallel(b *testing.B) {
	features := makeTestFeatures(500)

	ts := NewTileSet(0, 4)
	for _, f := range features {
		ts.AddFeature(f)
	}

	tiles := ts.GetTiles()
	jobs := make([]TileJob, 0)
	for _, id := range tiles {
		tileFeatures := FeaturesForTile(features, id, DefaultBuffer)
		if len(tileFeatures) > 0 {
			jobs = append(jobs, TileJob{
				ID:        id,
				Features:  tileFeatures,
				LayerNames: []string{"test"},
			})
		}
	}

	pb := NewParallelBuilder(0) // Use all CPUs

	b.ResetTimer()
	for b.Loop() {
		_ = pb.BuildTilesBatch(jobs)
	}
}

func BenchmarkFeatureIndex(b *testing.B) {
	features := makeTestFeatures(10000)
	idx := NewFeatureIndex(features, 8)

	id := TileID{Z: 10, X: 512, Y: 512}

	b.ResetTimer()
	for b.Loop() {
		_ = idx.FeaturesForTile(id, DefaultBuffer)
	}
}

func BenchmarkFeaturesForTile(b *testing.B) {
	features := makeTestFeatures(10000)
	id := TileID{Z: 10, X: 512, Y: 512}

	b.ResetTimer()
	for b.Loop() {
		_ = FeaturesForTile(features, id, DefaultBuffer)
	}
}

func BenchmarkCompressPooled(b *testing.B) {
	data := make([]byte, 10000)
	for i := range data {
		data[i] = byte(i % 256)
	}

	b.ResetTimer()
	for b.Loop() {
		_, _ = compressPooled(data)
	}
}
