package pmtiles

import (
	"bytes"
	"testing"
)

func TestHeader_Serialize_Deserialize(t *testing.T) {
	original := &Header{
		RootDirOffset:       127,
		RootDirBytes:        100,
		JSONMetadataOffset:  227,
		JSONMetadataBytes:   50,
		LeafDirsOffset:      277,
		LeafDirsBytes:       200,
		TileDataOffset:      477,
		TileDataBytes:       10000,
		AddressedTilesCount: 500,
		TileEntriesCount:    450,
		TileContentsCount:   400,
		Clustered:           true,
		InternalCompression: CompressionGzip,
		TileCompression:     CompressionGzip,
		TileType:            TileTypeMVT,
		MinZoom:             0,
		MaxZoom:             14,
		MinLonE7:            -1800000000,
		MinLatE7:            -850000000,
		MaxLonE7:            1800000000,
		MaxLatE7:            850000000,
		CenterZoom:          7,
		CenterLonE7:         0,
		CenterLatE7:         0,
	}

	data := original.Serialize()
	if len(data) != HeaderSize {
		t.Errorf("Serialize() length = %d, want %d", len(data), HeaderSize)
	}

	// Check magic number
	if string(data[0:7]) != MagicNumber {
		t.Errorf("Magic number mismatch")
	}

	// Check version
	if data[7] != Version {
		t.Errorf("Version = %d, want %d", data[7], Version)
	}

	// Deserialize and compare
	parsed, err := DeserializeHeader(data)
	if err != nil {
		t.Fatalf("DeserializeHeader() error = %v", err)
	}

	if parsed.RootDirOffset != original.RootDirOffset {
		t.Errorf("RootDirOffset = %d, want %d", parsed.RootDirOffset, original.RootDirOffset)
	}
	if parsed.MinZoom != original.MinZoom {
		t.Errorf("MinZoom = %d, want %d", parsed.MinZoom, original.MinZoom)
	}
	if parsed.MaxZoom != original.MaxZoom {
		t.Errorf("MaxZoom = %d, want %d", parsed.MaxZoom, original.MaxZoom)
	}
	if parsed.Clustered != original.Clustered {
		t.Errorf("Clustered = %v, want %v", parsed.Clustered, original.Clustered)
	}
	if parsed.TileType != original.TileType {
		t.Errorf("TileType = %d, want %d", parsed.TileType, original.TileType)
	}
}

func TestDeserializeHeader_Errors(t *testing.T) {
	tests := []struct {
		name    string
		data    []byte
		wantErr bool
	}{
		{"too short", make([]byte, 100), true},
		{"bad magic", make([]byte, 127), true},
		{"bad version", append(append([]byte("PMTiles"), byte(2)), make([]byte, 119)...), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DeserializeHeader(tt.data)
			if (err != nil) != tt.wantErr {
				t.Errorf("DeserializeHeader() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestZXYToTileID_TileIDToZXY(t *testing.T) {
	tests := []struct {
		z uint8
		x uint32
		y uint32
	}{
		{0, 0, 0},
		{1, 0, 0},
		{1, 1, 0},
		{1, 0, 1},
		{1, 1, 1},
		{2, 0, 0},
		{2, 3, 3},
		{10, 512, 512},
		{14, 8192, 8192},
	}

	for _, tt := range tests {
		tileID := ZXYToTileID(tt.z, tt.x, tt.y)
		zxy := TileIDToZXY(tileID)

		if zxy.Z != tt.z || zxy.X != tt.x || zxy.Y != tt.y {
			t.Errorf("Round trip failed for z=%d, x=%d, y=%d: got z=%d, x=%d, y=%d",
				tt.z, tt.x, tt.y, zxy.Z, zxy.X, zxy.Y)
		}
	}
}

func TestSerializeDeserializeDirectory(t *testing.T) {
	entries := []Entry{
		{TileID: 0, Offset: 0, Length: 100, RunLength: 1},
		{TileID: 1, Offset: 100, Length: 150, RunLength: 1},
		{TileID: 5, Offset: 250, Length: 200, RunLength: 3},
		{TileID: 10, Offset: 500, Length: 100, RunLength: 1},
	}

	data := SerializeDirectory(entries)
	parsed, err := DeserializeDirectory(data)
	if err != nil {
		t.Fatalf("DeserializeDirectory() error = %v", err)
	}

	if len(parsed) != len(entries) {
		t.Fatalf("Length mismatch: got %d, want %d", len(parsed), len(entries))
	}

	for i, e := range entries {
		p := parsed[i]
		if p.TileID != e.TileID {
			t.Errorf("[%d] TileID = %d, want %d", i, p.TileID, e.TileID)
		}
		if p.Offset != e.Offset {
			t.Errorf("[%d] Offset = %d, want %d", i, p.Offset, e.Offset)
		}
		if p.Length != e.Length {
			t.Errorf("[%d] Length = %d, want %d", i, p.Length, e.Length)
		}
		if p.RunLength != e.RunLength {
			t.Errorf("[%d] RunLength = %d, want %d", i, p.RunLength, e.RunLength)
		}
	}
}

func TestCompressDecompressGzip(t *testing.T) {
	original := []byte("Hello, World! This is a test of gzip compression.")

	compressed, err := CompressGzip(original)
	if err != nil {
		t.Fatalf("CompressGzip() error = %v", err)
	}

	decompressed, err := DecompressGzip(compressed)
	if err != nil {
		t.Fatalf("DecompressGzip() error = %v", err)
	}

	if !bytes.Equal(original, decompressed) {
		t.Errorf("Round trip failed: got %v, want %v", decompressed, original)
	}
}

func TestMakeRootLeaves_SmallDirectory(t *testing.T) {
	// Small number of entries should fit in root
	entries := []Entry{
		{TileID: 0, Offset: 0, Length: 100, RunLength: 1},
		{TileID: 1, Offset: 100, Length: 150, RunLength: 1},
	}

	rootBytes, leavesBytes, numLeaves, err := MakeRootLeaves(entries)
	if err != nil {
		t.Fatalf("MakeRootLeaves() error = %v", err)
	}

	// Should fit in root without leaves
	if len(leavesBytes) != 0 {
		t.Errorf("Expected no leaf directories for small entry set")
	}
	if numLeaves != 0 {
		t.Errorf("numLeaves = %d, want 0", numLeaves)
	}
	if len(rootBytes) == 0 {
		t.Errorf("rootBytes should not be empty")
	}
}

func TestSortEntries(t *testing.T) {
	entries := []Entry{
		{TileID: 5},
		{TileID: 1},
		{TileID: 10},
		{TileID: 3},
	}

	SortEntries(entries)

	expected := []uint64{1, 3, 5, 10}
	for i, e := range entries {
		if e.TileID != expected[i] {
			t.Errorf("entries[%d].TileID = %d, want %d", i, e.TileID, expected[i])
		}
	}
}
