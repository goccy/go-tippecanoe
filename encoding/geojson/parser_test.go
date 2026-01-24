package geojson

import (
	"strings"
	"testing"

	"github.com/goccy/go-tippecanoe/geometry"
)

func TestParsePoint(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"geometry": {
			"type": "Point",
			"coordinates": [-122.4194, 37.7749]
		},
		"properties": {
			"name": "San Francisco"
		}
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 1 {
		t.Fatalf("len(features) = %d, want 1", len(features))
	}

	f := features[0]
	if f.GeomType != geometry.GeomTypePoint {
		t.Errorf("GeomType = %d, want %d", f.GeomType, geometry.GeomTypePoint)
	}

	if len(f.Geometry) != 1 {
		t.Fatalf("len(Geometry) = %d, want 1", len(f.Geometry))
	}

	if f.Geometry[0].Op != geometry.OpMoveTo {
		t.Errorf("Op = %d, want %d", f.Geometry[0].Op, geometry.OpMoveTo)
	}

	if name, ok := f.Properties["name"].(string); !ok || name != "San Francisco" {
		t.Errorf("Properties[name] = %v, want 'San Francisco'", f.Properties["name"])
	}
}

func TestParseLineString(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"geometry": {
			"type": "LineString",
			"coordinates": [
				[-122.4194, 37.7749],
				[-73.9857, 40.7484],
				[-87.6298, 41.8781]
			]
		},
		"properties": {}
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 1 {
		t.Fatalf("len(features) = %d, want 1", len(features))
	}

	f := features[0]
	if f.GeomType != geometry.GeomTypeLine {
		t.Errorf("GeomType = %d, want %d", f.GeomType, geometry.GeomTypeLine)
	}

	if len(f.Geometry) != 3 {
		t.Fatalf("len(Geometry) = %d, want 3", len(f.Geometry))
	}

	// First point should be MoveTo
	if f.Geometry[0].Op != geometry.OpMoveTo {
		t.Errorf("Geometry[0].Op = %d, want %d", f.Geometry[0].Op, geometry.OpMoveTo)
	}

	// Remaining points should be LineTo
	for i := 1; i < len(f.Geometry); i++ {
		if f.Geometry[i].Op != geometry.OpLineTo {
			t.Errorf("Geometry[%d].Op = %d, want %d", i, f.Geometry[i].Op, geometry.OpLineTo)
		}
	}
}

func TestParsePolygon(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"geometry": {
			"type": "Polygon",
			"coordinates": [[
				[0, 0],
				[10, 0],
				[10, 10],
				[0, 10],
				[0, 0]
			]]
		},
		"properties": {}
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 1 {
		t.Fatalf("len(features) = %d, want 1", len(features))
	}

	f := features[0]
	if f.GeomType != geometry.GeomTypePolygon {
		t.Errorf("GeomType = %d, want %d", f.GeomType, geometry.GeomTypePolygon)
	}

	// 5 points + ClosePath
	if len(f.Geometry) < 5 {
		t.Fatalf("len(Geometry) = %d, want >= 5", len(f.Geometry))
	}

	// Should have ClosePath at the end
	last := f.Geometry[len(f.Geometry)-1]
	if last.Op != geometry.OpClosePath {
		t.Errorf("Last Op = %d, want %d", last.Op, geometry.OpClosePath)
	}
}

func TestParseFeatureCollection(t *testing.T) {
	geojson := `{
		"type": "FeatureCollection",
		"features": [
			{
				"type": "Feature",
				"geometry": {
					"type": "Point",
					"coordinates": [0, 0]
				},
				"properties": {"id": 1}
			},
			{
				"type": "Feature",
				"geometry": {
					"type": "Point",
					"coordinates": [10, 10]
				},
				"properties": {"id": 2}
			}
		]
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 2 {
		t.Fatalf("len(features) = %d, want 2", len(features))
	}
}

func TestParseMultiPoint(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"geometry": {
			"type": "MultiPoint",
			"coordinates": [
				[0, 0],
				[10, 10],
				[20, 20]
			]
		},
		"properties": {}
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 1 {
		t.Fatalf("len(features) = %d, want 1", len(features))
	}

	f := features[0]
	if f.GeomType != geometry.GeomTypePoint {
		t.Errorf("GeomType = %d, want %d", f.GeomType, geometry.GeomTypePoint)
	}

	if len(f.Geometry) != 3 {
		t.Errorf("len(Geometry) = %d, want 3", len(f.Geometry))
	}

	// All should be MoveTo for MultiPoint
	for i, g := range f.Geometry {
		if g.Op != geometry.OpMoveTo {
			t.Errorf("Geometry[%d].Op = %d, want %d", i, g.Op, geometry.OpMoveTo)
		}
	}
}

func TestParseMultiLineString(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"geometry": {
			"type": "MultiLineString",
			"coordinates": [
				[[0, 0], [10, 10]],
				[[20, 20], [30, 30]]
			]
		},
		"properties": {}
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 1 {
		t.Fatalf("len(features) = %d, want 1", len(features))
	}

	f := features[0]
	if f.GeomType != geometry.GeomTypeLine {
		t.Errorf("GeomType = %d, want %d", f.GeomType, geometry.GeomTypeLine)
	}

	// Two lines, each with 2 points = 4 total
	if len(f.Geometry) != 4 {
		t.Errorf("len(Geometry) = %d, want 4", len(f.Geometry))
	}
}

func TestParseMultiPolygon(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"geometry": {
			"type": "MultiPolygon",
			"coordinates": [
				[[[0, 0], [10, 0], [10, 10], [0, 10], [0, 0]]],
				[[[20, 20], [30, 20], [30, 30], [20, 30], [20, 20]]]
			]
		},
		"properties": {}
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 1 {
		t.Fatalf("len(features) = %d, want 1", len(features))
	}

	f := features[0]
	if f.GeomType != geometry.GeomTypePolygon {
		t.Errorf("GeomType = %d, want %d", f.GeomType, geometry.GeomTypePolygon)
	}
}

func TestParseGeometryCollection(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"geometry": {
			"type": "GeometryCollection",
			"geometries": [
				{
					"type": "Point",
					"coordinates": [0, 0]
				},
				{
					"type": "LineString",
					"coordinates": [[10, 10], [20, 20]]
				}
			]
		},
		"properties": {}
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	// GeometryCollection produces separate features for each geometry
	if len(features) != 2 {
		t.Fatalf("len(features) = %d, want 2", len(features))
	}

	if features[0].GeomType != geometry.GeomTypePoint {
		t.Errorf("features[0].GeomType = %d, want %d", features[0].GeomType, geometry.GeomTypePoint)
	}

	if features[1].GeomType != geometry.GeomTypeLine {
		t.Errorf("features[1].GeomType = %d, want %d", features[1].GeomType, geometry.GeomTypeLine)
	}
}

func TestParseNullGeometry(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"geometry": null,
		"properties": {}
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	// Null geometry should be skipped
	if len(features) != 0 {
		t.Errorf("len(features) = %d, want 0", len(features))
	}
}

func TestParseWithID(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"id": 42,
		"geometry": {
			"type": "Point",
			"coordinates": [0, 0]
		},
		"properties": {}
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 1 {
		t.Fatalf("len(features) = %d, want 1", len(features))
	}

	if features[0].ID != float64(42) {
		t.Errorf("ID = %v, want 42", features[0].ID)
	}
}

func TestParseBareGeometry(t *testing.T) {
	geojson := `{
		"type": "Point",
		"coordinates": [0, 0]
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 1 {
		t.Fatalf("len(features) = %d, want 1", len(features))
	}

	if features[0].GeomType != geometry.GeomTypePoint {
		t.Errorf("GeomType = %d, want %d", features[0].GeomType, geometry.GeomTypePoint)
	}
}

func TestParseBoundingBox(t *testing.T) {
	geojson := `{
		"type": "Feature",
		"geometry": {
			"type": "LineString",
			"coordinates": [
				[-10, -20],
				[30, 40]
			]
		},
		"properties": {}
	}`

	parser := NewParser(32)
	features, err := parser.Parse(strings.NewReader(geojson))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	f := features[0]

	// Bounding box should be calculated
	if f.MinX >= f.MaxX {
		t.Error("MinX >= MaxX")
	}
	if f.MinY >= f.MaxY {
		t.Error("MinY >= MaxY")
	}
}
