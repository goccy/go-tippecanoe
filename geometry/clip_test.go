package geometry

import (
	"testing"
)

func TestComputeOutCode(t *testing.T) {
	tests := []struct {
		name              string
		x, y              int64
		xmin, ymin        int64
		xmax, ymax        int64
		expectedCode      int
	}{
		{
			name: "inside",
			x: 50, y: 50,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			expectedCode: clipInside,
		},
		{
			name: "left",
			x: -10, y: 50,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			expectedCode: clipLeft,
		},
		{
			name: "right",
			x: 110, y: 50,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			expectedCode: clipRight,
		},
		{
			name: "bottom",
			x: 50, y: -10,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			expectedCode: clipBottom,
		},
		{
			name: "top",
			x: 50, y: 110,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			expectedCode: clipTop,
		},
		{
			name: "top-left",
			x: -10, y: 110,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			expectedCode: clipTop | clipLeft,
		},
		{
			name: "bottom-right",
			x: 110, y: -10,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			expectedCode: clipBottom | clipRight,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code := computeOutCode(tt.x, tt.y, tt.xmin, tt.ymin, tt.xmax, tt.ymax)
			if code != tt.expectedCode {
				t.Errorf("computeOutCode() = %d, want %d", code, tt.expectedCode)
			}
		})
	}
}

func TestClipLine(t *testing.T) {
	tests := []struct {
		name       string
		x0, y0     int64
		x1, y1     int64
		xmin, ymin int64
		xmax, ymax int64
		wantResult int
		wantX0     int64
		wantY0     int64
		wantX1     int64
		wantY1     int64
	}{
		{
			name: "inside",
			x0: 10, y0: 10, x1: 90, y1: 90,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			wantResult: 1,
			wantX0: 10, wantY0: 10, wantX1: 90, wantY1: 90,
		},
		{
			name: "outside",
			x0: -20, y0: -20, x1: -10, y1: -10,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			wantResult: 0,
		},
		{
			name: "clipped_left",
			x0: -10, y0: 50, x1: 50, y1: 50,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			wantResult: 2,
			wantX0: 0, wantY0: 50, wantX1: 50, wantY1: 50,
		},
		{
			name: "clipped_diagonal",
			x0: -50, y0: -50, x1: 150, y1: 150,
			xmin: 0, ymin: 0, xmax: 100, ymax: 100,
			wantResult: 2,
			wantX0: 0, wantY0: 0, wantX1: 100, wantY1: 100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x0, y0, x1, y1 := tt.x0, tt.y0, tt.x1, tt.y1
			result := ClipLine(&x0, &y0, &x1, &y1, tt.xmin, tt.ymin, tt.xmax, tt.ymax)

			if result != tt.wantResult {
				t.Errorf("ClipLine() result = %d, want %d", result, tt.wantResult)
			}

			if result > 0 {
				if x0 != tt.wantX0 || y0 != tt.wantY0 {
					t.Errorf("ClipLine() start = (%d, %d), want (%d, %d)", x0, y0, tt.wantX0, tt.wantY0)
				}
				if x1 != tt.wantX1 || y1 != tt.wantY1 {
					t.Errorf("ClipLine() end = (%d, %d), want (%d, %d)", x1, y1, tt.wantX1, tt.wantY1)
				}
			}
		})
	}
}

func TestClipPoint(t *testing.T) {
	tests := []struct {
		name                   string
		geom                   DrawVec
		minX, minY, maxX, maxY int64
		wantLen                int
	}{
		{
			name: "all_inside",
			geom: DrawVec{
				NewDraw(OpMoveTo, 50, 50),
				NewDraw(OpMoveTo, 60, 60),
			},
			minX: 0, minY: 0, maxX: 100, maxY: 100,
			wantLen: 2,
		},
		{
			name: "all_outside",
			geom: DrawVec{
				NewDraw(OpMoveTo, -10, -10),
				NewDraw(OpMoveTo, 110, 110),
			},
			minX: 0, minY: 0, maxX: 100, maxY: 100,
			wantLen: 0,
		},
		{
			name: "some_inside",
			geom: DrawVec{
				NewDraw(OpMoveTo, -10, 50),
				NewDraw(OpMoveTo, 50, 50),
				NewDraw(OpMoveTo, 110, 50),
			},
			minX: 0, minY: 0, maxX: 100, maxY: 100,
			wantLen: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ClipPoint(tt.geom, tt.minX, tt.minY, tt.maxX, tt.maxY)
			if len(result) != tt.wantLen {
				t.Errorf("ClipPoint() len = %d, want %d", len(result), tt.wantLen)
			}
		})
	}
}

func TestQuickCheck(t *testing.T) {
	tests := []struct {
		name   string
		bbox   [4]int64
		z      int
		buffer int64
		want   int
	}{
		{
			name:   "inside",
			bbox:   [4]int64{100, 100, 200, 200},
			z:      10,
			buffer: 0,
			want:   1,
		},
		{
			name:   "outside_left",
			bbox:   [4]int64{-1000000000, 100, -900000000, 200},
			z:      10,
			buffer: 0,
			want:   -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := QuickCheck(tt.bbox, tt.z, tt.buffer)
			if result != tt.want {
				t.Errorf("QuickCheck() = %d, want %d", result, tt.want)
			}
		})
	}
}

func TestToTileScale(t *testing.T) {
	geom := DrawVec{
		NewDraw(OpMoveTo, 1<<31, 1<<31),
	}

	// At zoom 0, detail 12, the entire world is one tile
	// 1<<31 should become 1<<(31-32+0+12) = 1<<11 = 2048
	result := ToTileScale(geom, 0, 12)

	if len(result) != 1 {
		t.Fatalf("ToTileScale() len = %d, want 1", len(result))
	}

	expected := int64(1 << 11)
	if result[0].X != expected || result[0].Y != expected {
		t.Errorf("ToTileScale() = (%d, %d), want (%d, %d)", result[0].X, result[0].Y, expected, expected)
	}
}

func TestRemoveNoop(t *testing.T) {
	tests := []struct {
		name     string
		geom     DrawVec
		geomType int
		shift    int
		wantLen  int
	}{
		{
			name: "no_duplicates",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 100, 100),
				NewDraw(OpLineTo, 200, 200),
			},
			geomType: GeomTypeLine,
			shift:    0,
			wantLen:  3,
		},
		{
			name: "with_duplicates",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpLineTo, 100, 100),
				NewDraw(OpLineTo, 100, 100),
				NewDraw(OpLineTo, 200, 200),
			},
			geomType: GeomTypeLine,
			shift:    0,
			wantLen:  3,
		},
		{
			name: "points_preserved",
			geom: DrawVec{
				NewDraw(OpMoveTo, 0, 0),
				NewDraw(OpMoveTo, 0, 0),
			},
			geomType: GeomTypePoint,
			shift:    0,
			wantLen:  2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := RemoveNoop(tt.geom, tt.geomType, tt.shift)
			if len(result) != tt.wantLen {
				t.Errorf("RemoveNoop() len = %d, want %d", len(result), tt.wantLen)
			}
		})
	}
}
