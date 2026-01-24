package geometry

import (
	"math"
	"testing"
)

func TestGetArea(t *testing.T) {
	tests := []struct {
		name     string
		geom     DrawVec
		start    int
		end      int
		expected float64
	}{
		{
			name: "simple square counter-clockwise (positive area)",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 100, 0),
				NewDraw(OpLineTo, 100, 100),
				NewDraw(OpLineTo, 0, 100),
				NewDraw(OpLineTo, 0, 0),
			},
			start:    0,
			end:      5,
			expected: 10000.0, // 100 * 100
		},
		{
			name: "simple square clockwise (negative area)",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 0, 100),
				NewDraw(OpLineTo, 100, 100),
				NewDraw(OpLineTo, 100, 0),
				NewDraw(OpLineTo, 0, 0),
			},
			start:    0,
			end:      5,
			expected: -10000.0, // negative for clockwise
		},
		{
			name: "triangle",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 100, 0),
				NewDraw(OpLineTo, 50, 100),
				NewDraw(OpLineTo, 0, 0),
			},
			start:    0,
			end:      4,
			expected: 5000.0, // base * height / 2 = 100 * 100 / 2
		},
		{
			name:     "empty geometry",
			geom:     DrawVec{},
			start:    0,
			end:      0,
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetArea(tt.geom, tt.start, tt.end)
			if math.Abs(result-tt.expected) > 0.001 {
				t.Errorf("GetArea() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestIsClockwise(t *testing.T) {
	tests := []struct {
		name     string
		geom     DrawVec
		expected bool
	}{
		{
			name: "clockwise square",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 0, 100),
				NewDraw(OpLineTo, 100, 100),
				NewDraw(OpLineTo, 100, 0),
				NewDraw(OpLineTo, 0, 0),
			},
			expected: true,
		},
		{
			name: "counter-clockwise square",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 100, 0),
				NewDraw(OpLineTo, 100, 100),
				NewDraw(OpLineTo, 0, 100),
				NewDraw(OpLineTo, 0, 0),
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsClockwise(tt.geom, 0, len(tt.geom))
			if result != tt.expected {
				t.Errorf("IsClockwise() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestCentroid(t *testing.T) {
	tests := []struct {
		name      string
		geom      DrawVec
		expectedX int64
		expectedY int64
	}{
		{
			name: "square centered at 50,50",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 100, 0),
				NewDraw(OpLineTo, 100, 100),
				NewDraw(OpLineTo, 0, 100),
			},
			expectedX: 50,
			expectedY: 50,
		},
		{
			name: "triangle",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 90, 0),
				NewDraw(OpLineTo, 0, 90),
			},
			expectedX: 30, // (0 + 90 + 0) / 3 = 30
			expectedY: 30, // (0 + 0 + 90) / 3 = 30
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x, y := Centroid(tt.geom, 0, len(tt.geom))
			if x != tt.expectedX || y != tt.expectedY {
				t.Errorf("Centroid() = (%v, %v), want (%v, %v)", x, y, tt.expectedX, tt.expectedY)
			}
		})
	}
}

func TestPointInPolygon(t *testing.T) {
	// Square from (0,0) to (100,100)
	square := DrawVec{
		NewDraw(OpMoveTo, 0, 0),
		NewDraw(OpLineTo, 100, 0),
		NewDraw(OpLineTo, 100, 100),
		NewDraw(OpLineTo, 0, 100),
	}

	tests := []struct {
		name     string
		testX    int64
		testY    int64
		expected bool
	}{
		{"center point inside", 50, 50, true},
		// Note: pnpoly algorithm behavior on boundary/corner points is undefined
		// so we skip testing exact boundary cases
		{"point outside left", -10, 50, false},
		{"point outside right", 110, 50, false},
		{"point outside top", 50, -10, false},
		{"point outside bottom", 50, 110, false},
		{"point clearly inside", 10, 50, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := PointInPolygon(square, 0, len(square), tt.testX, tt.testY)
			if result != tt.expected {
				t.Errorf("PointInPolygon(%d, %d) = %v, want %v", tt.testX, tt.testY, result, tt.expected)
			}
		})
	}
}

func TestReverseRing(t *testing.T) {
	geom := DrawVec{
		NewDraw(OpMoveTo, 0, 0),
		NewDraw(OpLineTo, 100, 0),
		NewDraw(OpLineTo, 100, 100),
		NewDraw(OpLineTo, 0, 100),
	}

	ReverseRing(geom, 0, len(geom))

	// After reversal, first point should be (0, 100), last should be (0, 0)
	if geom[0].X != 0 || geom[0].Y != 100 {
		t.Errorf("First point after reverse: got (%d, %d), want (0, 100)", geom[0].X, geom[0].Y)
	}
	if geom[3].X != 0 || geom[3].Y != 0 {
		t.Errorf("Last point after reverse: got (%d, %d), want (0, 0)", geom[3].X, geom[3].Y)
	}

	// Check ops are fixed
	if geom[0].Op != OpMoveTo {
		t.Errorf("First op after reverse: got %d, want %d", geom[0].Op, OpMoveTo)
	}
	for i := 1; i < len(geom); i++ {
		if geom[i].Op != OpLineTo {
			t.Errorf("Op at %d after reverse: got %d, want %d", i, geom[i].Op, OpLineTo)
		}
	}
}

func TestDistanceFromLine(t *testing.T) {
	tests := []struct {
		name      string
		pointX    int64
		pointY    int64
		segAX     int64
		segAY     int64
		segBX     int64
		segBY     int64
		minExpect float64
		maxExpect float64
	}{
		{
			name:      "point on line",
			pointX:   5000,
			pointY:   0,
			segAX:    0,
			segAY:    0,
			segBX:    10000,
			segBY:    0,
			minExpect: 0,
			maxExpect: 5, // Allow small tolerance due to integer arithmetic
		},
		{
			name:      "point perpendicular to horizontal line",
			pointX:   5000,
			pointY:   10000,
			segAX:    0,
			segAY:    0,
			segBX:    10000,
			segBY:    0,
			minExpect: 9990,
			maxExpect: 10010,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := DistanceFromLine(tt.pointX, tt.pointY, tt.segAX, tt.segAY, tt.segBX, tt.segBY)
			if result < tt.minExpect || result > tt.maxExpect {
				t.Errorf("DistanceFromLine() = %v, want between %v and %v", result, tt.minExpect, tt.maxExpect)
			}
		})
	}
}

func TestClosePolygon(t *testing.T) {
	tests := []struct {
		name         string
		geom         DrawVec
		expectClosed bool
	}{
		{
			name: "unclosed polygon",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 100, 0),
				NewDraw(OpLineTo, 100, 100),
			},
			expectClosed: true,
		},
		{
			name: "already closed polygon",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 100, 0),
				NewDraw(OpLineTo, 100, 100),
				NewDraw(OpLineTo, 0, 0),
			},
			expectClosed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ClosePolygon(tt.geom)
			if len(result) < 2 {
				t.Fatal("Result too short")
			}
			// Check if first and last points match
			first := result[0]
			last := result[len(result)-1]
			closed := first.X == last.X && first.Y == last.Y
			if closed != tt.expectClosed {
				t.Errorf("ClosePolygon() closed = %v, want %v", closed, tt.expectClosed)
			}
		})
	}
}

func TestFindRings(t *testing.T) {
	geom := DrawVec{
		// First ring
		NewDraw(OpMoveTo, 0, 0),
		NewDraw(OpLineTo, 100, 0),
		NewDraw(OpLineTo, 100, 100),
		// Second ring
		NewDraw(OpMoveTo, 200, 200),
		NewDraw(OpLineTo, 300, 200),
		NewDraw(OpLineTo, 300, 300),
	}

	rings := FindRings(geom)

	if len(rings) != 2 {
		t.Fatalf("FindRings() returned %d rings, want 2", len(rings))
	}

	if len(rings[0]) != 3 {
		t.Errorf("First ring has %d points, want 3", len(rings[0]))
	}

	if len(rings[1]) != 3 {
		t.Errorf("Second ring has %d points, want 3", len(rings[1]))
	}
}

func TestMergeRings(t *testing.T) {
	rings := []DrawVec{
		{
			NewDraw(OpMoveTo, 0, 0),
			NewDraw(OpLineTo, 100, 0),
		},
		{
			NewDraw(OpMoveTo, 200, 200),
			NewDraw(OpLineTo, 300, 200),
		},
	}

	merged := MergeRings(rings)

	if len(merged) != 4 {
		t.Fatalf("MergeRings() returned %d points, want 4", len(merged))
	}
}
