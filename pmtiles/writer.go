package pmtiles

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Metadata contains tileset metadata.
type Metadata struct {
	Name        string
	Description string
	Version     int
	Attribution string
	Format      string
	Type        string
	MinZoom     int
	MaxZoom     int
	MinLon      float64
	MinLat      float64
	MaxLon      float64
	MaxLat      float64
	CenterLon   float64
	CenterLat   float64
	CenterZoom  int

	// JSON-encoded fields
	VectorLayers string
	TileStats    string

	// Generator info
	Generator        string
	GeneratorOptions string
}

// TileData represents a tile and its data.
type TileData struct {
	Z    int
	X    int
	Y    int
	Data []byte
}

// Writer writes tiles to a PMTiles file.
type Writer struct {
	path     string
	metadata Metadata
	tiles    []TileData
	compress bool
}

// NewWriter creates a new PMTiles writer.
func NewWriter(path string, m Metadata) *Writer {
	return &Writer{
		path:     path,
		metadata: m,
		tiles:    make([]TileData, 0),
		compress: true,
	}
}

// SetCompression sets whether tiles should be compressed.
func (w *Writer) SetCompression(compress bool) {
	w.compress = compress
}

// AddTile adds a tile to the archive.
func (w *Writer) AddTile(z, x, y int, data []byte) {
	w.tiles = append(w.tiles, TileData{Z: z, X: x, Y: y, Data: data})
}

// Close finalizes and writes the PMTiles file.
func (w *Writer) Close() error {
	if len(w.tiles) == 0 {
		return fmt.Errorf("no tiles to write")
	}

	// Sort tiles by tile ID
	sort.Slice(w.tiles, func(i, j int) bool {
		idI := ZXYToTileID(uint8(w.tiles[i].Z), uint32(w.tiles[i].X), uint32(w.tiles[i].Y))
		idJ := ZXYToTileID(uint8(w.tiles[j].Z), uint32(w.tiles[j].X), uint32(w.tiles[j].Y))
		return idI < idJ
	})

	// Build tile entries and collect unique tile data
	type tileContent struct {
		offset uint64
		length uint32
	}

	var entries []Entry
	var tileDataBuf []byte
	hashToContent := make(map[string]tileContent)

	for _, t := range w.tiles {
		tileID := ZXYToTileID(uint8(t.Z), uint32(t.X), uint32(t.Y))

		// Hash the tile data to detect duplicates
		hash := hashBytes(t.Data)

		if existing, found := hashToContent[hash]; found {
			// Reuse existing tile data
			entries = append(entries, Entry{
				TileID:    tileID,
				Offset:    existing.offset,
				Length:    existing.length,
				RunLength: 1,
			})
		} else {
			// New tile data
			offset := uint64(len(tileDataBuf))
			length := uint32(len(t.Data))

			tileDataBuf = append(tileDataBuf, t.Data...)

			entries = append(entries, Entry{
				TileID:    tileID,
				Offset:    offset,
				Length:    length,
				RunLength: 1,
			})

			hashToContent[hash] = tileContent{offset: offset, length: length}
		}
	}

	// Optimize entries for runs
	entries = optimizeRuns(entries)

	// Build root and leaf directories
	rootBytes, leavesBytes, _, err := MakeRootLeaves(entries)
	if err != nil {
		return fmt.Errorf("failed to build directories: %w", err)
	}

	// Build metadata JSON
	metadataJSON, err := w.buildMetadataJSON()
	if err != nil {
		return fmt.Errorf("failed to build metadata: %w", err)
	}

	compressedMetadata, err := CompressGzip(metadataJSON)
	if err != nil {
		return fmt.Errorf("failed to compress metadata: %w", err)
	}

	// Build header
	header := &Header{
		RootDirOffset:       HeaderSize,
		RootDirBytes:        uint64(len(rootBytes)),
		Clustered:           true,
		InternalCompression: CompressionGzip,
		TileType:            TileTypeMVT,
		MinZoom:             uint8(w.metadata.MinZoom),
		MaxZoom:             uint8(w.metadata.MaxZoom),
		MinLonE7:            int32(w.metadata.MinLon * 10000000),
		MinLatE7:            int32(w.metadata.MinLat * 10000000),
		MaxLonE7:            int32(w.metadata.MaxLon * 10000000),
		MaxLatE7:            int32(w.metadata.MaxLat * 10000000),
		CenterZoom:          uint8(w.metadata.CenterZoom),
		CenterLonE7:         int32(w.metadata.CenterLon * 10000000),
		CenterLatE7:         int32(w.metadata.CenterLat * 10000000),
		AddressedTilesCount: uint64(len(w.tiles)),
		TileEntriesCount:    uint64(len(entries)),
		TileContentsCount:   uint64(len(hashToContent)),
	}

	if w.compress {
		header.TileCompression = CompressionGzip
	} else {
		header.TileCompression = CompressionNone
	}

	header.JSONMetadataOffset = header.RootDirOffset + header.RootDirBytes
	header.JSONMetadataBytes = uint64(len(compressedMetadata))
	header.LeafDirsOffset = header.JSONMetadataOffset + header.JSONMetadataBytes
	header.LeafDirsBytes = uint64(len(leavesBytes))
	header.TileDataOffset = header.LeafDirsOffset + header.LeafDirsBytes
	header.TileDataBytes = uint64(len(tileDataBuf))

	// Ensure directory exists
	if dir := filepath.Dir(w.path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create directory: %w", err)
		}
	}

	// Write to file
	f, err := os.Create(w.path)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer func() { _ = f.Close() }()

	// Write header
	if _, err := f.Write(header.Serialize()); err != nil {
		return fmt.Errorf("failed to write header: %w", err)
	}

	// Write root directory
	if _, err := f.Write(rootBytes); err != nil {
		return fmt.Errorf("failed to write root directory: %w", err)
	}

	// Write metadata
	if _, err := f.Write(compressedMetadata); err != nil {
		return fmt.Errorf("failed to write metadata: %w", err)
	}

	// Write leaf directories
	if _, err := f.Write(leavesBytes); err != nil {
		return fmt.Errorf("failed to write leaf directories: %w", err)
	}

	// Write tile data
	if _, err := f.Write(tileDataBuf); err != nil {
		return fmt.Errorf("failed to write tile data: %w", err)
	}

	return nil
}

func (w *Writer) buildMetadataJSON() ([]byte, error) {
	m := make(map[string]any)

	if w.metadata.Name != "" {
		m["name"] = w.metadata.Name
	}
	if w.metadata.Description != "" {
		m["description"] = w.metadata.Description
	}
	if w.metadata.Format != "" {
		m["format"] = w.metadata.Format
	}
	if w.metadata.Type != "" {
		m["type"] = w.metadata.Type
	}
	if w.metadata.Version > 0 {
		m["version"] = fmt.Sprintf("%d", w.metadata.Version)
	}
	if w.metadata.Attribution != "" {
		m["attribution"] = w.metadata.Attribution
	}
	if w.metadata.Generator != "" {
		m["generator"] = w.metadata.Generator
	}
	if w.metadata.GeneratorOptions != "" {
		m["generator_options"] = w.metadata.GeneratorOptions
	}

	if w.metadata.VectorLayers != "" {
		var layers any
		if err := json.Unmarshal([]byte(w.metadata.VectorLayers), &layers); err == nil {
			m["vector_layers"] = layers
		}
	}

	if w.metadata.TileStats != "" {
		var stats any
		if err := json.Unmarshal([]byte(w.metadata.TileStats), &stats); err == nil {
			m["tilestats"] = stats
		}
	}

	return json.Marshal(m)
}

// hashBytes creates a simple hash string for tile data deduplication.
func hashBytes(data []byte) string {
	// Simple FNV-1a hash
	var h uint64 = 14695981039346656037
	for _, b := range data {
		h ^= uint64(b)
		h *= 1099511628211
	}
	return fmt.Sprintf("%d:%x", len(data), h)
}

// optimizeRuns merges consecutive entries with the same offset into runs.
func optimizeRuns(entries []Entry) []Entry {
	if len(entries) == 0 {
		return entries
	}

	result := make([]Entry, 0, len(entries))
	current := entries[0]

	for i := 1; i < len(entries); i++ {
		e := entries[i]
		// Check if this entry is consecutive and points to the same data
		if e.TileID == current.TileID+uint64(current.RunLength) && e.Offset == current.Offset {
			current.RunLength++
		} else {
			result = append(result, current)
			current = e
		}
	}
	result = append(result, current)

	return result
}

// HasSuffix returns true if the filename has a .pmtiles extension.
func HasSuffix(filename string) bool {
	return strings.HasSuffix(strings.ToLower(filename), ".pmtiles")
}

// Reader reads tiles from a PMTiles file.
type Reader struct {
	data   []byte
	header *Header
}

// OpenReader opens a PMTiles file for reading.
func OpenReader(path string) (*Reader, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	if len(data) < HeaderSize {
		return nil, fmt.Errorf("file too small")
	}

	header, err := DeserializeHeader(data[:HeaderSize])
	if err != nil {
		return nil, fmt.Errorf("failed to parse header: %w", err)
	}

	return &Reader{
		data:   data,
		header: header,
	}, nil
}

// Header returns the PMTiles header.
func (r *Reader) Header() *Header {
	return r.header
}

// GetTile retrieves a tile by z/x/y coordinates.
func (r *Reader) GetTile(z, x, y int) ([]byte, error) {
	tileID := ZXYToTileID(uint8(z), uint32(x), uint32(y))

	// Search in directories
	offset, length, err := r.findTile(tileID)
	if err != nil {
		return nil, err
	}

	if length == 0 {
		return nil, nil // Tile not found
	}

	// Extract tile data
	if r.header.TileDataOffset+offset+uint64(length) > uint64(len(r.data)) {
		return nil, fmt.Errorf("tile data out of bounds")
	}

	return r.data[r.header.TileDataOffset+offset : r.header.TileDataOffset+offset+uint64(length)], nil
}

func (r *Reader) findTile(tileID uint64) (offset uint64, length uint32, err error) {
	dirOffset := r.header.RootDirOffset
	dirLength := r.header.RootDirBytes

	for range 4 {
		if dirOffset+dirLength > uint64(len(r.data)) {
			return 0, 0, fmt.Errorf("directory out of bounds")
		}

		dirData := r.data[dirOffset : dirOffset+dirLength]
		var decompressed []byte

		if r.header.InternalCompression == CompressionGzip {
			decompressed, err = DecompressGzip(dirData)
			if err != nil {
				return 0, 0, fmt.Errorf("failed to decompress directory: %w", err)
			}
		} else {
			decompressed = dirData
		}

		entries, err := DeserializeDirectory(decompressed)
		if err != nil {
			return 0, 0, fmt.Errorf("failed to parse directory: %w", err)
		}

		entry := findTileInEntries(entries, tileID)
		if entry.Length == 0 {
			return 0, 0, nil // Not found
		}

		if entry.RunLength > 0 {
			// This is a tile entry
			return entry.Offset, entry.Length, nil
		}

		// This is a leaf directory reference
		dirOffset = r.header.LeafDirsOffset + entry.Offset
		dirLength = uint64(entry.Length)
	}

	return 0, 0, nil
}

func findTileInEntries(entries []Entry, tileID uint64) Entry {
	// Binary search
	left, right := 0, len(entries)-1

	for left <= right {
		mid := (left + right) / 2
		if entries[mid].TileID == tileID {
			return entries[mid]
		}
		if entries[mid].TileID < tileID {
			left = mid + 1
		} else {
			right = mid - 1
		}
	}

	// Check if tile is in a run
	if right >= 0 {
		entry := entries[right]
		if entry.RunLength > 0 && tileID >= entry.TileID && tileID < entry.TileID+uint64(entry.RunLength) {
			return entry
		}
	}

	return Entry{}
}

// GetMetadata returns the metadata JSON.
func (r *Reader) GetMetadata() (map[string]any, error) {
	if r.header.JSONMetadataBytes == 0 {
		return nil, nil
	}

	start := r.header.JSONMetadataOffset
	end := start + r.header.JSONMetadataBytes

	if end > uint64(len(r.data)) {
		return nil, fmt.Errorf("metadata out of bounds")
	}

	metaData := r.data[start:end]

	var decompressed []byte
	var err error

	if r.header.InternalCompression == CompressionGzip {
		decompressed, err = DecompressGzip(metaData)
		if err != nil {
			return nil, fmt.Errorf("failed to decompress metadata: %w", err)
		}
	} else {
		decompressed = metaData
	}

	var result map[string]any
	if err := json.Unmarshal(decompressed, &result); err != nil {
		return nil, fmt.Errorf("failed to parse metadata JSON: %w", err)
	}

	return result, nil
}

// Close closes the reader (no-op for memory-mapped file).
func (r *Reader) Close() error {
	r.data = nil
	r.header = nil
	return nil
}

// CopyTo copies all tiles to a writer.
func (r *Reader) CopyTo(w io.Writer) error {
	_, err := w.Write(r.data)
	return err
}
