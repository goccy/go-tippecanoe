package mbtiles

import (
	"sort"

	"github.com/goccy/go-tippecanoe/mvt"
)

// DecodeToJSON decodes all tiles and returns the JSON representation.
func (r *Reader) DecodeToJSON(excludeFields []string) (*mvt.DecodedOutput, error) {
	// Get metadata
	metadata, err := r.GetMetadata()
	if err != nil {
		return nil, err
	}

	// Filter out excluded fields
	filteredMetadata := make(map[string]string)
	for k, v := range metadata {
		excluded := false
		for _, field := range excludeFields {
			if k == field {
				excluded = true
				break
			}
		}
		if !excluded {
			filteredMetadata[k] = v
		}
	}

	// Get all tiles
	tiles, err := r.GetAllTiles()
	if err != nil {
		return nil, err
	}

	// Sort tiles by z, x, y
	sort.Slice(tiles, func(i, j int) bool {
		if tiles[i].Z != tiles[j].Z {
			return tiles[i].Z < tiles[j].Z
		}
		if tiles[i].X != tiles[j].X {
			return tiles[i].X < tiles[j].X
		}
		return tiles[i].Y < tiles[j].Y
	})

	output := &mvt.DecodedOutput{
		Type:       "FeatureCollection",
		Properties: filteredMetadata,
		Features:   make([]mvt.DecodedTileOutput, 0, len(tiles)),
	}

	for _, coord := range tiles {
		data, err := r.GetTile(coord.Z, coord.X, coord.Y)
		if err != nil {
			return nil, err
		}
		if data == nil {
			continue
		}

		// Decode the tile
		tile := mvt.NewTile()
		_, err = tile.Decode(data)
		if err != nil {
			return nil, err
		}

		// Convert to GeoJSON
		tileOutput := tile.ToGeoJSON(coord.Z, coord.X, coord.Y)
		if tileOutput != nil {
			output.Features = append(output.Features, *tileOutput)
		}
	}

	return output, nil
}

// DecodeAllTiles decodes all tiles and returns them as a map.
func (r *Reader) DecodeAllTiles() (map[TileCoord]*mvt.Tile, error) {
	tiles, err := r.GetAllTiles()
	if err != nil {
		return nil, err
	}

	result := make(map[TileCoord]*mvt.Tile, len(tiles))

	for _, coord := range tiles {
		data, err := r.GetTile(coord.Z, coord.X, coord.Y)
		if err != nil {
			return nil, err
		}
		if data == nil {
			continue
		}

		tile := mvt.NewTile()
		_, err = tile.Decode(data)
		if err != nil {
			return nil, err
		}

		result[coord] = tile
	}

	return result, nil
}
