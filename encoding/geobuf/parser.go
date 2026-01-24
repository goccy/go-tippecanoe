// Package geobuf implements Geobuf (Protocol Buffer encoded GeoJSON) input parsing.
package geobuf

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"

	"github.com/goccy/go-tippecanoe/geometry"
	"github.com/goccy/go-tippecanoe/serial"
)

// Geobuf geometry types
const (
	GeomPoint           = 0
	GeomMultiPoint      = 1
	GeomLineString      = 2
	GeomMultiLineString = 3
	GeomPolygon         = 4
	GeomMultiPolygon    = 5
)

// Geobuf field tags
const (
	// Data message fields
	tagDataKeys       = 1
	tagDataDimensions = 2
	tagDataPrecision  = 3
	tagDataFeatureCollection = 4
	tagDataFeature    = 5
	tagDataGeometry   = 6

	// Feature message fields
	tagFeatureGeometry   = 1
	tagFeatureType       = 11
	tagFeatureIntValues  = 13
	tagFeatureUintValues = 14
	tagFeatureValues     = 15
	tagFeatureProperties = 14 // actually custom_properties
	tagFeatureID         = 12

	// Geometry message fields
	tagGeometryType      = 1
	tagGeometryLengths   = 2
	tagGeometryCoords    = 3
	tagGeometryGeoms     = 4
	tagGeometryValues    = 13
	tagGeometryCustom    = 15

	// Value message fields
	tagValueString      = 1
	tagValueDouble      = 2
	tagValuePosInt      = 3
	tagValueNegInt      = 4
	tagValueBool        = 5
	tagValueJSON        = 6
)

// Parser parses Geobuf files into features.
type Parser struct {
	Layer     int
	LayerName string
	keys      []string
	dim       int
	precision float64
}

// NewParser creates a new Geobuf parser.
func NewParser() *Parser {
	return &Parser{
		LayerName: "geobuf",
		dim:       2,
		precision: 1e6, // default precision
	}
}

// ParseFile parses a Geobuf file and returns features.
func (p *Parser) ParseFile(filename string) ([]*serial.Feature, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	return p.Parse(data)
}

// Parse parses Geobuf data and returns features.
func (p *Parser) Parse(data []byte) ([]*serial.Feature, error) {
	r := &pbReader{data: data}
	var features []*serial.Feature

	for !r.eof() {
		tag, wireType := r.readTag()
		if tag == 0 {
			break
		}

		switch tag {
		case tagDataKeys:
			if wireType == 2 { // length-delimited
				p.keys = append(p.keys, r.readString())
			}
		case tagDataDimensions:
			p.dim = int(r.readVarint())
		case tagDataPrecision:
			p.precision = math.Pow(10, float64(r.readVarint()))
		case tagDataFeatureCollection:
			// FeatureCollection message
			fcData := r.readBytes()
			fcFeatures, err := p.parseFeatureCollection(fcData)
			if err != nil {
				return nil, err
			}
			features = append(features, fcFeatures...)
		case tagDataFeature:
			// Single Feature message
			fData := r.readBytes()
			f, err := p.parseFeature(fData)
			if err != nil {
				return nil, err
			}
			if f != nil {
				features = append(features, f)
			}
		case tagDataGeometry:
			// Single Geometry message
			gData := r.readBytes()
			geom, geomType, err := p.parseGeometry(gData)
			if err != nil {
				return nil, err
			}
			if len(geom) > 0 {
				minX, minY, maxX, maxY := geom.BBox()
				features = append(features, &serial.Feature{
					Layer:    int64(p.Layer),
					T:        geomType,
					Geometry: geom,
					BBox:     [4]int64{minX, minY, maxX, maxY},
				})
			}
		default:
			r.skip(wireType)
		}
	}

	return features, nil
}

func (p *Parser) parseFeatureCollection(data []byte) ([]*serial.Feature, error) {
	r := &pbReader{data: data}
	var features []*serial.Feature

	for !r.eof() {
		tag, wireType := r.readTag()
		if tag == 0 {
			break
		}

		switch tag {
		case 1: // features
			fData := r.readBytes()
			f, err := p.parseFeature(fData)
			if err != nil {
				return nil, err
			}
			if f != nil {
				features = append(features, f)
			}
		case 13: // values
			r.readBytes() // skip custom values
		case 15: // custom_properties
			r.readBytes() // skip
		default:
			r.skip(wireType)
		}
	}

	return features, nil
}

func (p *Parser) parseFeature(data []byte) (*serial.Feature, error) {
	r := &pbReader{data: data}

	var geom geometry.DrawVec
	var geomType int8
	var keys []string
	var values []serial.Val
	var featureID uint64
	var hasID bool
	var propIndices []uint64
	var featureValues []serial.Val

	for !r.eof() {
		tag, wireType := r.readTag()
		if tag == 0 {
			break
		}

		switch tag {
		case tagFeatureGeometry:
			gData := r.readBytes()
			var err error
			geom, geomType, err = p.parseGeometry(gData)
			if err != nil {
				return nil, err
			}
		case tagFeatureID:
			if wireType == 0 { // varint (uint ID)
				featureID = r.readVarint()
				hasID = true
			} else {
				r.skip(wireType)
			}
		case tagFeatureValues:
			vData := r.readBytes()
			val := p.parseValue(vData)
			featureValues = append(featureValues, val)
		case tagFeatureProperties:
			// Property indices (pairs of key index, value index)
			if wireType == 2 { // packed
				pData := r.readBytes()
				pr := &pbReader{data: pData}
				for !pr.eof() {
					propIndices = append(propIndices, pr.readVarint())
				}
			} else {
				propIndices = append(propIndices, r.readVarint())
			}
		default:
			r.skip(wireType)
		}
	}

	// Build keys and values from property indices
	for i := 0; i+1 < len(propIndices); i += 2 {
		keyIdx := propIndices[i]
		valIdx := propIndices[i+1]

		if int(keyIdx) < len(p.keys) {
			keys = append(keys, p.keys[keyIdx])
		}
		if int(valIdx) < len(featureValues) {
			values = append(values, featureValues[valIdx])
		}
	}

	if len(geom) == 0 {
		return nil, nil
	}

	minX, minY, maxX, maxY := geom.BBox()
	return &serial.Feature{
		Layer:      int64(p.Layer),
		T:          geomType,
		Geometry:   geom,
		FullKeys:   keys,
		FullValues: values,
		HasID:      hasID,
		ID:         featureID,
		BBox:       [4]int64{minX, minY, maxX, maxY},
	}, nil
}

func (p *Parser) parseGeometry(data []byte) (geometry.DrawVec, int8, error) {
	r := &pbReader{data: data}

	var geomType int
	var coords []int64
	var lengths []uint64
	var subGeoms [][]byte

	for !r.eof() {
		tag, wireType := r.readTag()
		if tag == 0 {
			break
		}

		switch tag {
		case tagGeometryType:
			geomType = int(r.readVarint())
		case tagGeometryCoords:
			if wireType == 2 { // packed
				cData := r.readBytes()
				cr := &pbReader{data: cData}
				for !cr.eof() {
					coords = append(coords, cr.readSignedVarint())
				}
			} else {
				coords = append(coords, r.readSignedVarint())
			}
		case tagGeometryLengths:
			if wireType == 2 { // packed
				lData := r.readBytes()
				lr := &pbReader{data: lData}
				for !lr.eof() {
					lengths = append(lengths, lr.readVarint())
				}
			} else {
				lengths = append(lengths, r.readVarint())
			}
		case tagGeometryGeoms:
			subGeoms = append(subGeoms, r.readBytes())
		default:
			r.skip(wireType)
		}
	}

	// Convert to DrawVec based on geometry type
	switch geomType {
	case GeomPoint:
		return p.readPoint(coords), int8(geometry.GeomTypePoint), nil
	case GeomMultiPoint:
		return p.readMultiPoint(coords), int8(geometry.GeomTypePoint), nil
	case GeomLineString:
		return p.readLine(coords, false), int8(geometry.GeomTypeLine), nil
	case GeomMultiLineString:
		return p.readMultiLine(coords, lengths), int8(geometry.GeomTypeLine), nil
	case GeomPolygon:
		return p.readPolygon(coords, lengths), int8(geometry.GeomTypePolygon), nil
	case GeomMultiPolygon:
		return p.readMultiPolygon(coords, lengths, subGeoms)
	}

	return nil, 0, nil
}

func (p *Parser) readPoint(coords []int64) geometry.DrawVec {
	if len(coords) < p.dim {
		return nil
	}

	lon := float64(coords[0]) / p.precision
	lat := float64(coords[1]) / p.precision
	x, y := geometry.LonLatToTile(lon, lat, 32)

	return geometry.DrawVec{geometry.NewDraw(geometry.OpMoveTo, x, y)}
}

func (p *Parser) readMultiPoint(coords []int64) geometry.DrawVec {
	var dv geometry.DrawVec
	var prev [2]int64

	for i := 0; i+p.dim-1 < len(coords); i += p.dim {
		prev[0] += coords[i]
		prev[1] += coords[i+1]

		lon := float64(prev[0]) / p.precision
		lat := float64(prev[1]) / p.precision
		x, y := geometry.LonLatToTile(lon, lat, 32)
		dv = append(dv, geometry.NewDraw(geometry.OpMoveTo, x, y))
	}

	return dv
}

func (p *Parser) readLine(coords []int64, closed bool) geometry.DrawVec {
	var dv geometry.DrawVec
	var prev [2]int64

	for i := 0; i+p.dim-1 < len(coords); i += p.dim {
		prev[0] += coords[i]
		prev[1] += coords[i+1]

		lon := float64(prev[0]) / p.precision
		lat := float64(prev[1]) / p.precision
		x, y := geometry.LonLatToTile(lon, lat, 32)

		if i == 0 {
			dv = append(dv, geometry.NewDraw(geometry.OpMoveTo, x, y))
		} else {
			dv = append(dv, geometry.NewDraw(geometry.OpLineTo, x, y))
		}
	}

	if closed && len(dv) > 0 {
		dv = append(dv, geometry.NewDraw(geometry.OpLineTo, dv[0].X, dv[0].Y))
	}

	return dv
}

func (p *Parser) readMultiLine(coords []int64, lengths []uint64) geometry.DrawVec {
	var dv geometry.DrawVec
	offset := 0

	for _, length := range lengths {
		lineCoords := coords[offset : offset+int(length)*p.dim]
		offset += int(length) * p.dim
		dv = append(dv, p.readLine(lineCoords, false)...)
	}

	return dv
}

func (p *Parser) readPolygon(coords []int64, lengths []uint64) geometry.DrawVec {
	var dv geometry.DrawVec
	offset := 0

	for _, length := range lengths {
		ringCoords := coords[offset : offset+int(length)*p.dim]
		offset += int(length) * p.dim
		dv = append(dv, p.readLine(ringCoords, true)...)
	}

	return dv
}

func (p *Parser) readMultiPolygon(coords []int64, lengths []uint64, subGeoms [][]byte) (geometry.DrawVec, int8, error) {
	var dv geometry.DrawVec

	if len(subGeoms) > 0 {
		// MultiPolygon with sub-geometries
		for _, subData := range subGeoms {
			subGeom, _, err := p.parseGeometry(subData)
			if err != nil {
				return nil, 0, err
			}
			dv = append(dv, subGeom...)
		}
	} else if len(lengths) > 0 {
		// MultiPolygon with inline coordinates
		offset := 0
		ringIdx := 0
		for i := 0; i < len(lengths) && ringIdx < len(lengths); i++ {
			numRings := int(lengths[ringIdx])
			ringIdx++

			for j := 0; j < numRings && ringIdx < len(lengths); j++ {
				ringLen := int(lengths[ringIdx])
				ringIdx++

				if offset+ringLen*p.dim <= len(coords) {
					ringCoords := coords[offset : offset+ringLen*p.dim]
					offset += ringLen * p.dim
					dv = append(dv, p.readLine(ringCoords, true)...)
				}
			}
		}
	}

	return dv, int8(geometry.GeomTypePolygon), nil
}

func (p *Parser) parseValue(data []byte) serial.Val {
	r := &pbReader{data: data}

	for !r.eof() {
		tag, wireType := r.readTag()
		if tag == 0 {
			break
		}

		switch tag {
		case tagValueString:
			return serial.NewVal(serial.ValueTypeString, r.readString())
		case tagValueDouble:
			bits := r.readFixed64()
			f := math.Float64frombits(bits)
			return serial.NewDoubleVal(f)
		case tagValuePosInt:
			n := r.readVarint()
			return serial.NewDoubleVal(float64(n))
		case tagValueNegInt:
			n := r.readVarint()
			return serial.NewDoubleVal(-float64(n))
		case tagValueBool:
			if r.readVarint() != 0 {
				return serial.NewBoolVal(true)
			}
			return serial.NewBoolVal(false)
		case tagValueJSON:
			s := r.readString()
			if s == "null" {
				return serial.NewNullVal()
			}
			return serial.NewVal(serial.ValueTypeString, s)
		default:
			r.skip(wireType)
		}
	}

	return serial.NewNullVal()
}

// pbReader is a simple Protocol Buffer reader.
type pbReader struct {
	data []byte
	pos  int
}

func (r *pbReader) eof() bool {
	return r.pos >= len(r.data)
}

func (r *pbReader) readTag() (int, int) {
	if r.eof() {
		return 0, 0
	}
	v := r.readVarint()
	return int(v >> 3), int(v & 7)
}

func (r *pbReader) readVarint() uint64 {
	var v uint64
	var shift uint
	for r.pos < len(r.data) {
		b := r.data[r.pos]
		r.pos++
		v |= uint64(b&0x7f) << shift
		if b < 0x80 {
			break
		}
		shift += 7
	}
	return v
}

func (r *pbReader) readSignedVarint() int64 {
	v := r.readVarint()
	// ZigZag decoding
	return int64((v >> 1) ^ -(v & 1))
}

func (r *pbReader) readFixed64() uint64 {
	if r.pos+8 > len(r.data) {
		return 0
	}
	v := binary.LittleEndian.Uint64(r.data[r.pos:])
	r.pos += 8
	return v
}

func (r *pbReader) readBytes() []byte {
	length := int(r.readVarint())
	if r.pos+length > len(r.data) {
		length = len(r.data) - r.pos
	}
	data := r.data[r.pos : r.pos+length]
	r.pos += length
	return data
}

func (r *pbReader) readString() string {
	return string(r.readBytes())
}

func (r *pbReader) skip(wireType int) {
	switch wireType {
	case 0: // varint
		r.readVarint()
	case 1: // 64-bit
		r.pos += 8
	case 2: // length-delimited
		r.readBytes()
	case 5: // 32-bit
		r.pos += 4
	}
}
