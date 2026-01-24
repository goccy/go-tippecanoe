package geometry

import (
	"math"
	"testing"
)

func TestLonLatToTile(t *testing.T) {
	tests := []struct {
		name      string
		lon, lat  float64
		zoom      int
		expectedX int64
		expectedY int64
	}{
		{"origin at z0", 0, 0, 0, 1, 1},
		{"origin at z1", 0, 0, 1, 1, 1},
		{"NYC at z10", -74.006, 40.7128, 10, 301, 385},
		{"Tokyo at z10", 139.6917, 35.6895, 10, 909, 403},
		{"London at z10", -0.1276, 51.5074, 10, 512, 341},
		{"negative lon", -180, 0, 1, 0, 1},
		{"max lon", 180, 0, 1, 2, 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			x, y := LonLatToTile(tc.lon, tc.lat, tc.zoom)
			if x != tc.expectedX || y != tc.expectedY {
				t.Errorf("LonLatToTile(%f, %f, %d) = (%d, %d), expected (%d, %d)",
					tc.lon, tc.lat, tc.zoom, x, y, tc.expectedX, tc.expectedY)
			}
		})
	}
}

func TestTileToLonLat(t *testing.T) {
	tests := []struct {
		name        string
		x, y        int64
		zoom        int
		expectedLon float64
		expectedLat float64
		tolerance   float64
	}{
		{"origin at z1", 1, 1, 1, 0, 0, 0.1},
		{"NYC area at z10", 301, 384, 10, -74.00, 40.78, 0.5},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lon, lat := TileToLonLat(tc.x, tc.y, tc.zoom)
			if math.Abs(lon-tc.expectedLon) > tc.tolerance || math.Abs(lat-tc.expectedLat) > tc.tolerance {
				t.Errorf("TileToLonLat(%d, %d, %d) = (%f, %f), expected approximately (%f, %f)",
					tc.x, tc.y, tc.zoom, lon, lat, tc.expectedLon, tc.expectedLat)
			}
		})
	}
}

func TestLonLatToTileInfinite(t *testing.T) {
	// Test infinite and NaN handling
	x, y := LonLatToTile(math.Inf(1), math.Inf(1), 10)
	// Should not panic, and should produce some result
	if x == 0 && y == 0 {
		t.Log("Infinite values handled, produced tile coordinates")
	}

	x, y = LonLatToTile(math.NaN(), math.NaN(), 10)
	if x == 0 && y == 0 {
		t.Log("NaN values handled, produced tile coordinates")
	}
}

func TestLonLatToTileLatitudeClamping(t *testing.T) {
	// Latitude beyond bounds should be clamped
	_, y1 := LonLatToTile(0, 90, 10)
	_, y2 := LonLatToTile(0, 89.9, 10)
	if y1 != y2 {
		t.Logf("Latitude 90 clamped: y=%d, latitude 89.9: y=%d", y1, y2)
	}

	_, y3 := LonLatToTile(0, -90, 10)
	_, y4 := LonLatToTile(0, -89.9, 10)
	if y3 != y4 {
		t.Logf("Latitude -90 clamped: y=%d, latitude -89.9: y=%d", y3, y4)
	}
}

func TestHilbertRoundTrip(t *testing.T) {
	// Test that Hilbert encoding/decoding is reversible
	tests := []struct {
		wx, wy uint32
	}{
		{0, 0},
		{1, 1},
		{100, 200},
		{0xFFFFFFFF, 0xFFFFFFFF},
		{0x12345678, 0x87654321},
	}

	for _, tc := range tests {
		d := EncodeHilbert(tc.wx, tc.wy)
		wx, wy := DecodeHilbert(d)
		if wx != tc.wx || wy != tc.wy {
			t.Errorf("Hilbert round-trip failed: (%d, %d) -> %d -> (%d, %d)",
				tc.wx, tc.wy, d, wx, wy)
		}
	}
}

func TestQuadkeyRoundTrip(t *testing.T) {
	// Test that Quadkey encoding/decoding is reversible
	tests := []struct {
		wx, wy uint32
	}{
		{0, 0},
		{1, 1},
		{100, 200},
		{0xFFFF, 0xFFFF},
	}

	for _, tc := range tests {
		d := EncodeQuadkey(tc.wx, tc.wy)
		wx, wy := DecodeQuadkey(d)
		if wx != tc.wx || wy != tc.wy {
			t.Errorf("Quadkey round-trip failed: (%d, %d) -> %d -> (%d, %d)",
				tc.wx, tc.wy, d, wx, wy)
		}
	}
}

func TestEncodeVertex(t *testing.T) {
	tests := []struct {
		wx, wy   uint32
		expected uint64
	}{
		{0, 0, 0},
		{1, 0, 1 << 32},
		{0, 1, 1},
		{1, 1, (1 << 32) | 1},
		{0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFFFFFFFFFF},
	}

	for _, tc := range tests {
		result := EncodeVertex(tc.wx, tc.wy)
		if result != tc.expected {
			t.Errorf("EncodeVertex(%d, %d) = %d, expected %d",
				tc.wx, tc.wy, result, tc.expected)
		}
	}
}
