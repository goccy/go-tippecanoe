package mvt

// MVT operation types (geometry commands)
const (
	OpMoveTo    = 1
	OpLineTo    = 2
	OpClosePath = 7
)

// MVT geometry types
const (
	GeomTypePoint      = 1
	GeomTypeLineString = 2
	GeomTypePolygon    = 3
)

// MVT value types
const (
	ValueTypeString = iota
	ValueTypeFloat
	ValueTypeDouble
	ValueTypeInt
	ValueTypeUint
	ValueTypeSint
	ValueTypeBool
	ValueTypeNull
	ValueTypeNoSuchKey
)

// Geometry represents a single geometry command with coordinates.
type Geometry struct {
	X  int64
	Y  int64
	Op int
}

// NewGeometry creates a new Geometry with the given operation and coordinates.
func NewGeometry(op int, x, y int64) Geometry {
	return Geometry{
		Op: op,
		X:  x,
		Y:  y,
	}
}

// Less returns true if g is less than other (for sorting).
func (g Geometry) Less(other Geometry) bool {
	if g.Y < other.Y || (g.Y == other.Y && g.X < other.X) {
		return true
	}
	return false
}

// Equal returns true if g and other have the same coordinates.
func (g Geometry) Equal(other Geometry) bool {
	return g.Y == other.Y && g.X == other.X
}

// Value represents a property value in an MVT feature.
type Value struct {
	Type int

	// Only one of these fields is valid depending on Type
	StringValue string
	FloatValue  float32
	DoubleValue float64
	IntValue    int64
	UintValue   uint64
	SintValue   int64
	BoolValue   bool
}

// NewStringValue creates a new string Value.
func NewStringValue(s string) Value {
	return Value{Type: ValueTypeString, StringValue: s}
}

// NewFloatValue creates a new float Value.
func NewFloatValue(f float32) Value {
	return Value{Type: ValueTypeFloat, FloatValue: f}
}

// NewDoubleValue creates a new double Value.
func NewDoubleValue(d float64) Value {
	return Value{Type: ValueTypeDouble, DoubleValue: d}
}

// NewIntValue creates a new int Value.
func NewIntValue(i int64) Value {
	return Value{Type: ValueTypeInt, IntValue: i}
}

// NewUintValue creates a new uint Value.
func NewUintValue(u uint64) Value {
	return Value{Type: ValueTypeUint, UintValue: u}
}

// NewSintValue creates a new sint Value.
func NewSintValue(i int64) Value {
	return Value{Type: ValueTypeSint, SintValue: i}
}

// NewBoolValue creates a new bool Value.
func NewBoolValue(b bool) Value {
	return Value{Type: ValueTypeBool, BoolValue: b}
}

// NewNullValue creates a new null Value.
func NewNullValue() Value {
	return Value{Type: ValueTypeNull}
}

// IsNumeric returns true if the value is a numeric type.
func (v Value) IsNumeric() bool {
	return v.Type == ValueTypeFloat ||
		v.Type == ValueTypeDouble ||
		v.Type == ValueTypeInt ||
		v.Type == ValueTypeUint ||
		v.Type == ValueTypeSint
}

// ToDouble converts the value to a float64.
func (v Value) ToDouble() float64 {
	switch v.Type {
	case ValueTypeFloat:
		return float64(v.FloatValue)
	case ValueTypeDouble:
		return v.DoubleValue
	case ValueTypeInt:
		return float64(v.IntValue)
	case ValueTypeUint:
		return float64(v.UintValue)
	case ValueTypeSint:
		return float64(v.SintValue)
	case ValueTypeBool:
		if v.BoolValue {
			return 1
		}
		return 0
	default:
		return 0
	}
}

// Feature represents an MVT feature.
type Feature struct {
	Tags     []uint32
	Geometry []Geometry
	Type     int
	ID       uint64
	HasID    bool
	Dropped  int
	Seq      int // used for ordering in overzoom
}

// Layer represents an MVT layer.
type Layer struct {
	Version  int
	Name     string
	Features []Feature
	Keys     []string
	Values   []Value
	Extent   uint32

	// For tracking the key-value constants already used in this layer
	keyDedup   map[string]int
	valueDedup map[Value]int
}

// NewLayer creates a new Layer with default values.
func NewLayer(name string) *Layer {
	return &Layer{
		Version:    2,
		Name:       name,
		Features:   make([]Feature, 0),
		Keys:       make([]string, 0),
		Values:     make([]Value, 0),
		Extent:     4096,
		keyDedup:   make(map[string]int),
		valueDedup: make(map[Value]int),
	}
}

// Detail returns the detail level (log2 of extent).
func (l *Layer) Detail() int {
	if l.Extent == 0 {
		return 0
	}
	detail := 0
	extent := l.Extent
	for extent > 1 {
		extent >>= 1
		detail++
	}
	return detail
}

// Tag adds a key-value pair to a feature using this layer's constant pool.
func (l *Layer) Tag(feature *Feature, key string, value Value) {
	// Find or add key
	keyIdx, ok := l.keyDedup[key]
	if !ok {
		keyIdx = len(l.Keys)
		l.Keys = append(l.Keys, key)
		l.keyDedup[key] = keyIdx
	}
	feature.Tags = append(feature.Tags, uint32(keyIdx))

	// Find or add value
	valueIdx, ok := l.valueDedup[value]
	if !ok {
		valueIdx = len(l.Values)
		l.Values = append(l.Values, value)
		l.valueDedup[value] = valueIdx
	}
	feature.Tags = append(feature.Tags, uint32(valueIdx))
}

// Tile represents an MVT tile containing multiple layers.
type Tile struct {
	Layers []Layer
}

// NewTile creates a new empty Tile.
func NewTile() *Tile {
	return &Tile{
		Layers: make([]Layer, 0),
	}
}

// AddLayer adds a layer to the tile.
func (t *Tile) AddLayer(layer Layer) {
	t.Layers = append(t.Layers, layer)
}

// GetLayer returns a layer by name, or nil if not found.
func (t *Tile) GetLayer(name string) *Layer {
	for i := range t.Layers {
		if t.Layers[i].Name == name {
			return &t.Layers[i]
		}
	}
	return nil
}
