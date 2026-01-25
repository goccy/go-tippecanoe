package serial

import (
	"strconv"

	"github.com/goccy/go-tippecanoe/geometry"
	"github.com/goccy/go-tippecanoe/mvt"
)

// ValueType constants matching mvt.ValueType*
const (
	ValueTypeString = mvt.ValueTypeString
	ValueTypeFloat  = mvt.ValueTypeFloat
	ValueTypeDouble = mvt.ValueTypeDouble
	ValueTypeInt    = mvt.ValueTypeInt
	ValueTypeUint   = mvt.ValueTypeUint
	ValueTypeSint   = mvt.ValueTypeSint
	ValueTypeBool   = mvt.ValueTypeBool
	ValueTypeNull   = mvt.ValueTypeNull
)

// Val represents an attribute value in memory.
// The type is one of the mvt_value types. Note that all numeric values,
// whether integer or floating point, use ValueTypeDouble here.
type Val struct {
	Type int
	S    string
}

// NewVal creates a new Val with the given type and string value.
func NewVal(t int, s string) Val {
	return Val{Type: t, S: s}
}

// NewStringVal creates a string Val.
func NewStringVal(s string) Val {
	return Val{Type: ValueTypeString, S: s}
}

// NewDoubleVal creates a double Val from a float64.
func NewDoubleVal(v float64) Val {
	return Val{Type: ValueTypeDouble, S: strconv.FormatFloat(v, 'g', -1, 64)}
}

// NewBoolVal creates a boolean Val.
func NewBoolVal(b bool) Val {
	if b {
		return Val{Type: ValueTypeBool, S: "true"}
	}
	return Val{Type: ValueTypeBool, S: "false"}
}

// NewNullVal creates a null Val.
func NewNullVal() Val {
	return Val{Type: ValueTypeNull, S: "null"}
}

// ToDouble converts the value to float64.
func (v Val) ToDouble() float64 {
	f, _ := strconv.ParseFloat(v.S, 64)
	return f
}

// GetStringValue returns the string representation.
func (v Val) GetStringValue() string {
	return v.S
}

// Less returns true if v < o for sorting.
func (v Val) Less(o Val) bool {
	if v.S < o.S {
		return true
	}
	if v.S == o.S && v.Type < o.Type {
		return true
	}
	return false
}

// NotEqual returns true if v != o.
func (v Val) NotEqual(o Val) bool {
	return v.Type != o.Type || v.S != o.S
}

// Feature represents a serialized feature.
type Feature struct {
	Layer          int64
	Segment        int
	Seq            int64
	T              int8 // geometry type
	FeatureMinZoom int8
	HasID          bool
	ID             uint64

	TippecanoeMinZoom int
	TippecanoeMaxZoom int

	Geometry   geometry.DrawVec
	Index      uint64  // Hilbert index for sorting
	Gap        uint64  // square of planar distance
	LabelPoint uint64
	Extent     int64

	// Keys and Values as string references
	FullKeys   []string
	FullValues []Val

	// Keys and Values as indices into the string pool
	Keys   []int64
	Values []int64

	// Bounding box (minX, minY, maxX, maxY)
	BBox [4]int64

	// Fields used during tiling
	Dropped     int  // -1: dropped, 0: kept, >0: additional feature
	Reduced     bool // is polygon dust
	Coalesced   bool // was coalesced from multiple features
	LineDetail  int  // current tile resolution
	ExtraDetail int  // extra resolution to retain
	MaxZoom     int
	Spacing     float64
	Simplification float64

	// Tile coordinates
	Z  int
	TX int
	TY int
}

// NewFeature creates a new Feature with default values.
func NewFeature() *Feature {
	return &Feature{
		TippecanoeMinZoom: -1,
		TippecanoeMaxZoom: -1,
		Dropped:           -1, // FEATURE_DROPPED
		FullKeys:          make([]string, 0),
		FullValues:        make([]Val, 0),
		Keys:              make([]int64, 0),
		Values:            make([]int64, 0),
	}
}

// SetProperty adds a key-value property to the feature.
func (f *Feature) SetProperty(key string, value Val) {
	f.FullKeys = append(f.FullKeys, key)
	f.FullValues = append(f.FullValues, value)
}

// CalculateBBox calculates the bounding box from the geometry.
func (f *Feature) CalculateBBox() {
	if len(f.Geometry) == 0 {
		return
	}

	f.BBox[0] = f.Geometry[0].X
	f.BBox[1] = f.Geometry[0].Y
	f.BBox[2] = f.Geometry[0].X
	f.BBox[3] = f.Geometry[0].Y

	for _, d := range f.Geometry {
		if d.Op == geometry.OpMoveTo || d.Op == geometry.OpLineTo {
			if d.X < f.BBox[0] {
				f.BBox[0] = d.X
			}
			if d.Y < f.BBox[1] {
				f.BBox[1] = d.Y
			}
			if d.X > f.BBox[2] {
				f.BBox[2] = d.X
			}
			if d.Y > f.BBox[3] {
				f.BBox[3] = d.Y
			}
		}
	}
}

// ToMVTFeature converts a serial Feature to an MVT Feature.
func (f *Feature) ToMVTFeature(layer *mvt.Layer) mvt.Feature {
	mvtFeature := mvt.Feature{
		Type:  int(f.T),
		ID:    f.ID,
		HasID: f.HasID,
	}

	// Convert geometry
	for _, d := range f.Geometry {
		mvtFeature.Geometry = append(mvtFeature.Geometry, mvt.Geometry{
			Op: int(d.Op),
			X:  d.X,
			Y:  d.Y,
		})
	}

	// Add tags (key-value pairs)
	for i := 0; i < len(f.FullKeys) && i < len(f.FullValues); i++ {
		key := f.FullKeys[i]
		val := f.FullValues[i]

		var mvtVal mvt.Value
		switch val.Type {
		case ValueTypeString:
			mvtVal = mvt.NewStringValue(val.S)
		case ValueTypeDouble:
			// Use float32 to match tippecanoe's behavior
			mvtVal = mvt.NewFloatValue(float32(val.ToDouble()))
		case ValueTypeBool:
			mvtVal = mvt.NewBoolValue(val.S == "true")
		case ValueTypeNull:
			continue // Skip null values
		default:
			mvtVal = mvt.NewStringValue(val.S)
		}

		layer.Tag(&mvtFeature, key, mvtVal)
	}

	return mvtFeature
}

// KeyPool manages a pool of interned strings for keys.
type KeyPool struct {
	mapping map[string]string
}

// NewKeyPool creates a new KeyPool.
func NewKeyPool() *KeyPool {
	return &KeyPool{
		mapping: make(map[string]string),
	}
}

// Pool returns the interned version of a string.
func (p *KeyPool) Pool(s string) string {
	if existing, ok := p.mapping[s]; ok {
		return existing
	}
	p.mapping[s] = s
	return s
}
