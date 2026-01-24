package geojson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/goccy/go-tippecanoe/geometry"
)

// GeometryType represents the type of GeoJSON geometry.
type GeometryType string

const (
	GeometryTypePoint           GeometryType = "Point"
	GeometryTypeMultiPoint      GeometryType = "MultiPoint"
	GeometryTypeLineString      GeometryType = "LineString"
	GeometryTypeMultiLineString GeometryType = "MultiLineString"
	GeometryTypePolygon         GeometryType = "Polygon"
	GeometryTypeMultiPolygon    GeometryType = "MultiPolygon"
	GeometryTypeCollection      GeometryType = "GeometryCollection"
)

// GeoJSON represents the top-level GeoJSON object.
type GeoJSON struct {
	Type        string          `json:"type"`
	Features    []Feature       `json:"features,omitempty"`
	Geometry    *Geometry       `json:"geometry,omitempty"`
	Props       json.RawMessage `json:"properties,omitempty"`
	ID          any             `json:"id,omitempty"`
	Coordinates json.RawMessage `json:"coordinates,omitempty"`
	Geometries  []Geometry      `json:"geometries,omitempty"`
}

// Feature represents a GeoJSON Feature.
type Feature struct {
	Type       string                 `json:"type"`
	ID         any            `json:"id,omitempty"`
	Geometry   *Geometry              `json:"geometry"`
	Properties map[string]any `json:"properties"`
}

// Geometry represents a GeoJSON Geometry.
type Geometry struct {
	Type        GeometryType    `json:"type"`
	Coordinates json.RawMessage `json:"coordinates,omitempty"`
	Geometries  []Geometry      `json:"geometries,omitempty"`
}

// ParsedFeature represents a parsed feature with geometry in draw format.
type ParsedFeature struct {
	ID         any
	Geometry   geometry.DrawVec
	GeomType   int
	Properties map[string]any
	MinX       float64
	MinY       float64
	MaxX       float64
	MaxY       float64
}

// Parser parses GeoJSON data.
type Parser struct {
	Zoom int // Target zoom level for coordinate conversion
}

// NewParser creates a new GeoJSON parser.
func NewParser(zoom int) *Parser {
	return &Parser{Zoom: zoom}
}

// ParseFile parses a GeoJSON file.
func (p *Parser) ParseFile(path string) ([]ParsedFeature, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer func() { _ = f.Close() }()

	return p.Parse(f)
}

// Parse parses GeoJSON from a reader.
func (p *Parser) Parse(r io.Reader) ([]ParsedFeature, error) {
	var gj GeoJSON
	decoder := json.NewDecoder(r)

	if err := decoder.Decode(&gj); err != nil {
		return nil, fmt.Errorf("failed to parse GeoJSON: %w", err)
	}

	var features []ParsedFeature

	switch gj.Type {
	case "FeatureCollection":
		for i, f := range gj.Features {
			parsed, err := p.parseFeature(&f)
			if err != nil {
				return nil, fmt.Errorf("failed to parse feature %d: %w", i, err)
			}
			features = append(features, parsed...)
		}

	case "Feature":
		// Single feature wrapped as GeoJSON
		f := Feature{
			Type:       "Feature",
			ID:         gj.ID,
			Geometry:   gj.Geometry,
			Properties: nil,
		}
		if gj.Props != nil {
			_ = json.Unmarshal(gj.Props, &f.Properties)
		}
		parsed, err := p.parseFeature(&f)
		if err != nil {
			return nil, fmt.Errorf("failed to parse feature: %w", err)
		}
		features = append(features, parsed...)

	case "Point", "MultiPoint", "LineString", "MultiLineString", "Polygon", "MultiPolygon", "GeometryCollection":
		// Bare geometry
		f := Feature{
			Type: "Feature",
			Geometry: &Geometry{
				Type:        GeometryType(gj.Type),
				Coordinates: gj.Coordinates,
				Geometries:  gj.Geometries,
			},
			Properties: nil,
		}

		parsed, err := p.parseFeature(&f)
		if err != nil {
			return nil, fmt.Errorf("failed to parse geometry: %w", err)
		}
		features = append(features, parsed...)

	default:
		return nil, fmt.Errorf("unknown GeoJSON type: %s", gj.Type)
	}

	return features, nil
}

func (p *Parser) parseFeature(f *Feature) ([]ParsedFeature, error) {
	if f.Geometry == nil {
		// Null geometry - skip
		return nil, nil
	}

	var results []ParsedFeature

	geoms, geomTypes, err := p.parseGeometry(f.Geometry)
	if err != nil {
		return nil, err
	}

	for i, geom := range geoms {
		pf := ParsedFeature{
			ID:         f.ID,
			Geometry:   geom,
			GeomType:   geomTypes[i],
			Properties: f.Properties,
		}

		// Calculate bounding box
		if len(geom) > 0 {
			pf.MinX = float64(geom[0].X)
			pf.MaxX = float64(geom[0].X)
			pf.MinY = float64(geom[0].Y)
			pf.MaxY = float64(geom[0].Y)

			for _, d := range geom {
				if d.Op == geometry.OpMoveTo || d.Op == geometry.OpLineTo {
					if float64(d.X) < pf.MinX {
						pf.MinX = float64(d.X)
					}
					if float64(d.X) > pf.MaxX {
						pf.MaxX = float64(d.X)
					}
					if float64(d.Y) < pf.MinY {
						pf.MinY = float64(d.Y)
					}
					if float64(d.Y) > pf.MaxY {
						pf.MaxY = float64(d.Y)
					}
				}
			}
		}

		results = append(results, pf)
	}

	return results, nil
}

func (p *Parser) parseGeometry(g *Geometry) ([]geometry.DrawVec, []int, error) {
	switch g.Type {
	case GeometryTypePoint:
		return p.parsePoint(g.Coordinates)

	case GeometryTypeMultiPoint:
		return p.parseMultiPoint(g.Coordinates)

	case GeometryTypeLineString:
		return p.parseLineString(g.Coordinates)

	case GeometryTypeMultiLineString:
		return p.parseMultiLineString(g.Coordinates)

	case GeometryTypePolygon:
		return p.parsePolygon(g.Coordinates)

	case GeometryTypeMultiPolygon:
		return p.parseMultiPolygon(g.Coordinates)

	case GeometryTypeCollection:
		return p.parseGeometryCollection(g.Geometries)

	default:
		return nil, nil, fmt.Errorf("unknown geometry type: %s", g.Type)
	}
}

func (p *Parser) parsePoint(coords json.RawMessage) ([]geometry.DrawVec, []int, error) {
	var coord []float64
	if err := json.Unmarshal(coords, &coord); err != nil {
		return nil, nil, err
	}
	if len(coord) < 2 {
		return nil, nil, errors.New("point requires at least 2 coordinates")
	}

	x, y := geometry.LonLatToTile(coord[0], coord[1], 32)
	dv := geometry.DrawVec{
		geometry.NewDraw(geometry.OpMoveTo, x, y),
	}

	return []geometry.DrawVec{dv}, []int{geometry.GeomTypePoint}, nil
}

func (p *Parser) parseMultiPoint(coords json.RawMessage) ([]geometry.DrawVec, []int, error) {
	var points [][]float64
	if err := json.Unmarshal(coords, &points); err != nil {
		return nil, nil, err
	}

	var dv geometry.DrawVec
	for _, coord := range points {
		if len(coord) < 2 {
			continue
		}
		x, y := geometry.LonLatToTile(coord[0], coord[1], 32)
		dv = append(dv, geometry.NewDraw(geometry.OpMoveTo, x, y))
	}

	return []geometry.DrawVec{dv}, []int{geometry.GeomTypePoint}, nil
}

func (p *Parser) parseLineString(coords json.RawMessage) ([]geometry.DrawVec, []int, error) {
	var line [][]float64
	if err := json.Unmarshal(coords, &line); err != nil {
		return nil, nil, err
	}

	dv := p.coordsToDrawVec(line, false)
	return []geometry.DrawVec{dv}, []int{geometry.GeomTypeLine}, nil
}

func (p *Parser) parseMultiLineString(coords json.RawMessage) ([]geometry.DrawVec, []int, error) {
	var lines [][][]float64
	if err := json.Unmarshal(coords, &lines); err != nil {
		return nil, nil, err
	}

	var dv geometry.DrawVec
	for _, line := range lines {
		dv = append(dv, p.coordsToDrawVec(line, false)...)
	}

	return []geometry.DrawVec{dv}, []int{geometry.GeomTypeLine}, nil
}

func (p *Parser) parsePolygon(coords json.RawMessage) ([]geometry.DrawVec, []int, error) {
	var rings [][][]float64
	if err := json.Unmarshal(coords, &rings); err != nil {
		return nil, nil, err
	}

	var dv geometry.DrawVec
	for _, ring := range rings {
		dv = append(dv, p.coordsToDrawVec(ring, true)...)
	}

	return []geometry.DrawVec{dv}, []int{geometry.GeomTypePolygon}, nil
}

func (p *Parser) parseMultiPolygon(coords json.RawMessage) ([]geometry.DrawVec, []int, error) {
	var polygons [][][][]float64
	if err := json.Unmarshal(coords, &polygons); err != nil {
		return nil, nil, err
	}

	var dv geometry.DrawVec
	for _, polygon := range polygons {
		for _, ring := range polygon {
			dv = append(dv, p.coordsToDrawVec(ring, true)...)
		}
	}

	return []geometry.DrawVec{dv}, []int{geometry.GeomTypePolygon}, nil
}

func (p *Parser) parseGeometryCollection(geometries []Geometry) ([]geometry.DrawVec, []int, error) {
	var results []geometry.DrawVec
	var types []int

	for i := range geometries {
		geoms, geomTypes, err := p.parseGeometry(&geometries[i])
		if err != nil {
			return nil, nil, err
		}
		results = append(results, geoms...)
		types = append(types, geomTypes...)
	}

	return results, types, nil
}

func (p *Parser) coordsToDrawVec(coords [][]float64, closePath bool) geometry.DrawVec {
	if len(coords) == 0 {
		return nil
	}

	var dv geometry.DrawVec

	for i, coord := range coords {
		if len(coord) < 2 {
			continue
		}

		x, y := geometry.LonLatToTile(coord[0], coord[1], 32)

		if i == 0 {
			dv = append(dv, geometry.NewDraw(geometry.OpMoveTo, x, y))
		} else {
			dv = append(dv, geometry.NewDraw(geometry.OpLineTo, x, y))
		}
	}

	if closePath && len(dv) > 1 {
		dv = append(dv, geometry.NewDraw(geometry.OpClosePath, 0, 0))
	}

	return dv
}
