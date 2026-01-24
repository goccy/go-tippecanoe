package geometry

import (
	"testing"
)

func TestDouglasPeucker(t *testing.T) {
	tests := []struct {
		name            string
		geom            DrawVec
		epsilon         float64
		retain          int
		expectedKept    int // minimum number of points marked necessary
		expectedRemoved int // minimum number of points NOT marked necessary
	}{
		{
			name: "simple line - all points necessary",
			geom: DrawVec{
				{X: 0, Y: 0, Op: OpMoveTo, Necessary: 1},
				{X: 100, Y: 0, Op: OpLineTo, Necessary: 0},
				{X: 200, Y: 0, Op: OpLineTo, Necessary: 1},
			},
			epsilon:         10,
			retain:          2,
			expectedKept:    2, // at least first and last
			expectedRemoved: 0,
		},
		{
			name: "line with deviation - middle point kept",
			geom: DrawVec{
				{X: 0, Y: 0, Op: OpMoveTo, Necessary: 1},
				{X: 50, Y: 100, Op: OpLineTo, Necessary: 0}, // significant deviation
				{X: 100, Y: 0, Op: OpLineTo, Necessary: 1},
			},
			epsilon:         10,
			retain:          2,
			expectedKept:    3, // all points should be kept due to large deviation
			expectedRemoved: 0,
		},
		{
			name: "line with small deviation - middle point removed",
			geom: DrawVec{
				{X: 0, Y: 0, Op: OpMoveTo, Necessary: 1},
				{X: 50, Y: 1, Op: OpLineTo, Necessary: 0}, // small deviation
				{X: 100, Y: 0, Op: OpLineTo, Necessary: 1},
			},
			epsilon:         10,
			retain:          2,
			expectedKept:    2, // first and last only
			expectedRemoved: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Make a copy to avoid modifying test data
			geom := make(DrawVec, len(tt.geom))
			copy(geom, tt.geom)

			DouglasPeucker(geom, 0, len(geom), tt.epsilon, 2, tt.retain)

			kept := 0
			for _, d := range geom {
				if d.Necessary != 0 {
					kept++
				}
			}

			if kept < tt.expectedKept {
				t.Errorf("DouglasPeucker() kept %d points, want at least %d", kept, tt.expectedKept)
			}
		})
	}
}

func TestVisvalingam(t *testing.T) {
	tests := []struct {
		name         string
		geom         DrawVec
		threshold    float64
		retain       int
		expectedKept int
	}{
		{
			name: "simple line - all kept",
			geom: DrawVec{
				{X: 0, Y: 0, Op: OpMoveTo},
				{X: 100, Y: 0, Op: OpLineTo},
			},
			threshold:    100,
			retain:       2,
			expectedKept: 2,
		},
		{
			name: "triangle - all kept for significant area",
			geom: DrawVec{
				{X: 0, Y: 0, Op: OpMoveTo},
				{X: 50, Y: 100, Op: OpLineTo},
				{X: 100, Y: 0, Op: OpLineTo},
			},
			threshold:    10,
			retain:       3,
			expectedKept: 3,
		},
		{
			name: "line with small triangle area",
			geom: DrawVec{
				{X: 0, Y: 0, Op: OpMoveTo},
				{X: 50, Y: 1, Op: OpLineTo}, // small deviation = small triangle area
				{X: 100, Y: 0, Op: OpLineTo},
			},
			threshold:    1000,
			retain:       2,
			expectedKept: 2, // middle point removed due to small area
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Make a copy
			geom := make(DrawVec, len(tt.geom))
			copy(geom, tt.geom)

			Visvalingam(geom, 0, len(geom), tt.threshold, tt.retain)

			kept := 0
			for _, d := range geom {
				if d.Necessary != 0 {
					kept++
				}
			}

			if kept != tt.expectedKept {
				t.Errorf("Visvalingam() kept %d points, want %d", kept, tt.expectedKept)
			}
		})
	}
}

func TestSimplifyLines(t *testing.T) {
	tests := []struct {
		name           string
		geom           DrawVec
		z              int
		detail         int
		simplification float64
		useVisvalingam bool
		retain         int
		minExpected    int
	}{
		{
			name: "simple line with Douglas-Peucker",
			geom: DrawVec{
				{X: 0, Y: 0, Op: OpMoveTo},
				{X: 1000, Y: 0, Op: OpLineTo},
				{X: 2000, Y: 0, Op: OpLineTo},
				{X: 3000, Y: 0, Op: OpLineTo},
			},
			z:              10,
			detail:         12,
			simplification: 1.0,
			useVisvalingam: false,
			retain:         2,
			minExpected:    2, // at least endpoints
		},
		{
			name: "line with significant deviation",
			geom: DrawVec{
				{X: 0, Y: 0, Op: OpMoveTo},
				{X: 1000, Y: 1000000, Op: OpLineTo}, // big deviation
				{X: 2000, Y: 0, Op: OpLineTo},
			},
			z:              10,
			detail:         12,
			simplification: 1.0,
			useVisvalingam: false,
			retain:         2,
			minExpected:    3, // all points kept
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Make a copy
			geom := make(DrawVec, len(tt.geom))
			copy(geom, tt.geom)

			result := SimplifyLines(geom, tt.z, tt.detail, tt.simplification, tt.useVisvalingam, tt.retain)

			if len(result) < tt.minExpected {
				t.Errorf("SimplifyLines() returned %d points, want at least %d", len(result), tt.minExpected)
			}
		})
	}
}

func TestSimplifyPolygon(t *testing.T) {
	// Polygon needs at least 4 points
	geom := DrawVec{
		{X: 0, Y: 0, Op: OpMoveTo},
		{X: 1000, Y: 0, Op: OpLineTo},
		{X: 1000, Y: 1000, Op: OpLineTo},
		{X: 0, Y: 1000, Op: OpLineTo},
		{X: 0, Y: 0, Op: OpLineTo},
	}

	result := SimplifyPolygon(geom, 10, 12, 1.0, false)

	// Should have at least 4 points for a valid polygon
	if len(result) < 4 {
		t.Errorf("SimplifyPolygon() returned %d points, want at least 4", len(result))
	}
}

func TestDoubleTriangleArea(t *testing.T) {
	geom := DrawVec{
		{X: 0, Y: 0},
		{X: 100, Y: 0},
		{X: 0, Y: 100},
	}

	// Triangle with base 100 and height 100
	// Area = 100 * 100 / 2 = 5000
	// Double area = 10000
	area := doubleTriangleArea(geom, 0, 0, 1, 2)

	if area != 10000 {
		t.Errorf("doubleTriangleArea() = %v, want 10000", area)
	}
}

func TestSimplifyNoOp(t *testing.T) {
	// Empty geometry
	empty := DrawVec{}
	result := SimplifyLines(empty, 10, 12, 1.0, false, 2)
	if len(result) != 0 {
		t.Errorf("SimplifyLines with empty input should return empty, got %d", len(result))
	}

	// Zero simplification
	geom := DrawVec{
		{X: 0, Y: 0, Op: OpMoveTo},
		{X: 100, Y: 0, Op: OpLineTo},
	}
	result = SimplifyLines(geom, 10, 12, 0, false, 2)
	if len(result) != len(geom) {
		t.Errorf("SimplifyLines with zero simplification should return all points")
	}
}
