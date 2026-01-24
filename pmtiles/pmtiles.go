// Package pmtiles implements PMTiles v3 format reading and writing.
package pmtiles

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
)

// Constants for PMTiles v3 format.
const (
	MagicNumber = "PMTiles"
	Version     = 3
	HeaderSize  = 127
)

// Tile type constants.
const (
	TileTypeUnknown uint8 = 0
	TileTypeMVT     uint8 = 1
	TileTypePNG     uint8 = 2
	TileTypeJPEG    uint8 = 3
	TileTypeWEBP    uint8 = 4
)

// Compression constants.
const (
	CompressionUnknown uint8 = 0
	CompressionNone    uint8 = 1
	CompressionGzip    uint8 = 2
	CompressionBrotli  uint8 = 3
	CompressionZstd    uint8 = 4
)

// Header represents the PMTiles v3 header.
type Header struct {
	RootDirOffset       uint64
	RootDirBytes        uint64
	JSONMetadataOffset  uint64
	JSONMetadataBytes   uint64
	LeafDirsOffset      uint64
	LeafDirsBytes       uint64
	TileDataOffset      uint64
	TileDataBytes       uint64
	AddressedTilesCount uint64
	TileEntriesCount    uint64
	TileContentsCount   uint64
	Clustered           bool
	InternalCompression uint8
	TileCompression     uint8
	TileType            uint8
	MinZoom             uint8
	MaxZoom             uint8
	MinLonE7            int32
	MinLatE7            int32
	MaxLonE7            int32
	MaxLatE7            int32
	CenterZoom          uint8
	CenterLonE7         int32
	CenterLatE7         int32
}

// Serialize serializes the header to bytes.
func (h *Header) Serialize() []byte {
	buf := make([]byte, HeaderSize)

	copy(buf[0:7], MagicNumber)
	buf[7] = Version

	binary.LittleEndian.PutUint64(buf[8:16], h.RootDirOffset)
	binary.LittleEndian.PutUint64(buf[16:24], h.RootDirBytes)
	binary.LittleEndian.PutUint64(buf[24:32], h.JSONMetadataOffset)
	binary.LittleEndian.PutUint64(buf[32:40], h.JSONMetadataBytes)
	binary.LittleEndian.PutUint64(buf[40:48], h.LeafDirsOffset)
	binary.LittleEndian.PutUint64(buf[48:56], h.LeafDirsBytes)
	binary.LittleEndian.PutUint64(buf[56:64], h.TileDataOffset)
	binary.LittleEndian.PutUint64(buf[64:72], h.TileDataBytes)
	binary.LittleEndian.PutUint64(buf[72:80], h.AddressedTilesCount)
	binary.LittleEndian.PutUint64(buf[80:88], h.TileEntriesCount)
	binary.LittleEndian.PutUint64(buf[88:96], h.TileContentsCount)

	if h.Clustered {
		buf[96] = 1
	}
	buf[97] = h.InternalCompression
	buf[98] = h.TileCompression
	buf[99] = h.TileType
	buf[100] = h.MinZoom
	buf[101] = h.MaxZoom

	binary.LittleEndian.PutUint32(buf[102:106], uint32(h.MinLonE7))
	binary.LittleEndian.PutUint32(buf[106:110], uint32(h.MinLatE7))
	binary.LittleEndian.PutUint32(buf[110:114], uint32(h.MaxLonE7))
	binary.LittleEndian.PutUint32(buf[114:118], uint32(h.MaxLatE7))

	buf[118] = h.CenterZoom
	binary.LittleEndian.PutUint32(buf[119:123], uint32(h.CenterLonE7))
	binary.LittleEndian.PutUint32(buf[123:127], uint32(h.CenterLatE7))

	return buf
}

// DeserializeHeader deserializes a header from bytes.
func DeserializeHeader(data []byte) (*Header, error) {
	if len(data) < HeaderSize {
		return nil, errors.New("header too short")
	}

	if string(data[0:7]) != MagicNumber {
		return nil, errors.New("invalid magic number")
	}

	if data[7] != Version {
		return nil, fmt.Errorf("unsupported version: %d", data[7])
	}

	h := &Header{
		RootDirOffset:       binary.LittleEndian.Uint64(data[8:16]),
		RootDirBytes:        binary.LittleEndian.Uint64(data[16:24]),
		JSONMetadataOffset:  binary.LittleEndian.Uint64(data[24:32]),
		JSONMetadataBytes:   binary.LittleEndian.Uint64(data[32:40]),
		LeafDirsOffset:      binary.LittleEndian.Uint64(data[40:48]),
		LeafDirsBytes:       binary.LittleEndian.Uint64(data[48:56]),
		TileDataOffset:      binary.LittleEndian.Uint64(data[56:64]),
		TileDataBytes:       binary.LittleEndian.Uint64(data[64:72]),
		AddressedTilesCount: binary.LittleEndian.Uint64(data[72:80]),
		TileEntriesCount:    binary.LittleEndian.Uint64(data[80:88]),
		TileContentsCount:   binary.LittleEndian.Uint64(data[88:96]),
		Clustered:           data[96] == 1,
		InternalCompression: data[97],
		TileCompression:     data[98],
		TileType:            data[99],
		MinZoom:             data[100],
		MaxZoom:             data[101],
		MinLonE7:            int32(binary.LittleEndian.Uint32(data[102:106])),
		MinLatE7:            int32(binary.LittleEndian.Uint32(data[106:110])),
		MaxLonE7:            int32(binary.LittleEndian.Uint32(data[110:114])),
		MaxLatE7:            int32(binary.LittleEndian.Uint32(data[114:118])),
		CenterZoom:          data[118],
		CenterLonE7:         int32(binary.LittleEndian.Uint32(data[119:123])),
		CenterLatE7:         int32(binary.LittleEndian.Uint32(data[123:127])),
	}

	return h, nil
}

// Entry represents a tile directory entry.
type Entry struct {
	TileID    uint64
	Offset    uint64
	Length    uint32
	RunLength uint32
}

// ZXY represents a tile coordinate.
type ZXY struct {
	Z uint8
	X uint32
	Y uint32
}

// ZXYToTileID converts z/x/y coordinates to a Hilbert tile ID.
func ZXYToTileID(z uint8, x, y uint32) uint64 {
	if z > 31 {
		panic("tile zoom exceeds 64-bit limit")
	}

	n := uint32(1) << z
	if x >= n || y >= n {
		panic("tile x/y outside zoom level bounds")
	}

	var acc uint64
	for tz := uint8(0); tz < z; tz++ {
		acc += uint64(1<<tz) * uint64(1<<tz)
	}

	n64 := int64(1) << z
	tx, ty := int64(x), int64(y)
	var d int64

	for s := n64 / 2; s > 0; s /= 2 {
		rx := int64(0)
		if (tx & s) > 0 {
			rx = 1
		}
		ry := int64(0)
		if (ty & s) > 0 {
			ry = 1
		}
		d += s * s * ((3 * rx) ^ ry)
		rotate(s, &tx, &ty, rx, ry)
	}

	return acc + uint64(d)
}

// TileIDToZXY converts a Hilbert tile ID to z/x/y coordinates.
func TileIDToZXY(tileID uint64) ZXY {
	var acc uint64
	for z := uint8(0); z < 32; z++ {
		numTiles := uint64(1<<z) * uint64(1<<z)
		if acc+numTiles > tileID {
			return tOnLevel(z, tileID-acc)
		}
		acc += numTiles
	}
	panic("tile zoom exceeds 64-bit limit")
}

func tOnLevel(z uint8, pos uint64) ZXY {
	n := int64(1) << z
	t := int64(pos)
	var tx, ty int64

	for s := int64(1); s < n; s *= 2 {
		rx := 1 & (t / 2)
		ry := 1 & (t ^ rx)
		rotate(s, &tx, &ty, rx, ry)
		tx += s * rx
		ty += s * ry
		t /= 4
	}

	return ZXY{Z: z, X: uint32(tx), Y: uint32(ty)}
}

func rotate(n int64, x, y *int64, rx, ry int64) {
	if ry == 0 {
		if rx == 1 {
			*x = n - 1 - *x
			*y = n - 1 - *y
		}
		*x, *y = *y, *x
	}
}

// SerializeDirectory serializes a directory of entries.
func SerializeDirectory(entries []Entry) []byte {
	var buf bytes.Buffer

	writeVarint(&buf, uint64(len(entries)))

	// Tile IDs (delta encoded)
	var lastID uint64
	for _, e := range entries {
		writeVarint(&buf, e.TileID-lastID)
		lastID = e.TileID
	}

	// Run lengths
	for _, e := range entries {
		writeVarint(&buf, uint64(e.RunLength))
	}

	// Lengths
	for _, e := range entries {
		writeVarint(&buf, uint64(e.Length))
	}

	// Offsets (delta encoded with special case for consecutive)
	for i, e := range entries {
		if i > 0 && e.Offset == entries[i-1].Offset+uint64(entries[i-1].Length) {
			writeVarint(&buf, 0)
		} else {
			writeVarint(&buf, e.Offset+1)
		}
	}

	return buf.Bytes()
}

// DeserializeDirectory deserializes a directory of entries.
func DeserializeDirectory(data []byte) ([]Entry, error) {
	r := bytes.NewReader(data)

	numEntries, err := readVarint(r)
	if err != nil {
		return nil, err
	}

	entries := make([]Entry, numEntries)

	// Tile IDs
	var lastID uint64
	for i := range entries {
		delta, err := readVarint(r)
		if err != nil {
			return nil, err
		}
		entries[i].TileID = lastID + delta
		lastID = entries[i].TileID
	}

	// Run lengths
	for i := range entries {
		rl, err := readVarint(r)
		if err != nil {
			return nil, err
		}
		entries[i].RunLength = uint32(rl)
	}

	// Lengths
	for i := range entries {
		l, err := readVarint(r)
		if err != nil {
			return nil, err
		}
		entries[i].Length = uint32(l)
	}

	// Offsets
	for i := range entries {
		tmp, err := readVarint(r)
		if err != nil {
			return nil, err
		}

		if i > 0 && tmp == 0 {
			entries[i].Offset = entries[i-1].Offset + uint64(entries[i-1].Length)
		} else {
			entries[i].Offset = tmp - 1
		}
	}

	return entries, nil
}

func writeVarint(w io.Writer, value uint64) {
	var buf [10]byte
	n := 0
	for value >= 0x80 {
		buf[n] = byte(value&0x7f) | 0x80
		value >>= 7
		n++
	}
	buf[n] = byte(value)
	n++
	_, _ = w.Write(buf[:n])
}

func readVarint(r io.ByteReader) (uint64, error) {
	var value uint64
	var shift uint
	for {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		value |= uint64(b&0x7f) << shift
		if b < 0x80 {
			break
		}
		shift += 7
		if shift >= 64 {
			return 0, errors.New("varint too long")
		}
	}
	return value, nil
}

// CompressGzip compresses data using gzip.
func CompressGzip(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DecompressGzip decompresses gzip data.
func DecompressGzip(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

// BuildRootLeaves builds the root directory and leaf directories.
func BuildRootLeaves(entries []Entry, leafSize int) (rootBytes, leavesBytes []byte, numLeaves int, err error) {
	if leafSize <= 0 {
		leafSize = 4096
	}

	var rootEntries []Entry
	var leaves bytes.Buffer

	for i := 0; i < len(entries); i += leafSize {
		end := min(i+leafSize, len(entries))

		subentries := entries[i:end]
		uncompressedLeaf := SerializeDirectory(subentries)
		compressedLeaf, err := CompressGzip(uncompressedLeaf)
		if err != nil {
			return nil, nil, 0, err
		}

		rootEntries = append(rootEntries, Entry{
			TileID:    entries[i].TileID,
			Offset:    uint64(leaves.Len()),
			Length:    uint32(len(compressedLeaf)),
			RunLength: 0, // 0 indicates this is a leaf directory reference
		})
		leaves.Write(compressedLeaf)
		numLeaves++
	}

	uncompressedRoot := SerializeDirectory(rootEntries)
	rootBytes, err = CompressGzip(uncompressedRoot)
	if err != nil {
		return nil, nil, 0, err
	}

	return rootBytes, leaves.Bytes(), numLeaves, nil
}

// MakeRootLeaves creates root and leaf directories, automatically choosing leaf size.
func MakeRootLeaves(entries []Entry) (rootBytes, leavesBytes []byte, numLeaves int, err error) {
	// Try to fit everything in the root
	testBytes := SerializeDirectory(entries)
	compressed, err := CompressGzip(testBytes)
	if err != nil {
		return nil, nil, 0, err
	}

	// If it fits in the header space (16KB - 127 bytes), use single root
	if len(compressed) <= 16384-HeaderSize {
		return compressed, nil, 0, nil
	}

	// Otherwise, build with leaf directories
	leafSize := 4096
	for {
		rootBytes, leavesBytes, numLeaves, err = BuildRootLeaves(entries, leafSize)
		if err != nil {
			return nil, nil, 0, err
		}

		if len(rootBytes) < 16384-HeaderSize {
			return rootBytes, leavesBytes, numLeaves, nil
		}

		leafSize *= 2
	}
}

// SortEntries sorts entries by tile ID.
func SortEntries(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].TileID < entries[j].TileID
	})
}
