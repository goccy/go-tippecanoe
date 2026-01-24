package mvt

import (
	"testing"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	// Create a simple tile with one layer and one feature
	tile := NewTile()

	layer := NewLayer("test")
	layer.Extent = 4096

	feature := Feature{
		Type:  GeomTypePoint,
		ID:    1,
		HasID: true,
		Geometry: []Geometry{
			{Op: OpMoveTo, X: 100, Y: 200},
		},
	}

	layer.Tag(&feature, "name", NewStringValue("test point"))
	layer.Tag(&feature, "count", NewIntValue(42))

	layer.Features = append(layer.Features, feature)
	tile.AddLayer(*layer)

	// Encode
	data, err := tile.Encode()
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}

	if len(data) == 0 {
		t.Fatal("Encoded data is empty")
	}

	// Decode
	decodedTile := NewTile()
	_, err = decodedTile.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}

	// Verify
	if len(decodedTile.Layers) != 1 {
		t.Fatalf("Expected 1 layer, got %d", len(decodedTile.Layers))
	}

	decodedLayer := decodedTile.Layers[0]
	if decodedLayer.Name != "test" {
		t.Errorf("Expected layer name 'test', got '%s'", decodedLayer.Name)
	}

	if decodedLayer.Extent != 4096 {
		t.Errorf("Expected extent 4096, got %d", decodedLayer.Extent)
	}

	if len(decodedLayer.Features) != 1 {
		t.Fatalf("Expected 1 feature, got %d", len(decodedLayer.Features))
	}

	decodedFeature := decodedLayer.Features[0]
	if !decodedFeature.HasID || decodedFeature.ID != 1 {
		t.Errorf("Expected feature ID 1, got %d (HasID: %v)", decodedFeature.ID, decodedFeature.HasID)
	}

	if decodedFeature.Type != GeomTypePoint {
		t.Errorf("Expected Point type, got %d", decodedFeature.Type)
	}

	if len(decodedFeature.Geometry) != 1 {
		t.Fatalf("Expected 1 geometry command, got %d", len(decodedFeature.Geometry))
	}

	geom := decodedFeature.Geometry[0]
	if geom.Op != OpMoveTo || geom.X != 100 || geom.Y != 200 {
		t.Errorf("Expected MoveTo(100, 200), got %d(%d, %d)", geom.Op, geom.X, geom.Y)
	}
}

func TestEncodeMultipleGeometries(t *testing.T) {
	tile := NewTile()
	layer := NewLayer("lines")
	layer.Extent = 4096

	// Line feature
	lineFeature := Feature{
		Type: GeomTypeLineString,
		Geometry: []Geometry{
			{Op: OpMoveTo, X: 0, Y: 0},
			{Op: OpLineTo, X: 100, Y: 0},
			{Op: OpLineTo, X: 100, Y: 100},
		},
	}
	layer.Features = append(layer.Features, lineFeature)

	// Polygon feature
	polyFeature := Feature{
		Type: GeomTypePolygon,
		Geometry: []Geometry{
			{Op: OpMoveTo, X: 0, Y: 0},
			{Op: OpLineTo, X: 100, Y: 0},
			{Op: OpLineTo, X: 100, Y: 100},
			{Op: OpLineTo, X: 0, Y: 100},
			{Op: OpClosePath, X: 0, Y: 0},
		},
	}
	layer.Features = append(layer.Features, polyFeature)

	tile.AddLayer(*layer)

	data, err := tile.Encode()
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}

	decodedTile := NewTile()
	_, err = decodedTile.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}

	if len(decodedTile.Layers[0].Features) != 2 {
		t.Errorf("Expected 2 features, got %d", len(decodedTile.Layers[0].Features))
	}
}

func TestEncodeDecodeGzip(t *testing.T) {
	tile := NewTile()
	layer := NewLayer("test")
	layer.Extent = 4096

	feature := Feature{
		Type:     GeomTypePoint,
		Geometry: []Geometry{{Op: OpMoveTo, X: 100, Y: 200}},
	}
	layer.Features = append(layer.Features, feature)
	tile.AddLayer(*layer)

	// Encode with gzip
	data, err := tile.EncodeGzip()
	if err != nil {
		t.Fatalf("EncodeGzip failed: %v", err)
	}

	// Verify it's compressed
	if !IsCompressed(data) {
		t.Error("Data should be compressed")
	}

	// Decode (should auto-detect compression)
	decodedTile := NewTile()
	wasCompressed, err := decodedTile.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}

	if !wasCompressed {
		t.Error("Expected wasCompressed to be true")
	}

	if len(decodedTile.Layers) != 1 {
		t.Errorf("Expected 1 layer, got %d", len(decodedTile.Layers))
	}
}

func TestEncodeZigzag(t *testing.T) {
	tests := []struct {
		input    int32
		expected uint32
	}{
		{0, 0},
		{-1, 1},
		{1, 2},
		{-2, 3},
		{2, 4},
		{-100, 199},
		{100, 200},
	}

	for _, tc := range tests {
		result := encodeZigzag32(tc.input)
		if result != tc.expected {
			t.Errorf("encodeZigzag32(%d) = %d, expected %d", tc.input, result, tc.expected)
		}
	}
}

func TestDecodeZigzag(t *testing.T) {
	tests := []struct {
		input    uint32
		expected int32
	}{
		{0, 0},
		{1, -1},
		{2, 1},
		{3, -2},
		{4, 2},
		{199, -100},
		{200, 100},
	}

	for _, tc := range tests {
		result := decodeZigzag32(tc.input)
		if result != tc.expected {
			t.Errorf("decodeZigzag32(%d) = %d, expected %d", tc.input, result, tc.expected)
		}
	}
}

func TestValueTypes(t *testing.T) {
	tile := NewTile()
	layer := NewLayer("test")
	layer.Extent = 4096

	feature := Feature{
		Type:     GeomTypePoint,
		Geometry: []Geometry{{Op: OpMoveTo, X: 0, Y: 0}},
	}

	// Add various value types
	layer.Tag(&feature, "string", NewStringValue("hello"))
	layer.Tag(&feature, "int", NewIntValue(-42))
	layer.Tag(&feature, "uint", NewUintValue(42))
	layer.Tag(&feature, "float", NewFloatValue(3.14))
	layer.Tag(&feature, "double", NewDoubleValue(2.718281828))
	layer.Tag(&feature, "bool_true", NewBoolValue(true))
	layer.Tag(&feature, "bool_false", NewBoolValue(false))
	layer.Tag(&feature, "sint", NewSintValue(-999))

	layer.Features = append(layer.Features, feature)
	tile.AddLayer(*layer)

	data, err := tile.Encode()
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}

	decodedTile := NewTile()
	_, err = decodedTile.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}

	// Verify values exist (detailed value checking would require more complex logic)
	decodedLayer := decodedTile.Layers[0]
	if len(decodedLayer.Keys) != 8 {
		t.Errorf("Expected 8 keys, got %d", len(decodedLayer.Keys))
	}
}
