package serial

import (
	"testing"

	"github.com/goccy/go-tippecanoe/geometry"
)

func TestNewVal(t *testing.T) {
	v := NewVal(ValueTypeString, "test")
	if v.Type != ValueTypeString {
		t.Errorf("Type = %d, want %d", v.Type, ValueTypeString)
	}
	if v.S != "test" {
		t.Errorf("S = %s, want test", v.S)
	}
}

func TestNewStringVal(t *testing.T) {
	v := NewStringVal("hello")
	if v.Type != ValueTypeString {
		t.Errorf("Type = %d, want %d", v.Type, ValueTypeString)
	}
	if v.S != "hello" {
		t.Errorf("S = %s, want hello", v.S)
	}
}

func TestNewDoubleVal(t *testing.T) {
	tests := []struct {
		input float64
		want  string
	}{
		{3.14159, "3.14159"},
		{100.0, "100"},
		{-42.5, "-42.5"},
		{0.0, "0"},
	}

	for _, tt := range tests {
		v := NewDoubleVal(tt.input)
		if v.Type != ValueTypeDouble {
			t.Errorf("Type = %d, want %d", v.Type, ValueTypeDouble)
		}
		if v.S != tt.want {
			t.Errorf("NewDoubleVal(%f).S = %s, want %s", tt.input, v.S, tt.want)
		}
	}
}

func TestNewBoolVal(t *testing.T) {
	trueVal := NewBoolVal(true)
	if trueVal.Type != ValueTypeBool {
		t.Errorf("Type = %d, want %d", trueVal.Type, ValueTypeBool)
	}
	if trueVal.S != "true" {
		t.Errorf("S = %s, want true", trueVal.S)
	}

	falseVal := NewBoolVal(false)
	if falseVal.S != "false" {
		t.Errorf("S = %s, want false", falseVal.S)
	}
}

func TestNewNullVal(t *testing.T) {
	v := NewNullVal()
	if v.Type != ValueTypeNull {
		t.Errorf("Type = %d, want %d", v.Type, ValueTypeNull)
	}
	if v.S != "null" {
		t.Errorf("S = %s, want null", v.S)
	}
}

func TestValToDouble(t *testing.T) {
	tests := []struct {
		input Val
		want  float64
	}{
		{NewDoubleVal(3.14), 3.14},
		{NewDoubleVal(-100.5), -100.5},
		{NewStringVal("42.5"), 42.5},
		{NewStringVal("invalid"), 0},
	}

	for _, tt := range tests {
		got := tt.input.ToDouble()
		if got != tt.want {
			t.Errorf("Val{%s}.ToDouble() = %f, want %f", tt.input.S, got, tt.want)
		}
	}
}

func TestValLess(t *testing.T) {
	tests := []struct {
		a, b Val
		want bool
	}{
		{NewStringVal("a"), NewStringVal("b"), true},
		{NewStringVal("b"), NewStringVal("a"), false},
		{NewStringVal("a"), NewStringVal("a"), false},
		{Val{Type: 1, S: "a"}, Val{Type: 2, S: "a"}, true},
	}

	for _, tt := range tests {
		got := tt.a.Less(tt.b)
		if got != tt.want {
			t.Errorf("Val{%s,%d}.Less(Val{%s,%d}) = %v, want %v",
				tt.a.S, tt.a.Type, tt.b.S, tt.b.Type, got, tt.want)
		}
	}
}

func TestValNotEqual(t *testing.T) {
	tests := []struct {
		a, b Val
		want bool
	}{
		{NewStringVal("a"), NewStringVal("b"), true},
		{NewStringVal("a"), NewStringVal("a"), false},
		{Val{Type: 1, S: "a"}, Val{Type: 2, S: "a"}, true},
	}

	for _, tt := range tests {
		got := tt.a.NotEqual(tt.b)
		if got != tt.want {
			t.Errorf("Val{%s,%d}.NotEqual(Val{%s,%d}) = %v, want %v",
				tt.a.S, tt.a.Type, tt.b.S, tt.b.Type, got, tt.want)
		}
	}
}

func TestNewFeature(t *testing.T) {
	f := NewFeature()

	if f.TippecanoeMinZoom != -1 {
		t.Errorf("TippecanoeMinZoom = %d, want -1", f.TippecanoeMinZoom)
	}
	if f.TippecanoeMaxZoom != -1 {
		t.Errorf("TippecanoeMaxZoom = %d, want -1", f.TippecanoeMaxZoom)
	}
	if f.Dropped != -1 {
		t.Errorf("Dropped = %d, want -1", f.Dropped)
	}
	if f.FullKeys == nil {
		t.Error("FullKeys is nil")
	}
	if f.FullValues == nil {
		t.Error("FullValues is nil")
	}
}

func TestFeatureSetProperty(t *testing.T) {
	f := NewFeature()
	f.SetProperty("name", NewStringVal("test"))
	f.SetProperty("population", NewDoubleVal(1000))

	if len(f.FullKeys) != 2 {
		t.Errorf("len(FullKeys) = %d, want 2", len(f.FullKeys))
	}
	if len(f.FullValues) != 2 {
		t.Errorf("len(FullValues) = %d, want 2", len(f.FullValues))
	}

	if f.FullKeys[0] != "name" {
		t.Errorf("FullKeys[0] = %s, want name", f.FullKeys[0])
	}
	if f.FullValues[0].S != "test" {
		t.Errorf("FullValues[0].S = %s, want test", f.FullValues[0].S)
	}
}

func TestFeatureCalculateBBox(t *testing.T) {
	f := NewFeature()
	f.Geometry = geometry.DrawVec{
		geometry.NewDraw(geometry.OpMoveTo, 10, 20),
		geometry.NewDraw(geometry.OpLineTo, 30, 40),
		geometry.NewDraw(geometry.OpLineTo, 5, 50),
	}

	f.CalculateBBox()

	if f.BBox[0] != 5 {
		t.Errorf("BBox[0] = %d, want 5", f.BBox[0])
	}
	if f.BBox[1] != 20 {
		t.Errorf("BBox[1] = %d, want 20", f.BBox[1])
	}
	if f.BBox[2] != 30 {
		t.Errorf("BBox[2] = %d, want 30", f.BBox[2])
	}
	if f.BBox[3] != 50 {
		t.Errorf("BBox[3] = %d, want 50", f.BBox[3])
	}
}

func TestFeatureCalculateBBoxEmpty(t *testing.T) {
	f := NewFeature()
	f.CalculateBBox() // Should not panic
}

func TestKeyPool(t *testing.T) {
	pool := NewKeyPool()

	s1 := pool.Pool("test")
	s2 := pool.Pool("test")
	s3 := pool.Pool("other")

	if s1 != "test" {
		t.Errorf("Pool(test) = %s, want test", s1)
	}

	// Should return the same string instance
	if s1 != s2 {
		t.Error("Pool should return same string for duplicate")
	}

	if s3 != "other" {
		t.Errorf("Pool(other) = %s, want other", s3)
	}
}
