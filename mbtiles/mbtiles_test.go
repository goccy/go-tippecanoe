package mbtiles

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriter_WriteTile(t *testing.T) {
	// Create temp file
	tmpDir, err := os.MkdirTemp("", "mbtiles-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	dbPath := filepath.Join(tmpDir, "test.mbtiles")

	w, err := Open(dbPath, false)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = w.Close() }()

	// Write a tile
	tileData := []byte("test tile data")
	if err := w.WriteTile(5, 10, 15, tileData); err != nil {
		t.Fatalf("WriteTile() error = %v", err)
	}
}

func TestWriter_WriteMetadata(t *testing.T) {
	// Create temp file
	tmpDir, err := os.MkdirTemp("", "mbtiles-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	dbPath := filepath.Join(tmpDir, "test.mbtiles")

	w, err := Open(dbPath, false)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = w.Close() }()

	meta := &Metadata{
		Name:        "Test Tileset",
		Description: "A test tileset",
		Version:     1,
		Type:        "overlay",
		Format:      "pbf",
		MinZoom:     0,
		MaxZoom:     14,
		MinLon:      -180,
		MinLat:      -85,
		MaxLon:      180,
		MaxLat:      85,
		CenterLon:   0,
		CenterLat:   0,
		CenterZoom:  5,
	}

	if err := w.WriteMetadata(meta); err != nil {
		t.Fatalf("WriteMetadata() error = %v", err)
	}
}

func TestWriter_EraseZoom(t *testing.T) {
	// Create temp file
	tmpDir, err := os.MkdirTemp("", "mbtiles-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	dbPath := filepath.Join(tmpDir, "test.mbtiles")

	w, err := Open(dbPath, false)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = w.Close() }()

	// Write tiles at different zoom levels
	if err := w.WriteTile(5, 10, 15, []byte("zoom 5")); err != nil {
		t.Fatalf("WriteTile() error = %v", err)
	}
	if err := w.WriteTile(6, 10, 15, []byte("zoom 6")); err != nil {
		t.Fatalf("WriteTile() error = %v", err)
	}

	// Erase zoom level 5
	if err := w.EraseZoom(5); err != nil {
		t.Fatalf("EraseZoom() error = %v", err)
	}
}

func TestReader_GetTile(t *testing.T) {
	// Create temp file
	tmpDir, err := os.MkdirTemp("", "mbtiles-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	dbPath := filepath.Join(tmpDir, "test.mbtiles")

	// Write
	w, err := Open(dbPath, false)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	tileData := []byte("test tile content")
	if err := w.WriteTile(3, 4, 5, tileData); err != nil {
		t.Fatalf("WriteTile() error = %v", err)
	}

	meta := &Metadata{
		Name:    "Test",
		Format:  "pbf",
		MinZoom: 0,
		MaxZoom: 14,
	}
	if err := w.WriteMetadata(meta); err != nil {
		t.Fatalf("WriteMetadata() error = %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// Read
	r, err := OpenReader(dbPath)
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

func TestReader_GetMetadata(t *testing.T) {
	// Create temp file
	tmpDir, err := os.MkdirTemp("", "mbtiles-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	dbPath := filepath.Join(tmpDir, "test.mbtiles")

	// Write
	w, err := Open(dbPath, false)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	meta := &Metadata{
		Name:        "Test Tileset",
		Description: "A test tileset",
		Format:      "pbf",
	}
	if err := w.WriteMetadata(meta); err != nil {
		t.Fatalf("WriteMetadata() error = %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	// Read
	r, err := OpenReader(dbPath)
	if err != nil {
		t.Fatalf("OpenReader() error = %v", err)
	}
	defer func() { _ = r.Close() }()

	metadata, err := r.GetMetadata()
	if err != nil {
		t.Fatalf("GetMetadata() error = %v", err)
	}

	if metadata["name"] != "Test Tileset" {
		t.Errorf("metadata[name] = %q, want %q", metadata["name"], "Test Tileset")
	}
	if metadata["description"] != "A test tileset" {
		t.Errorf("metadata[description] = %q, want %q", metadata["description"], "A test tileset")
	}
	if metadata["format"] != "pbf" {
		t.Errorf("metadata[format] = %q, want %q", metadata["format"], "pbf")
	}
}
