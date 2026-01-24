package mvt

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// IsCompressed checks if the data is gzip or zlib compressed.
func IsCompressed(data []byte) bool {
	if len(data) < 2 {
		return false
	}
	// zlib: 0x78 0x9C
	// gzip: 0x1F 0x8B
	return (data[0] == 0x78 && data[1] == 0x9C) ||
		(data[0] == 0x1F && data[1] == 0x8B)
}

// Decompress decompresses gzip or zlib compressed data.
func Decompress(data []byte) ([]byte, error) {
	if len(data) < 2 {
		return nil, errors.New("data too short to decompress")
	}

	var reader io.ReadCloser
	var err error

	if data[0] == 0x1F && data[1] == 0x8B {
		// gzip
		reader, err = gzip.NewReader(bytes.NewReader(data))
	} else {
		// zlib
		reader, err = zlib.NewReader(bytes.NewReader(data))
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create decompressor: %w", err)
	}
	defer func() { _ = reader.Close() }()

	result, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to decompress: %w", err)
	}

	return result, nil
}

// Decode decodes an MVT tile from protobuf format.
func (t *Tile) Decode(data []byte) (wasCompressed bool, err error) {
	t.Layers = nil

	// Check for compression
	if IsCompressed(data) {
		wasCompressed = true
		data, err = Decompress(data)
		if err != nil {
			return wasCompressed, err
		}
	}

	reader := newProtoReader(data)

	for reader.hasMore() {
		tag, wireType, err := reader.readTag()
		if err != nil {
			return wasCompressed, err
		}

		switch tag {
		case 3: // layer
			if wireType != 2 {
				return wasCompressed, fmt.Errorf("invalid wire type for layer: %d", wireType)
			}
			layerData, err := reader.readBytes()
			if err != nil {
				return wasCompressed, err
			}
			layer, err := decodeLayer(layerData)
			if err != nil {
				return wasCompressed, err
			}
			t.Layers = append(t.Layers, *layer)

		default:
			if err := reader.skip(wireType); err != nil {
				return wasCompressed, err
			}
		}
	}

	return wasCompressed, nil
}

func decodeLayer(data []byte) (*Layer, error) {
	layer := &Layer{
		keyDedup:   make(map[string]int),
		valueDedup: make(map[Value]int),
	}

	reader := newProtoReader(data)

	// Temporary storage for features (need to decode geometry after reading all data)
	var rawFeatures []rawFeatureData
	featureSeq := 0

	for reader.hasMore() {
		tag, wireType, err := reader.readTag()
		if err != nil {
			return nil, err
		}

		switch tag {
		case 1: // name
			if wireType != 2 {
				return nil, fmt.Errorf("invalid wire type for name: %d", wireType)
			}
			layer.Name, err = reader.readString()
			if err != nil {
				return nil, err
			}

		case 3: // key
			if wireType != 2 {
				return nil, fmt.Errorf("invalid wire type for key: %d", wireType)
			}
			key, err := reader.readString()
			if err != nil {
				return nil, err
			}
			layer.Keys = append(layer.Keys, key)

		case 4: // value
			if wireType != 2 {
				return nil, fmt.Errorf("invalid wire type for value: %d", wireType)
			}
			valueData, err := reader.readBytes()
			if err != nil {
				return nil, err
			}
			value, err := decodeValue(valueData)
			if err != nil {
				return nil, err
			}
			layer.Values = append(layer.Values, *value)

		case 5: // extent
			if wireType != 0 {
				return nil, fmt.Errorf("invalid wire type for extent: %d", wireType)
			}
			v, err := reader.readVarint()
			if err != nil {
				return nil, err
			}
			layer.Extent = uint32(v)

		case 15: // version
			if wireType != 0 {
				return nil, fmt.Errorf("invalid wire type for version: %d", wireType)
			}
			v, err := reader.readVarint()
			if err != nil {
				return nil, err
			}
			layer.Version = int(v)

		case 2: // feature
			if wireType != 2 {
				return nil, fmt.Errorf("invalid wire type for feature: %d", wireType)
			}
			featureData, err := reader.readBytes()
			if err != nil {
				return nil, err
			}
			rf, err := decodeRawFeature(featureData)
			if err != nil {
				return nil, err
			}
			rf.seq = featureSeq
			featureSeq++
			rawFeatures = append(rawFeatures, *rf)

		default:
			if err := reader.skip(wireType); err != nil {
				return nil, err
			}
		}
	}

	// Now decode features with geometry
	for _, rf := range rawFeatures {
		feature := Feature{
			ID:    rf.id,
			HasID: rf.hasID,
			Tags:  rf.tags,
			Type:  rf.typ,
			Seq:   rf.seq,
		}

		// Decode geometry
		feature.Geometry = decodeGeometry(rf.geoms)

		layer.Features = append(layer.Features, feature)
	}

	return layer, nil
}

type rawFeatureData struct {
	id    uint64
	hasID bool
	tags  []uint32
	typ   int
	geoms []uint32
	seq   int
}

func decodeRawFeature(data []byte) (*rawFeatureData, error) {
	rf := &rawFeatureData{}
	reader := newProtoReader(data)

	for reader.hasMore() {
		tag, wireType, err := reader.readTag()
		if err != nil {
			return nil, err
		}

		switch tag {
		case 1: // id
			if wireType != 0 {
				return nil, fmt.Errorf("invalid wire type for id: %d", wireType)
			}
			rf.id, err = reader.readVarint()
			if err != nil {
				return nil, err
			}
			rf.hasID = true

		case 2: // tags
			if wireType != 2 {
				return nil, fmt.Errorf("invalid wire type for tags: %d", wireType)
			}
			rf.tags, err = reader.readPackedUint32()
			if err != nil {
				return nil, err
			}

		case 3: // type
			if wireType != 0 {
				return nil, fmt.Errorf("invalid wire type for type: %d", wireType)
			}
			v, err := reader.readVarint()
			if err != nil {
				return nil, err
			}
			rf.typ = int(v)

		case 4: // geometry
			if wireType != 2 {
				return nil, fmt.Errorf("invalid wire type for geometry: %d", wireType)
			}
			rf.geoms, err = reader.readPackedUint32()
			if err != nil {
				return nil, err
			}

		default:
			if err := reader.skip(wireType); err != nil {
				return nil, err
			}
		}
	}

	return rf, nil
}

func decodeGeometry(geoms []uint32) []Geometry {
	var result []Geometry
	var px, py int64

	for i := 0; i < len(geoms); {
		cmd := geoms[i]
		op := int(cmd & 7)
		count := int(cmd >> 3)
		i++

		switch op {
		case OpMoveTo, OpLineTo:
			for k := 0; k < count && i+1 < len(geoms); k++ {
				px += int64(decodeZigzag32(geoms[i]))
				py += int64(decodeZigzag32(geoms[i+1]))
				i += 2

				result = append(result, Geometry{
					Op: op,
					X:  px,
					Y:  py,
				})
			}
		case OpClosePath:
			for k := 0; k < count; k++ {
				result = append(result, Geometry{
					Op: op,
					X:  0,
					Y:  0,
				})
			}
		}
	}

	return result
}

func decodeZigzag32(n uint32) int32 {
	return int32((n >> 1)) ^ (-(int32(n & 1)))
}

func decodeValue(data []byte) (*Value, error) {
	value := &Value{Type: ValueTypeNull}
	reader := newProtoReader(data)

	for reader.hasMore() {
		tag, wireType, err := reader.readTag()
		if err != nil {
			return nil, err
		}

		switch tag {
		case 1: // string
			if wireType != 2 {
				return nil, fmt.Errorf("invalid wire type for string value: %d", wireType)
			}
			value.Type = ValueTypeString
			value.StringValue, err = reader.readString()
			if err != nil {
				return nil, err
			}

		case 2: // float
			if wireType != 5 {
				return nil, fmt.Errorf("invalid wire type for float value: %d", wireType)
			}
			bits, err := reader.readFixed32()
			if err != nil {
				return nil, err
			}
			value.Type = ValueTypeFloat
			value.FloatValue = math.Float32frombits(bits)

		case 3: // double
			if wireType != 1 {
				return nil, fmt.Errorf("invalid wire type for double value: %d", wireType)
			}
			bits, err := reader.readFixed64()
			if err != nil {
				return nil, err
			}
			value.Type = ValueTypeDouble
			value.DoubleValue = math.Float64frombits(bits)

		case 4: // int
			if wireType != 0 {
				return nil, fmt.Errorf("invalid wire type for int value: %d", wireType)
			}
			v, err := reader.readVarint()
			if err != nil {
				return nil, err
			}
			value.Type = ValueTypeInt
			value.IntValue = int64(v)

		case 5: // uint
			if wireType != 0 {
				return nil, fmt.Errorf("invalid wire type for uint value: %d", wireType)
			}
			v, err := reader.readVarint()
			if err != nil {
				return nil, err
			}
			value.Type = ValueTypeUint
			value.UintValue = v

		case 6: // sint
			if wireType != 0 {
				return nil, fmt.Errorf("invalid wire type for sint value: %d", wireType)
			}
			v, err := reader.readVarint()
			if err != nil {
				return nil, err
			}
			value.Type = ValueTypeSint
			value.SintValue = int64(v>>1) ^ (-(int64(v & 1)))

		case 7: // bool
			if wireType != 0 {
				return nil, fmt.Errorf("invalid wire type for bool value: %d", wireType)
			}
			v, err := reader.readVarint()
			if err != nil {
				return nil, err
			}
			value.Type = ValueTypeBool
			value.BoolValue = v != 0

		default:
			if err := reader.skip(wireType); err != nil {
				return nil, err
			}
		}
	}

	return value, nil
}

// protoReader is a simple protobuf reader.
type protoReader struct {
	data []byte
	pos  int
}

func newProtoReader(data []byte) *protoReader {
	return &protoReader{data: data, pos: 0}
}

func (r *protoReader) hasMore() bool {
	return r.pos < len(r.data)
}

func (r *protoReader) readTag() (field int, wireType int, err error) {
	v, err := r.readVarint()
	if err != nil {
		return 0, 0, err
	}
	field = int(v >> 3)
	wireType = int(v & 7)
	return field, wireType, nil
}

func (r *protoReader) readVarint() (uint64, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	v, n := binary.Uvarint(r.data[r.pos:])
	if n <= 0 {
		return 0, errors.New("invalid varint")
	}
	r.pos += n
	return v, nil
}

func (r *protoReader) readBytes() ([]byte, error) {
	length, err := r.readVarint()
	if err != nil {
		return nil, err
	}
	if r.pos+int(length) > len(r.data) {
		return nil, io.ErrUnexpectedEOF
	}
	result := r.data[r.pos : r.pos+int(length)]
	r.pos += int(length)
	return result, nil
}

func (r *protoReader) readString() (string, error) {
	b, err := r.readBytes()
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (r *protoReader) readFixed32() (uint32, error) {
	if r.pos+4 > len(r.data) {
		return 0, io.ErrUnexpectedEOF
	}
	v := binary.LittleEndian.Uint32(r.data[r.pos:])
	r.pos += 4
	return v, nil
}

func (r *protoReader) readFixed64() (uint64, error) {
	if r.pos+8 > len(r.data) {
		return 0, io.ErrUnexpectedEOF
	}
	v := binary.LittleEndian.Uint64(r.data[r.pos:])
	r.pos += 8
	return v, nil
}

func (r *protoReader) readPackedUint32() ([]uint32, error) {
	data, err := r.readBytes()
	if err != nil {
		return nil, err
	}

	var result []uint32
	subReader := newProtoReader(data)
	for subReader.hasMore() {
		v, err := subReader.readVarint()
		if err != nil {
			return nil, err
		}
		result = append(result, uint32(v))
	}
	return result, nil
}

func (r *protoReader) skip(wireType int) error {
	switch wireType {
	case 0: // varint
		_, err := r.readVarint()
		return err
	case 1: // 64-bit
		if r.pos+8 > len(r.data) {
			return io.ErrUnexpectedEOF
		}
		r.pos += 8
		return nil
	case 2: // length-delimited
		_, err := r.readBytes()
		return err
	case 5: // 32-bit
		if r.pos+4 > len(r.data) {
			return io.ErrUnexpectedEOF
		}
		r.pos += 4
		return nil
	default:
		return fmt.Errorf("unknown wire type: %d", wireType)
	}
}
