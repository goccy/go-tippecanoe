package mbtiles

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// Reader handles reading tiles from an MBTiles database.
type Reader struct {
	db *sql.DB
}

// TileCoord represents a tile coordinate.
type TileCoord struct {
	Z int
	X int
	Y int
}

// OpenReader opens an existing MBTiles file for reading.
func OpenReader(path string) (*Reader, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	return &Reader{db: db}, nil
}

// GetTile retrieves a single tile.
func (r *Reader) GetTile(z, x, y int) ([]byte, error) {
	// MBTiles uses TMS scheme where y is flipped
	tmsY := (1 << z) - 1 - y

	var data []byte
	err := r.db.QueryRow(
		"SELECT tile_data FROM tiles WHERE zoom_level = ? AND tile_column = ? AND tile_row = ?",
		z, x, tmsY,
	).Scan(&data)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get tile: %w", err)
	}

	return data, nil
}

// GetTilesAtZoom returns all tile coordinates at a given zoom level.
func (r *Reader) GetTilesAtZoom(z int) ([]TileCoord, error) {
	rows, err := r.db.Query(
		"SELECT tile_column, tile_row FROM map WHERE zoom_level = ?",
		z,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query tiles: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var tiles []TileCoord
	for rows.Next() {
		var x, tmsY int
		if err := rows.Scan(&x, &tmsY); err != nil {
			return nil, fmt.Errorf("failed to scan tile: %w", err)
		}

		// Convert TMS y back to regular y
		y := (1 << z) - 1 - tmsY
		tiles = append(tiles, TileCoord{Z: z, X: x, Y: y})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error: %w", err)
	}

	return tiles, nil
}

// GetMetadata returns all metadata as a map.
func (r *Reader) GetMetadata() (map[string]string, error) {
	rows, err := r.db.Query("SELECT name, value FROM metadata")
	if err != nil {
		return nil, fmt.Errorf("failed to query metadata: %w", err)
	}
	defer func() { _ = rows.Close() }()

	metadata := make(map[string]string)
	for rows.Next() {
		var name, value string
		if err := rows.Scan(&name, &value); err != nil {
			return nil, fmt.Errorf("failed to scan metadata: %w", err)
		}
		metadata[name] = value
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error: %w", err)
	}

	return metadata, nil
}

// GetAllTiles returns all tiles in the database.
func (r *Reader) GetAllTiles() ([]TileCoord, error) {
	rows, err := r.db.Query("SELECT zoom_level, tile_column, tile_row FROM map")
	if err != nil {
		return nil, fmt.Errorf("failed to query tiles: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var tiles []TileCoord
	for rows.Next() {
		var z, x, tmsY int
		if err := rows.Scan(&z, &x, &tmsY); err != nil {
			return nil, fmt.Errorf("failed to scan tile: %w", err)
		}

		y := (1 << z) - 1 - tmsY
		tiles = append(tiles, TileCoord{Z: z, X: x, Y: y})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error: %w", err)
	}

	return tiles, nil
}

// Close closes the database connection.
func (r *Reader) Close() error {
	return r.db.Close()
}
