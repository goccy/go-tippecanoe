package tile

import (
	"bytes"
	"compress/gzip"
	"sort"

	"github.com/goccy/go-tippecanoe/geometry"
	"github.com/goccy/go-tippecanoe/mvt"
	"github.com/goccy/go-tippecanoe/serial"
)

// Default values for tile generation.
const (
	DefaultExtent     = 4096
	DefaultBuffer     = 5
	DefaultLineDetail = 12
)

// TileID represents a tile coordinate.
type TileID struct {
	Z int
	X int
	Y int
}

// Builder builds vector tiles from features.
type Builder struct {
	Extent     uint32
	Buffer     int64
	LineDetail int

	// Compression
	Compress bool
}

// NewBuilder creates a new tile builder with default settings.
func NewBuilder() *Builder {
	return &Builder{
		Extent:     DefaultExtent,
		Buffer:     DefaultBuffer,
		LineDetail: DefaultLineDetail,
		Compress:   true,
	}
}

// BuildTile builds a single tile from the given features (single layer).
func (b *Builder) BuildTile(id TileID, features []*serial.Feature, layerName string) ([]byte, error) {
	return b.BuildTileMultiLayer(id, features, []string{layerName})
}

// BuildTileMultiLayer builds a single tile from the given features with multiple layers.
func (b *Builder) BuildTileMultiLayer(id TileID, features []*serial.Feature, layerNames []string) ([]byte, error) {
	// Group features by layer
	featuresByLayer := make(map[int64][]*serial.Feature)
	for _, f := range features {
		featuresByLayer[f.Layer] = append(featuresByLayer[f.Layer], f)
	}

	// Calculate tile bounds in world coordinates
	area := int64(1) << (32 - id.Z)
	minX := int64(id.X) * area
	minY := int64(id.Y) * area
	maxX := minX + area
	maxY := minY + area

	// Buffer in world coordinates
	bufferWorld := b.Buffer * area / 256

	// Build layers in order
	var layers []mvt.Layer
	for i, layerName := range layerNames {
		layerFeatures := featuresByLayer[int64(i)]
		if len(layerFeatures) == 0 {
			continue
		}

		// Sort features by Hilbert index within layer for consistent spatial ordering
		sort.Slice(layerFeatures, func(a, b int) bool {
			return layerFeatures[a].Index < layerFeatures[b].Index
		})

		layer := mvt.NewLayer(layerName)
		layer.Extent = b.Extent

		for _, f := range layerFeatures {
			// Quick bounding box check - need to translate bbox to tile-local coordinates first
			localBBox := [4]int64{
				f.BBox[0] - minX,
				f.BBox[1] - minY,
				f.BBox[2] - minX,
				f.BBox[3] - minY,
			}
			check := geometry.QuickCheck(localBBox, id.Z, b.Buffer)
			if check == -1 {
				// Completely outside - skip
				continue
			}

			// Convert feature to tile coordinates
			tileFeature := b.featureToTile(f, id, minX, minY, maxX, maxY, bufferWorld)
			if tileFeature == nil {
				continue
			}

			// Convert to MVT feature and add to layer
			mvtFeature := tileFeature.ToMVTFeature(layer)
			if len(mvtFeature.Geometry) > 0 {
				layer.Features = append(layer.Features, mvtFeature)
			}
		}

		if len(layer.Features) > 0 {
			layers = append(layers, *layer)
		}
	}

	if len(layers) == 0 {
		return nil, nil
	}

	// Create tile
	tile := &mvt.Tile{
		Layers: layers,
	}

	// Encode to MVT
	data, err := tile.Encode()
	if err != nil {
		return nil, err
	}

	// Compress if enabled
	if b.Compress {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		if _, err := gz.Write(data); err != nil {
			return nil, err
		}
		if err := gz.Close(); err != nil {
			return nil, err
		}
		data = buf.Bytes()
	}

	return data, nil
}

// featureToTile converts a feature to tile-local coordinates.
func (b *Builder) featureToTile(f *serial.Feature, id TileID, minX, minY, _, _, _ int64) *serial.Feature {
	if len(f.Geometry) == 0 {
		return nil
	}

	// Clone the geometry
	geom := make(geometry.DrawVec, len(f.Geometry))
	copy(geom, f.Geometry)

	// Translate to tile origin
	for i := range geom {
		geom[i].X -= minX
		geom[i].Y -= minY
	}

	// Clip based on geometry type
	switch f.T {
	case int8(geometry.GeomTypePoint):
		geom = geometry.ClipPointZoom(geom, id.Z, b.Buffer)
	case int8(geometry.GeomTypeLine):
		geom = geometry.ClipLinesZoom(geom, id.Z, b.Buffer)
	case int8(geometry.GeomTypePolygon):
		geom = geometry.ClipPolygonZoom(geom, id.Z, b.Buffer)
	}

	if len(geom) == 0 {
		return nil
	}

	// Scale to tile coordinates (extent)
	detail := b.LineDetail
	geom = geometry.ToTileScale(geom, id.Z, detail)

	// Remove redundant points (shift=0 since coordinates are already in tile scale)
	geom = geometry.RemoveNoop(geom, int(f.T), 0)

	if len(geom) == 0 {
		return nil
	}

	// Validate geometry: LineString must have at least 2 points (MoveTo + LineTo)
	if f.T == int8(geometry.GeomTypeLine) {
		lineToCount := 0
		for _, d := range geom {
			if d.Op == geometry.OpLineTo {
				lineToCount++
			}
		}
		if lineToCount == 0 {
			return nil // Invalid LineString
		}
	}

	// Create new feature with tile geometry
	result := &serial.Feature{
		Layer:             f.Layer,
		Segment:           f.Segment,
		Seq:               f.Seq,
		T:                 f.T,
		FeatureMinZoom:    f.FeatureMinZoom,
		HasID:             f.HasID,
		ID:                f.ID,
		TippecanoeMinZoom: f.TippecanoeMinZoom,
		TippecanoeMaxZoom: f.TippecanoeMaxZoom,
		Geometry:          geom,
		FullKeys:          f.FullKeys,
		FullValues:        f.FullValues,
		Z:                 id.Z,
		TX:                id.X,
		TY:                id.Y,
	}

	return result
}

// TileSet represents a collection of tiles to be generated.
type TileSet struct {
	MinZoom int
	MaxZoom int
	Tiles   map[TileID]bool
}

// NewTileSet creates a new tile set.
func NewTileSet(minZoom, maxZoom int) *TileSet {
	return &TileSet{
		MinZoom: minZoom,
		MaxZoom: maxZoom,
		Tiles:   make(map[TileID]bool),
	}
}

// AddFeature adds tiles that cover the given feature's bounding box.
func (ts *TileSet) AddFeature(f *serial.Feature) {
	for z := ts.MinZoom; z <= ts.MaxZoom; z++ {
		ts.addFeatureAtZoom(f, z)
	}
}

func (ts *TileSet) addFeatureAtZoom(f *serial.Feature, z int) {
	// Convert bounding box to tile coordinates
	area := int64(1) << (32 - z)

	minTX := int(f.BBox[0] / area)
	minTY := int(f.BBox[1] / area)
	maxTX := int(f.BBox[2] / area)
	maxTY := int(f.BBox[3] / area)

	// Clamp to valid tile range
	maxTile := (1 << z) - 1
	if minTX < 0 {
		minTX = 0
	}
	if minTY < 0 {
		minTY = 0
	}
	if maxTX > maxTile {
		maxTX = maxTile
	}
	if maxTY > maxTile {
		maxTY = maxTile
	}

	// Add all tiles in the range
	for tx := minTX; tx <= maxTX; tx++ {
		for ty := minTY; ty <= maxTY; ty++ {
			ts.Tiles[TileID{Z: z, X: tx, Y: ty}] = true
		}
	}
}

// GetTiles returns all tile IDs in the set.
func (ts *TileSet) GetTiles() []TileID {
	tiles := make([]TileID, 0, len(ts.Tiles))
	for id := range ts.Tiles {
		tiles = append(tiles, id)
	}
	return tiles
}

// FeaturesForTile returns features that potentially intersect the given tile.
func FeaturesForTile(features []*serial.Feature, id TileID, buffer int64) []*serial.Feature {
	var result []*serial.Feature

	// Calculate tile bounds in world coordinates
	area := int64(1) << (32 - id.Z)
	bufferWorld := buffer * area / 256

	tileMinX := int64(id.X)*area - bufferWorld
	tileMinY := int64(id.Y)*area - bufferWorld
	tileMaxX := int64(id.X+1)*area + bufferWorld
	tileMaxY := int64(id.Y+1)*area + bufferWorld

	for _, f := range features {
		// Check if feature bbox intersects tile bbox
		if f.BBox[2] < tileMinX || f.BBox[0] > tileMaxX ||
			f.BBox[3] < tileMinY || f.BBox[1] > tileMaxY {
			continue // No intersection
		}
		result = append(result, f)
	}

	return result
}
