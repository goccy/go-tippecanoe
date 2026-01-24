package tile

import (
	"bytes"
	"compress/gzip"
	"io"
	"slices"
	"testing"

	"github.com/goccy/go-tippecanoe/geometry"
	"github.com/goccy/go-tippecanoe/mvt"
	"github.com/goccy/go-tippecanoe/serial"
)

func TestNewBuilder(t *testing.T) {
	b := NewBuilder()

	if b.Extent != DefaultExtent {
		t.Errorf("Extent = %d, want %d", b.Extent, DefaultExtent)
	}
	if b.Buffer != DefaultBuffer {
		t.Errorf("Buffer = %d, want %d", b.Buffer, DefaultBuffer)
	}
	if b.LineDetail != DefaultLineDetail {
		t.Errorf("LineDetail = %d, want %d", b.LineDetail, DefaultLineDetail)
	}
	if !b.Compress {
		t.Error("Compress should be true by default")
	}
}

func TestTileID(t *testing.T) {
	id := TileID{Z: 5, X: 10, Y: 15}

	if id.Z != 5 {
		t.Errorf("Z = %d, want 5", id.Z)
	}
	if id.X != 10 {
		t.Errorf("X = %d, want 10", id.X)
	}
	if id.Y != 15 {
		t.Errorf("Y = %d, want 15", id.Y)
	}
}

func TestBuildTilePoint(t *testing.T) {
	b := NewBuilder()
	b.Compress = false

	// Create a point feature at (0, 0)
	f := serial.NewFeature()
	f.T = int8(geometry.GeomTypePoint)
	f.Geometry = geometry.DrawVec{
		geometry.NewDraw(geometry.OpMoveTo, 1<<30, 1<<30),
	}
	f.CalculateBBox()

	// Build tile at zoom 0 (covers the whole world)
	id := TileID{Z: 0, X: 0, Y: 0}
	data, err := b.BuildTile(id, []*serial.Feature{f}, "test")
	if err != nil {
		t.Fatalf("BuildTile() error = %v", err)
	}

	if len(data) == 0 {
		t.Error("BuildTile() returned empty data")
	}

	// Decode and verify
	tile := &mvt.Tile{}
	_, err = tile.Decode(data)
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}

	if len(tile.Layers) != 1 {
		t.Fatalf("len(Layers) = %d, want 1", len(tile.Layers))
	}

	layer := &tile.Layers[0]
	if layer.Name != "test" {
		t.Errorf("Layer.Name = %s, want test", layer.Name)
	}
}

func TestBuildTileCompressed(t *testing.T) {
	b := NewBuilder()
	b.Compress = true

	f := serial.NewFeature()
	f.T = int8(geometry.GeomTypePoint)
	f.Geometry = geometry.DrawVec{
		geometry.NewDraw(geometry.OpMoveTo, 1<<30, 1<<30),
	}
	f.CalculateBBox()

	id := TileID{Z: 0, X: 0, Y: 0}
	data, err := b.BuildTile(id, []*serial.Feature{f}, "test")
	if err != nil {
		t.Fatalf("BuildTile() error = %v", err)
	}

	// Verify it's gzip compressed
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("gzip.NewReader() error = %v (not gzip?)", err)
	}
	defer func() { _ = gr.Close() }()

	decompressed, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("io.ReadAll() error = %v", err)
	}

	// Decode decompressed data
	tile := &mvt.Tile{}
	_, err = tile.Decode(decompressed)
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}

	if len(tile.Layers) != 1 {
		t.Fatalf("len(Layers) = %d, want 1", len(tile.Layers))
	}
}

func TestBuildTileEmpty(t *testing.T) {
	b := NewBuilder()
	b.Compress = false

	// No features
	id := TileID{Z: 0, X: 0, Y: 0}
	data, err := b.BuildTile(id, []*serial.Feature{}, "test")
	if err != nil {
		t.Fatalf("BuildTile() error = %v", err)
	}

	// Should still produce valid MVT (with empty layer)
	tile := &mvt.Tile{}
	_, err = tile.Decode(data)
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}

	if len(tile.Layers) != 1 {
		t.Fatalf("len(Layers) = %d, want 1", len(tile.Layers))
	}

	if len(tile.Layers[0].Features) != 0 {
		t.Errorf("len(Features) = %d, want 0", len(tile.Layers[0].Features))
	}
}

func TestNewTileSet(t *testing.T) {
	ts := NewTileSet(0, 5)

	if ts.MinZoom != 0 {
		t.Errorf("MinZoom = %d, want 0", ts.MinZoom)
	}
	if ts.MaxZoom != 5 {
		t.Errorf("MaxZoom = %d, want 5", ts.MaxZoom)
	}
	if ts.Tiles == nil {
		t.Error("Tiles is nil")
	}
}

func TestTileSetAddFeature(t *testing.T) {
	ts := NewTileSet(0, 1)

	f := serial.NewFeature()
	f.BBox = [4]int64{0, 0, 1 << 31, 1 << 31}

	ts.AddFeature(f)

	tiles := ts.GetTiles()
	if len(tiles) == 0 {
		t.Error("GetTiles() returned empty")
	}

	// At zoom 0, should have tile 0/0/0
	hasZ0 := false
	for _, id := range tiles {
		if id.Z == 0 && id.X == 0 && id.Y == 0 {
			hasZ0 = true
			break
		}
	}
	if !hasZ0 {
		t.Error("Missing tile 0/0/0")
	}
}

func TestFeaturesForTile(t *testing.T) {
	// Feature at top-left quadrant
	f1 := serial.NewFeature()
	f1.BBox = [4]int64{0, 0, 1 << 30, 1 << 30}

	// Feature at bottom-right quadrant
	f2 := serial.NewFeature()
	f2.BBox = [4]int64{1<<31 + 1<<30, 1<<31 + 1<<30, 1<<32 - 1, 1<<32 - 1}

	features := []*serial.Feature{f1, f2}

	// Check zoom 1, tile (0,0) - should include f1
	id := TileID{Z: 1, X: 0, Y: 0}
	result := FeaturesForTile(features, id, 0)

	if len(result) != 1 {
		t.Errorf("len(FeaturesForTile) = %d, want 1", len(result))
	}
}

func TestBuildTileWithProperties(t *testing.T) {
	b := NewBuilder()
	b.Compress = false

	f := serial.NewFeature()
	f.T = int8(geometry.GeomTypePoint)
	f.Geometry = geometry.DrawVec{
		geometry.NewDraw(geometry.OpMoveTo, 1<<30, 1<<30),
	}
	f.SetProperty("name", serial.NewStringVal("Test Point"))
	f.SetProperty("population", serial.NewDoubleVal(12345))
	f.SetProperty("capital", serial.NewBoolVal(true))
	f.CalculateBBox()

	id := TileID{Z: 0, X: 0, Y: 0}
	data, err := b.BuildTile(id, []*serial.Feature{f}, "places")
	if err != nil {
		t.Fatalf("BuildTile() error = %v", err)
	}

	tile := &mvt.Tile{}
	_, err = tile.Decode(data)
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}

	if len(tile.Layers) != 1 {
		t.Fatalf("len(Layers) = %d, want 1", len(tile.Layers))
	}

	layer := &tile.Layers[0]
	if layer.Name != "places" {
		t.Errorf("Layer.Name = %s, want places", layer.Name)
	}

	if len(layer.Features) != 1 {
		t.Fatalf("len(Features) = %d, want 1", len(layer.Features))
	}

	// Check that keys are present
	if !slices.Contains(layer.Keys, "name") {
		t.Error("Missing key 'name' in layer")
	}
}
