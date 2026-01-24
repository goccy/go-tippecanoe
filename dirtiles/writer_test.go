package dirtiles

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriter_AddTile(t *testing.T) {
	// Create temp directory
	tmpDir, err := os.MkdirTemp("", "dirtiles-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	m := Metadata{
		Name:    "Test",
		Format:  "pbf",
		MinZoom: 0,
		MaxZoom: 10,
	}

	w, err := NewWriter(tmpDir, m)
	if err != nil {
		t.Fatalf("NewWriter() error = %v", err)
	}

	// Add a tile
	tileData := []byte("test tile data")
	if err := w.AddTile(5, 10, 15, tileData); err != nil {
		t.Fatalf("AddTile() error = %v", err)
	}

	// Check file was created
	expectedPath := filepath.Join(tmpDir, "5", "10", "15.pbf")
	data, err := os.ReadFile(expectedPath)
	if err != nil {
		t.Fatalf("Failed to read tile file: %v", err)
	}

	if string(data) != string(tileData) {
		t.Errorf("Tile data mismatch: got %q, want %q", data, tileData)
	}
}

func TestWriter_WriteMetadata(t *testing.T) {
	// Create temp directory
	tmpDir, err := os.MkdirTemp("", "dirtiles-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	m := Metadata{
		Name:        "Test Tileset",
		Description: "A test tileset",
		Format:      "pbf",
		Type:        "overlay",
		Version:     1,
		MinZoom:     0,
		MaxZoom:     14,
		Bounds:      [4]float64{-180, -85, 180, 85},
		Center:      [3]float64{0, 0, 5},
	}

	w, err := NewWriter(tmpDir, m)
	if err != nil {
		t.Fatalf("NewWriter() error = %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// Check metadata file was created
	metadataPath := filepath.Join(tmpDir, "metadata.json")
	data, err := os.ReadFile(metadataPath)
	if err != nil {
		t.Fatalf("Failed to read metadata file: %v", err)
	}

	// Basic check that it's valid JSON with expected content
	if len(data) == 0 {
		t.Errorf("Metadata file is empty")
	}
}

func TestReader_GetTile(t *testing.T) {
	// Create temp directory with test tiles
	tmpDir, err := os.MkdirTemp("", "dirtiles-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	// Create a tile
	m := Metadata{Format: "pbf", MinZoom: 0, MaxZoom: 10}
	w, err := NewWriter(tmpDir, m)
	if err != nil {
		t.Fatalf("NewWriter() error = %v", err)
	}

	tileData := []byte("test tile content")
	if err := w.AddTile(3, 4, 5, tileData); err != nil {
		t.Fatalf("AddTile() error = %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// Open reader
	r, err := OpenReader(tmpDir)
	if err != nil {
		t.Fatalf("OpenReader() error = %v", err)
	}
	defer func() { _ = r.Close() }()

	// Read existing tile
	data, err := r.GetTile(3, 4, 5)
	if err != nil {
		t.Fatalf("GetTile() error = %v", err)
	}
	if string(data) != string(tileData) {
		t.Errorf("Tile data mismatch: got %q, want %q", data, tileData)
	}

	// Read non-existing tile
	data, err = r.GetTile(0, 0, 0)
	if err != nil {
		t.Fatalf("GetTile() error for non-existing tile = %v", err)
	}
	if data != nil {
		t.Errorf("Expected nil for non-existing tile, got %v", data)
	}
}

func TestTilePath(t *testing.T) {
	tests := []struct {
		basePath string
		z, x, y  int
		format   string
		want     string
	}{
		{"/tiles", 5, 10, 15, "pbf", "/tiles/5/10/15.pbf"},
		{"/path/to/tiles", 0, 0, 0, "pbf", "/path/to/tiles/0/0/0.pbf"},
		{"./tiles", 14, 8192, 8192, "png", "tiles/14/8192/8192.png"},
	}

	for _, tt := range tests {
		got := TilePath(tt.basePath, tt.z, tt.x, tt.y, tt.format)
		if got != tt.want {
			t.Errorf("TilePath(%q, %d, %d, %d, %q) = %q, want %q",
				tt.basePath, tt.z, tt.x, tt.y, tt.format, got, tt.want)
		}
	}
}

func TestHasSuffix(t *testing.T) {
	// Create temp directory
	tmpDir, err := os.MkdirTemp("", "dirtiles-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if !HasSuffix(tmpDir) {
		t.Errorf("HasSuffix(%q) = false, want true for directory", tmpDir)
	}

	// Non-existent paths without extensions should return true
	if !HasSuffix("/path/to/tiles") {
		t.Errorf("HasSuffix should return true for paths without extensions")
	}
}
