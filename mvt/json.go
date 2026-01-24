package mvt

import (
	"encoding/json"
	"fmt"
	"math"
)

// DecodedOutput represents the JSON format of decoded tiles (tippecanoe-decode output).
type DecodedOutput struct {
	Type       string                 `json:"type"`
	Properties map[string]string      `json:"properties"`
	Features   []DecodedTileOutput    `json:"features"`
}

// DecodedTileOutput represents a single decoded tile.
type DecodedTileOutput struct {
	Type       string               `json:"type"`
	Properties TileProperties       `json:"properties"`
	Features   []DecodedLayerOutput `json:"features"`
}

// TileProperties represents tile coordinate properties.
type TileProperties struct {
	Zoom int `json:"zoom"`
	X    int `json:"x"`
	Y    int `json:"y"`
}

// DecodedLayerOutput represents a decoded layer within a tile.
type DecodedLayerOutput struct {
	Type       string          `json:"type"`
	Properties LayerProperties `json:"properties"`
	Features   []GeoJSONFeature `json:"features"`
}

// LayerProperties represents layer metadata.
type LayerProperties struct {
	Layer   string `json:"layer"`
	Version int    `json:"version"`
	Extent  uint32 `json:"extent"`
}

// GeoJSONFeature represents a GeoJSON feature.
type GeoJSONFeature struct {
	Type       string                 `json:"type"`
	ID         interface{}            `json:"id,omitempty"`
	Properties map[string]interface{} `json:"properties"`
	Geometry   *GeoJSONGeometry       `json:"geometry"`
}

// GeoJSONGeometry represents a GeoJSON geometry.
type GeoJSONGeometry struct {
	Type        string      `json:"type"`
	Coordinates interface{} `json:"coordinates"`
}

// ToGeoJSON converts a tile to GeoJSON format (as used by tippecanoe-decode).
func (t *Tile) ToGeoJSON(z, x, y int) *DecodedTileOutput {
	output := &DecodedTileOutput{
		Type: "FeatureCollection",
		Properties: TileProperties{
			Zoom: z,
			X:    x,
			Y:    y,
		},
		Features: make([]DecodedLayerOutput, 0, len(t.Layers)),
	}

	for i := range t.Layers {
		layer := &t.Layers[i]
		layerOutput := DecodedLayerOutput{
			Type: "FeatureCollection",
			Properties: LayerProperties{
				Layer:   layer.Name,
				Version: layer.Version,
				Extent:  layer.Extent,
			},
			Features: make([]GeoJSONFeature, 0, len(layer.Features)),
		}

		for j := range layer.Features {
			feature := &layer.Features[j]
			geoFeature := featureToGeoJSON(feature, layer, z, x, y)
			if geoFeature != nil {
				layerOutput.Features = append(layerOutput.Features, *geoFeature)
			}
		}

		output.Features = append(output.Features, layerOutput)
	}

	return output
}

// featureToGeoJSON converts an MVT feature to GeoJSON.
func featureToGeoJSON(f *Feature, layer *Layer, z, x, y int) *GeoJSONFeature {
	properties := make(map[string]interface{})

	// Convert tags to properties
	for i := 0; i+1 < len(f.Tags); i += 2 {
		keyIdx := f.Tags[i]
		valIdx := f.Tags[i+1]

		if int(keyIdx) >= len(layer.Keys) || int(valIdx) >= len(layer.Values) {
			continue
		}

		key := layer.Keys[keyIdx]
		val := layer.Values[valIdx]

		properties[key] = valueToInterface(val)
	}

	// Convert geometry
	geom := geometryToGeoJSON(f.Geometry, f.Type, layer.Extent, z, x, y)
	if geom == nil {
		return nil
	}

	result := &GeoJSONFeature{
		Type:       "Feature",
		Properties: properties,
		Geometry:   geom,
	}

	if f.HasID {
		result.ID = f.ID
	}

	return result
}

// valueToInterface converts an MVT value to a Go interface{}.
func valueToInterface(v Value) interface{} {
	switch v.Type {
	case ValueTypeString:
		return v.StringValue
	case ValueTypeFloat:
		return float64(v.FloatValue)
	case ValueTypeDouble:
		return v.DoubleValue
	case ValueTypeInt:
		return v.IntValue
	case ValueTypeUint:
		return v.UintValue
	case ValueTypeSint:
		return v.SintValue
	case ValueTypeBool:
		return v.BoolValue
	case ValueTypeNull:
		return nil
	default:
		return nil
	}
}

// geometryToGeoJSON converts MVT geometry to GeoJSON geometry.
func geometryToGeoJSON(geoms []Geometry, geomType int, extent uint32, z, x, y int) *GeoJSONGeometry {
	if len(geoms) == 0 {
		return nil
	}

	switch geomType {
	case GeomTypePoint:
		return pointToGeoJSON(geoms, extent, z, x, y)
	case GeomTypeLineString:
		return lineStringToGeoJSON(geoms, extent, z, x, y)
	case GeomTypePolygon:
		return polygonToGeoJSON(geoms, extent, z, x, y)
	default:
		return nil
	}
}

// tileToLonLat converts tile coordinates to longitude/latitude.
func tileToLonLat(px, py int64, extent uint32, z, x, y int) (lon, lat float64) {
	// Convert pixel coordinates to tile fraction
	tileX := float64(x) + float64(px)/float64(extent)
	tileY := float64(y) + float64(py)/float64(extent)

	// Convert to lon/lat
	lon = tileX/float64(uint64(1)<<uint(z))*360.0 - 180.0

	n := math.Pi - 2*math.Pi*tileY/float64(uint64(1)<<uint(z))
	lat = 180.0 / math.Pi * math.Atan(math.Sinh(n))

	// Round to 6 decimal places
	lon = math.Round(lon*1000000) / 1000000
	lat = math.Round(lat*1000000) / 1000000

	return lon, lat
}

// pointToGeoJSON converts point geometry to GeoJSON.
func pointToGeoJSON(geoms []Geometry, extent uint32, z, x, y int) *GeoJSONGeometry {
	var points [][2]float64

	for _, g := range geoms {
		if g.Op == OpMoveTo {
			lon, lat := tileToLonLat(g.X, g.Y, extent, z, x, y)
			points = append(points, [2]float64{lon, lat})
		}
	}

	if len(points) == 0 {
		return nil
	}

	if len(points) == 1 {
		return &GeoJSONGeometry{
			Type:        "Point",
			Coordinates: points[0],
		}
	}

	return &GeoJSONGeometry{
		Type:        "MultiPoint",
		Coordinates: points,
	}
}

// lineStringToGeoJSON converts linestring geometry to GeoJSON.
func lineStringToGeoJSON(geoms []Geometry, extent uint32, z, x, y int) *GeoJSONGeometry {
	var lines [][][2]float64
	var currentLine [][2]float64

	for _, g := range geoms {
		switch g.Op {
		case OpMoveTo:
			if len(currentLine) > 0 {
				lines = append(lines, currentLine)
			}
			lon, lat := tileToLonLat(g.X, g.Y, extent, z, x, y)
			currentLine = [][2]float64{{lon, lat}}
		case OpLineTo:
			lon, lat := tileToLonLat(g.X, g.Y, extent, z, x, y)
			currentLine = append(currentLine, [2]float64{lon, lat})
		}
	}

	if len(currentLine) > 0 {
		lines = append(lines, currentLine)
	}

	if len(lines) == 0 {
		return nil
	}

	if len(lines) == 1 {
		return &GeoJSONGeometry{
			Type:        "LineString",
			Coordinates: lines[0],
		}
	}

	return &GeoJSONGeometry{
		Type:        "MultiLineString",
		Coordinates: lines,
	}
}

// polygonToGeoJSON converts polygon geometry to GeoJSON.
func polygonToGeoJSON(geoms []Geometry, extent uint32, z, x, y int) *GeoJSONGeometry {
	var polygons [][][][2]float64
	var currentPolygon [][][2]float64
	var currentRing [][2]float64

	for _, g := range geoms {
		switch g.Op {
		case OpMoveTo:
			lon, lat := tileToLonLat(g.X, g.Y, extent, z, x, y)
			currentRing = [][2]float64{{lon, lat}}
		case OpLineTo:
			lon, lat := tileToLonLat(g.X, g.Y, extent, z, x, y)
			currentRing = append(currentRing, [2]float64{lon, lat})
		case OpClosePath:
			if len(currentRing) > 0 {
				// Close the ring
				currentRing = append(currentRing, currentRing[0])

				// Check if this is an outer ring or hole based on winding order
				if isClockwise(currentRing) {
					// This is an outer ring - start a new polygon
					if len(currentPolygon) > 0 {
						polygons = append(polygons, currentPolygon)
					}
					currentPolygon = [][][2]float64{currentRing}
				} else {
					// This is a hole - add to current polygon
					currentPolygon = append(currentPolygon, currentRing)
				}
				currentRing = nil
			}
		}
	}

	if len(currentPolygon) > 0 {
		polygons = append(polygons, currentPolygon)
	}

	if len(polygons) == 0 {
		return nil
	}

	if len(polygons) == 1 {
		return &GeoJSONGeometry{
			Type:        "Polygon",
			Coordinates: polygons[0],
		}
	}

	return &GeoJSONGeometry{
		Type:        "MultiPolygon",
		Coordinates: polygons,
	}
}

// isClockwise checks if a ring is clockwise (outer ring in GeoJSON/MVT).
func isClockwise(ring [][2]float64) bool {
	sum := 0.0
	for i := 0; i < len(ring)-1; i++ {
		sum += (ring[i+1][0] - ring[i][0]) * (ring[i+1][1] + ring[i][1])
	}
	return sum > 0
}

// MarshalJSON returns the JSON encoding of DecodedOutput.
func (d *DecodedOutput) MarshalJSON() ([]byte, error) {
	type Alias DecodedOutput
	return json.Marshal((*Alias)(d))
}

// FormatJSON returns a formatted JSON string.
func (d *DecodedOutput) FormatJSON() (string, error) {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// String returns a compact JSON string.
func (d *DecodedOutput) String() string {
	data, err := json.Marshal(d)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return string(data)
}
