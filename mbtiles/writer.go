package mbtiles

import (
	"database/sql"
	"fmt"
	"hash/fnv"
	"strconv"

	_ "modernc.org/sqlite"
)

// Writer handles writing tiles to an MBTiles database.
type Writer struct {
	db *sql.DB
}

// Metadata holds the metadata for an MBTiles file.
type Metadata struct {
	Name                       string
	Description                string
	Version                    int
	Type                       string
	Format                     string
	MinZoom                    int
	MaxZoom                    int
	MinLon                     float64
	MinLat                     float64
	MaxLon                     float64
	MaxLat                     float64
	CenterLon                  float64
	CenterLat                  float64
	CenterZoom                 int
	Attribution                string
	Generator                  string
	JSON                       string
	AntimeridianAdjustedBounds string
}

// Open creates a new MBTiles file and initializes the schema.
func Open(path string, force bool) (*Writer, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	w := &Writer{db: db}

	// Set pragmas for performance
	pragmas := []string{
		"PRAGMA synchronous=0",
		"PRAGMA locking_mode=EXCLUSIVE",
		"PRAGMA journal_mode=DELETE",
	}

	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("failed to set pragma: %w", err)
		}
	}

	// Create tables
	if err := w.createSchema(force); err != nil {
		_ = db.Close()
		return nil, err
	}

	return w, nil
}

func (w *Writer) createSchema(force bool) error {
	// Create metadata table
	_, err := w.db.Exec("CREATE TABLE IF NOT EXISTS metadata (name text, value text)")
	if err != nil && !force {
		return fmt.Errorf("failed to create metadata table: %w", err)
	}

	// Create unique index on metadata
	_, err = w.db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS name ON metadata (name)")
	if err != nil && !force {
		return fmt.Errorf("failed to create metadata index: %w", err)
	}

	// Create map table (maps z/x/y to content hash)
	_, err = w.db.Exec(`CREATE TABLE IF NOT EXISTS map (
		zoom_level INTEGER,
		tile_column INTEGER,
		tile_row INTEGER,
		tile_id TEXT
	)`)
	if err != nil && !force {
		return fmt.Errorf("failed to create map table: %w", err)
	}

	// Create unique index on map
	_, err = w.db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS map_index ON map (zoom_level, tile_column, tile_row)")
	if err != nil && !force {
		return fmt.Errorf("failed to create map index: %w", err)
	}

	// Create images table (maps content hash to tile data)
	_, err = w.db.Exec(`CREATE TABLE IF NOT EXISTS images (
		zoom_level INTEGER,
		tile_data BLOB,
		tile_id TEXT
	)`)
	if err != nil && !force {
		return fmt.Errorf("failed to create images table: %w", err)
	}

	// Create unique index on images
	_, err = w.db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS images_id ON images (zoom_level, tile_id)")
	if err != nil && !force {
		return fmt.Errorf("failed to create images index: %w", err)
	}

	// Create tiles view
	_, err = w.db.Exec(`CREATE VIEW IF NOT EXISTS tiles AS
		SELECT map.zoom_level AS zoom_level,
			   map.tile_column AS tile_column,
			   map.tile_row AS tile_row,
			   images.tile_data AS tile_data
		FROM map JOIN images ON images.tile_id = map.tile_id AND images.zoom_level = map.zoom_level`)
	if err != nil && !force {
		return fmt.Errorf("failed to create tiles view: %w", err)
	}

	return nil
}

// WriteTile writes a tile to the database.
func (w *Writer) WriteTile(z, x, y int, data []byte) error {
	// Calculate content hash
	h := fnv.New64a()
	h.Write(data)
	hash := strconv.FormatUint(h.Sum64(), 10)

	// Insert into images (replace if exists)
	_, err := w.db.Exec(
		"INSERT OR REPLACE INTO images (zoom_level, tile_id, tile_data) VALUES (?, ?, ?)",
		z, hash, data,
	)
	if err != nil {
		return fmt.Errorf("failed to insert tile image: %w", err)
	}

	// Insert into map
	// Note: MBTiles uses TMS scheme where y is flipped
	tmsY := (1 << z) - 1 - y
	_, err = w.db.Exec(
		"INSERT INTO map (zoom_level, tile_column, tile_row, tile_id) VALUES (?, ?, ?, ?)",
		z, x, tmsY, hash,
	)
	if err != nil {
		return fmt.Errorf("failed to insert tile map: %w", err)
	}

	return nil
}

// WriteMetadata writes the metadata to the database.
func (w *Writer) WriteMetadata(m *Metadata) error {
	meta := map[string]string{
		"name":        m.Name,
		"description": m.Description,
		"version":     strconv.Itoa(m.Version),
		"type":        m.Type,
		"format":      m.Format,
		"minzoom":     strconv.Itoa(m.MinZoom),
		"maxzoom":     strconv.Itoa(m.MaxZoom),
		"bounds":      fmt.Sprintf("%f,%f,%f,%f", m.MinLon, m.MinLat, m.MaxLon, m.MaxLat),
		"center":      fmt.Sprintf("%f,%f,%d", m.CenterLon, m.CenterLat, m.CenterZoom),
	}

	if m.Attribution != "" {
		meta["attribution"] = m.Attribution
	}
	if m.Generator != "" {
		meta["generator"] = m.Generator
	}
	if m.JSON != "" {
		meta["json"] = m.JSON
	}
	if m.AntimeridianAdjustedBounds != "" {
		meta["antimeridian_adjusted_bounds"] = m.AntimeridianAdjustedBounds
	}

	for name, value := range meta {
		_, err := w.db.Exec(
			"INSERT OR REPLACE INTO metadata (name, value) VALUES (?, ?)",
			name, value,
		)
		if err != nil {
			return fmt.Errorf("failed to insert metadata %s: %w", name, err)
		}
	}

	return nil
}

// EraseZoom deletes all tiles at a specific zoom level.
func (w *Writer) EraseZoom(z int) error {
	_, err := w.db.Exec("DELETE FROM map WHERE zoom_level = ?", z)
	if err != nil {
		return fmt.Errorf("failed to delete from map: %w", err)
	}

	_, err = w.db.Exec("DELETE FROM images WHERE zoom_level = ?", z)
	if err != nil {
		return fmt.Errorf("failed to delete from images: %w", err)
	}

	return nil
}

// Close closes the database connection.
func (w *Writer) Close() error {
	// Run ANALYZE before closing
	if _, err := w.db.Exec("ANALYZE"); err != nil {
		return fmt.Errorf("failed to analyze: %w", err)
	}

	return w.db.Close()
}

// BeginBatch starts a transaction for batch operations.
func (w *Writer) BeginBatch() (*sql.Tx, error) {
	return w.db.Begin()
}
