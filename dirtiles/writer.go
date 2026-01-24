// Package dirtiles implements directory-based tile storage.
package dirtiles

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Metadata contains tileset metadata.
type Metadata struct {
	Name        string
	Description string
	Version     int
	Attribution string
	Format      string
	Type        string
	MinZoom     int
	MaxZoom     int
	Bounds      [4]float64 // [minLon, minLat, maxLon, maxLat]
	Center      [3]float64 // [lon, lat, zoom]

	// JSON-encoded fields
	VectorLayers string
	TileStats    string

	// Generator info
	Generator        string
	GeneratorOptions string
}

// Writer writes tiles to a directory structure.
type Writer struct {
	basePath string
	metadata Metadata
	format   string // "pbf", "png", etc.
}

// NewWriter creates a new directory tiles writer.
// basePath should be the directory path (e.g., "/path/to/tiles").
func NewWriter(basePath string, m Metadata) (*Writer, error) {
	// Create base directory if it doesn't exist
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create base directory: %w", err)
	}

	format := m.Format
	if format == "" {
		format = "pbf"
	}

	return &Writer{
		basePath: basePath,
		metadata: m,
		format:   format,
	}, nil
}

// AddTile adds a tile to the directory.
// The tile is written to {basePath}/{z}/{x}/{y}.{format}
func (w *Writer) AddTile(z, x, y int, data []byte) error {
	// Create directory for this zoom level and x coordinate
	dir := filepath.Join(w.basePath, fmt.Sprintf("%d", z), fmt.Sprintf("%d", x))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create tile directory: %w", err)
	}

	// Write tile file
	filename := filepath.Join(dir, fmt.Sprintf("%d.%s", y, w.format))
	if err := os.WriteFile(filename, data, 0644); err != nil {
		return fmt.Errorf("failed to write tile: %w", err)
	}

	return nil
}

// WriteMetadata writes the metadata.json file.
func (w *Writer) WriteMetadata() error {
	m := make(map[string]any)

	if w.metadata.Name != "" {
		m["name"] = w.metadata.Name
	}
	if w.metadata.Description != "" {
		m["description"] = w.metadata.Description
	}
	if w.metadata.Format != "" {
		m["format"] = w.metadata.Format
	}
	if w.metadata.Type != "" {
		m["type"] = w.metadata.Type
	}
	if w.metadata.Version > 0 {
		m["version"] = fmt.Sprintf("%d", w.metadata.Version)
	}
	if w.metadata.Attribution != "" {
		m["attribution"] = w.metadata.Attribution
	}

	m["minzoom"] = fmt.Sprintf("%d", w.metadata.MinZoom)
	m["maxzoom"] = fmt.Sprintf("%d", w.metadata.MaxZoom)

	// Bounds
	m["bounds"] = fmt.Sprintf("%f,%f,%f,%f",
		w.metadata.Bounds[0], w.metadata.Bounds[1],
		w.metadata.Bounds[2], w.metadata.Bounds[3])

	// Center
	m["center"] = fmt.Sprintf("%f,%f,%d",
		w.metadata.Center[0], w.metadata.Center[1],
		int(w.metadata.Center[2]))

	if w.metadata.Generator != "" {
		m["generator"] = w.metadata.Generator
	}
	if w.metadata.GeneratorOptions != "" {
		m["generator_options"] = w.metadata.GeneratorOptions
	}

	// JSON-encoded fields go into a separate "json" field
	if w.metadata.VectorLayers != "" || w.metadata.TileStats != "" {
		jsonObj := make(map[string]any)

		if w.metadata.VectorLayers != "" {
			var layers any
			if err := json.Unmarshal([]byte(w.metadata.VectorLayers), &layers); err == nil {
				jsonObj["vector_layers"] = layers
			}
		}

		if w.metadata.TileStats != "" {
			var stats any
			if err := json.Unmarshal([]byte(w.metadata.TileStats), &stats); err == nil {
				jsonObj["tilestats"] = stats
			}
		}

		jsonBytes, err := json.Marshal(jsonObj)
		if err == nil {
			m["json"] = string(jsonBytes)
		}
	}

	// Write metadata.json
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	metadataPath := filepath.Join(w.basePath, "metadata.json")
	if err := os.WriteFile(metadataPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write metadata: %w", err)
	}

	return nil
}

// Close finalizes the writer by writing metadata.
func (w *Writer) Close() error {
	return w.WriteMetadata()
}

// Reader reads tiles from a directory structure.
type Reader struct {
	basePath string
	format   string
	metadata map[string]string
}

// OpenReader opens a directory tiles for reading.
func OpenReader(basePath string) (*Reader, error) {
	// Check if directory exists
	info, err := os.Stat(basePath)
	if err != nil {
		return nil, fmt.Errorf("failed to access directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("path is not a directory")
	}

	// Try to read metadata
	metadata := make(map[string]string)
	metadataPath := filepath.Join(basePath, "metadata.json")
	if data, err := os.ReadFile(metadataPath); err == nil {
		var m map[string]any
		if err := json.Unmarshal(data, &m); err == nil {
			for k, v := range m {
				if s, ok := v.(string); ok {
					metadata[k] = s
				}
			}
		}
	}

	format := "pbf"
	if f, ok := metadata["format"]; ok {
		format = f
	}

	return &Reader{
		basePath: basePath,
		format:   format,
		metadata: metadata,
	}, nil
}

// GetTile retrieves a tile by z/x/y coordinates.
func (r *Reader) GetTile(z, x, y int) ([]byte, error) {
	filename := filepath.Join(r.basePath, fmt.Sprintf("%d", z), fmt.Sprintf("%d", x), fmt.Sprintf("%d.%s", y, r.format))

	data, err := os.ReadFile(filename)
	if os.IsNotExist(err) {
		return nil, nil // Tile not found
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read tile: %w", err)
	}

	return data, nil
}

// GetMetadata returns the metadata.
func (r *Reader) GetMetadata() map[string]string {
	return r.metadata
}

// Close closes the reader (no-op for directory-based storage).
func (r *Reader) Close() error {
	return nil
}

// HasSuffix checks if a path looks like a directory tiles path.
// This is a heuristic check.
func HasSuffix(path string) bool {
	// Check if it's a directory or doesn't have a file extension
	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		return true
	}
	// Check if it doesn't have a known extension
	ext := filepath.Ext(path)
	return ext == "" || ext == "/"
}

// TilePath returns the path to a tile file.
func TilePath(basePath string, z, x, y int, format string) string {
	return filepath.Join(basePath, fmt.Sprintf("%d", z), fmt.Sprintf("%d", x), fmt.Sprintf("%d.%s", y, format))
}
