package geometry

import (
	"testing"
)

func TestNewDraw(t *testing.T) {
	d := NewDraw(OpMoveTo, 100, 200)
	if d.Op != OpMoveTo {
		t.Errorf("expected Op=%d, got %d", OpMoveTo, d.Op)
	}
	if d.X != 100 {
		t.Errorf("expected X=100, got %d", d.X)
	}
	if d.Y != 200 {
		t.Errorf("expected Y=200, got %d", d.Y)
	}
	if d.Necessary != 0 {
		t.Errorf("expected Necessary=0, got %d", d.Necessary)
	}
}

func TestDrawLess(t *testing.T) {
	tests := []struct {
		name     string
		d1, d2   Draw
		expected bool
	}{
		{"same", NewDraw(OpMoveTo, 10, 10), NewDraw(OpMoveTo, 10, 10), false},
		{"y less", NewDraw(OpMoveTo, 10, 5), NewDraw(OpMoveTo, 10, 10), true},
		{"y greater", NewDraw(OpMoveTo, 10, 15), NewDraw(OpMoveTo, 10, 10), false},
		{"y equal x less", NewDraw(OpMoveTo, 5, 10), NewDraw(OpMoveTo, 10, 10), true},
		{"y equal x greater", NewDraw(OpMoveTo, 15, 10), NewDraw(OpMoveTo, 10, 10), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := tc.d1.Less(tc.d2)
			if result != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, result)
			}
		})
	}
}

func TestDrawEqual(t *testing.T) {
	d1 := NewDraw(OpMoveTo, 100, 200)
	d2 := NewDraw(OpLineTo, 100, 200) // Different op, same coords
	d3 := NewDraw(OpMoveTo, 100, 201) // Same op, different Y

	if !d1.Equal(d2) {
		t.Error("expected d1.Equal(d2) to be true (same coords)")
	}
	if d1.Equal(d3) {
		t.Error("expected d1.Equal(d3) to be false (different Y)")
	}
}

func TestDrawVecClone(t *testing.T) {
	original := DrawVec{
		NewDraw(OpMoveTo, 10, 20),
		NewDraw(OpLineTo, 30, 40),
	}

	clone := original.Clone()

	if len(clone) != len(original) {
		t.Errorf("expected len=%d, got %d", len(original), len(clone))
	}

	// Modify clone and verify original is unchanged
	clone[0].X = 999
	if original[0].X == 999 {
		t.Error("modifying clone affected original")
	}
}

func TestDrawVecBBox(t *testing.T) {
	dv := DrawVec{
		NewDraw(OpMoveTo, 10, 20),
		NewDraw(OpLineTo, 30, 5),
		NewDraw(OpLineTo, 25, 40),
		NewDraw(OpClosePath, 0, 0), // Should be ignored
	}

	minX, minY, maxX, maxY := dv.BBox()

	if minX != 10 {
		t.Errorf("expected minX=10, got %d", minX)
	}
	if minY != 5 {
		t.Errorf("expected minY=5, got %d", minY)
	}
	if maxX != 30 {
		t.Errorf("expected maxX=30, got %d", maxX)
	}
	if maxY != 40 {
		t.Errorf("expected maxY=40, got %d", maxY)
	}
}

func TestDrawVecBBoxEmpty(t *testing.T) {
	dv := DrawVec{}
	minX, minY, maxX, maxY := dv.BBox()

	if minX != 0 || minY != 0 || maxX != 0 || maxY != 0 {
		t.Errorf("expected all zeros for empty DrawVec, got %d,%d,%d,%d", minX, minY, maxX, maxY)
	}
}

func TestCloneNil(t *testing.T) {
	var dv DrawVec
	clone := dv.Clone()
	if clone != nil {
		t.Error("expected nil clone of nil DrawVec")
	}
}
