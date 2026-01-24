package mvt

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"math"
	"sort"
)

// Encode encodes the tile to MVT protobuf format.
func (t *Tile) Encode() ([]byte, error) {
	var buf bytes.Buffer

	for i := range t.Layers {
		layerData := encodeLayer(&t.Layers[i])
		// Write layer message (tag 3, wire type 2 = length-delimited)
		writeTag(&buf, 3, 2)
		writeBytes(&buf, layerData)
	}

	return buf.Bytes(), nil
}

// EncodeGzip encodes the tile and compresses it with gzip.
func (t *Tile) EncodeGzip() ([]byte, error) {
	data, err := t.Encode()
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type sortedValue struct {
	encoded []byte
	orig    int
}

func encodeLayer(layer *Layer) []byte {
	var buf bytes.Buffer

	// version (tag 15)
	writeTag(&buf, 15, 0)
	writeVarint(&buf, uint64(layer.Version))

	// name (tag 1)
	writeTag(&buf, 1, 2)
	writeString(&buf, layer.Name)

	// extent (tag 5)
	writeTag(&buf, 5, 0)
	writeVarint(&buf, uint64(layer.Extent))

	// keys (tag 3)
	for _, key := range layer.Keys {
		writeTag(&buf, 3, 2)
		writeString(&buf, key)
	}

	// values (tag 4) - sort for deterministic output
	sortedValues := make([]sortedValue, len(layer.Values))
	for i, v := range layer.Values {
		sortedValues[i] = sortedValue{
			encoded: encodeValue(v),
			orig:    i,
		}
	}

	// Sort by encoded bytes, then by original index for stability
	sort.SliceStable(sortedValues, func(i, j int) bool {
		cmp := bytes.Compare(sortedValues[i].encoded, sortedValues[j].encoded)
		if cmp != 0 {
			return cmp < 0
		}
		return sortedValues[i].orig < sortedValues[j].orig
	})

	// Build mapping from original index to new index
	mapping := make([]int, len(sortedValues))
	newIdx := 0
	for i := 0; i < len(sortedValues); i++ {
		mapping[sortedValues[i].orig] = newIdx
		writeTag(&buf, 4, 2)
		writeBytes(&buf, sortedValues[i].encoded)

		// Skip duplicates
		for i+1 < len(sortedValues) && bytes.Equal(sortedValues[i].encoded, sortedValues[i+1].encoded) {
			i++
			mapping[sortedValues[i].orig] = newIdx
		}
		newIdx++
	}

	// features (tag 2)
	for i := range layer.Features {
		featureData := encodeFeature(&layer.Features[i], mapping)
		writeTag(&buf, 2, 2)
		writeBytes(&buf, featureData)
	}

	return buf.Bytes()
}

func encodeValue(v Value) []byte {
	var buf bytes.Buffer

	switch v.Type {
	case ValueTypeString:
		writeTag(&buf, 1, 2)
		writeString(&buf, v.StringValue)
	case ValueTypeFloat:
		writeTag(&buf, 2, 5) // wire type 5 = 32-bit
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], math.Float32bits(v.FloatValue))
		buf.Write(b[:])
	case ValueTypeDouble:
		writeTag(&buf, 3, 1) // wire type 1 = 64-bit
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], math.Float64bits(v.DoubleValue))
		buf.Write(b[:])
	case ValueTypeInt:
		writeTag(&buf, 4, 0)
		writeVarint(&buf, uint64(v.IntValue))
	case ValueTypeUint:
		writeTag(&buf, 5, 0)
		writeVarint(&buf, v.UintValue)
	case ValueTypeSint:
		writeTag(&buf, 6, 0)
		writeSVarint(&buf, v.SintValue)
	case ValueTypeBool:
		writeTag(&buf, 7, 0)
		if v.BoolValue {
			writeVarint(&buf, 1)
		} else {
			writeVarint(&buf, 0)
		}
	}

	return buf.Bytes()
}

func encodeFeature(f *Feature, valueMapping []int) []byte {
	var buf bytes.Buffer

	// type (tag 3)
	writeTag(&buf, 3, 0)
	writeVarint(&buf, uint64(f.Type))

	// tags (tag 2) - packed repeated uint32
	if len(f.Tags) > 0 {
		// Apply value mapping
		mappedTags := make([]uint32, len(f.Tags))
		for i, t := range f.Tags {
			if i%2 == 1 && len(valueMapping) > 0 { // value indices are at odd positions
				mappedTags[i] = uint32(valueMapping[t])
			} else {
				mappedTags[i] = t
			}
		}
		writeTag(&buf, 2, 2)
		writePackedUint32(&buf, mappedTags)
	}

	// id (tag 1) - only if has_id is true
	if f.HasID {
		writeTag(&buf, 1, 0)
		writeVarint(&buf, f.ID)
	}

	// geometry (tag 4) - packed repeated uint32
	if len(f.Geometry) > 0 {
		geom := encodeGeometry(f.Geometry)
		writeTag(&buf, 4, 2)
		writePackedUint32(&buf, geom)
	}

	return buf.Bytes()
}

func encodeGeometry(geometry []Geometry) []uint32 {
	result := make([]uint32, 0, len(geometry)*3)

	var px, py int64
	cmdIdx := -1
	cmd := -1
	length := 0

	for _, g := range geometry {
		op := g.Op

		if op != cmd {
			if cmdIdx >= 0 {
				result[cmdIdx] = uint32((length << 3) | (cmd & 7))
			}
			cmd = op
			length = 0
			cmdIdx = len(result)
			result = append(result, 0)
		}

		switch op {
		case OpMoveTo, OpLineTo:
			dx := g.X - px
			dy := g.Y - py

			result = append(result, encodeZigzag32(int32(dx)))
			result = append(result, encodeZigzag32(int32(dy)))

			px = g.X
			py = g.Y
			length++
		case OpClosePath:
			length++
		}
	}

	if cmdIdx >= 0 {
		result[cmdIdx] = uint32((length << 3) | (cmd & 7))
	}

	return result
}

func encodeZigzag32(n int32) uint32 {
	return uint32((n << 1) ^ (n >> 31))
}

func writeTag(w io.Writer, field int, wireType int) {
	writeVarint(w, uint64((field<<3)|wireType))
}

func writeVarint(w io.Writer, v uint64) {
	var buf [10]byte
	n := binary.PutUvarint(buf[:], v)
	_, _ = w.Write(buf[:n])
}

func writeSVarint(w io.Writer, v int64) {
	// zigzag encoding for signed integers
	encoded := uint64((v << 1) ^ (v >> 63))
	writeVarint(w, encoded)
}

func writeString(w io.Writer, s string) {
	writeVarint(w, uint64(len(s)))
	_, _ = io.WriteString(w, s)
}

func writeBytes(w io.Writer, b []byte) {
	writeVarint(w, uint64(len(b)))
	_, _ = w.Write(b)
}

func writePackedUint32(w io.Writer, values []uint32) {
	var buf bytes.Buffer
	for _, v := range values {
		writeVarint(&buf, uint64(v))
	}
	writeBytes(w, buf.Bytes())
}
