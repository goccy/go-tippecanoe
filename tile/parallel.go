package tile

import (
	"bytes"
	"compress/gzip"
	"runtime"
	"sync"

	"github.com/goccy/go-tippecanoe/mvt"
	"github.com/goccy/go-tippecanoe/serial"
)

// Pool for reusable objects to reduce GC pressure.
var (
	gzipWriterPool = sync.Pool{
		New: func() any {
			return gzip.NewWriter(nil)
		},
	}
	bytesBufferPool = sync.Pool{
		New: func() any {
			return new(bytes.Buffer)
		},
	}
)

// TileResult represents the result of building a single tile.
type TileResult struct {
	ID   TileID
	Data []byte
	Err  error
}

// ParallelBuilder builds tiles in parallel using a worker pool.
type ParallelBuilder struct {
	*Builder
	NumWorkers int
}

// NewParallelBuilder creates a new parallel tile builder.
func NewParallelBuilder(numWorkers int) *ParallelBuilder {
	if numWorkers <= 0 {
		numWorkers = runtime.NumCPU()
	}
	return &ParallelBuilder{
		Builder:    NewBuilder(),
		NumWorkers: numWorkers,
	}
}

// TileJob represents a job to build a single tile.
type TileJob struct {
	ID         TileID
	Features   []*serial.Feature
	LayerNames []string
}

// BuildTilesParallel builds multiple tiles in parallel.
// It returns a channel that yields TileResult values.
func (pb *ParallelBuilder) BuildTilesParallel(jobs []TileJob) <-chan TileResult {
	results := make(chan TileResult, len(jobs))
	jobChan := make(chan TileJob, len(jobs))

	// Start workers
	var wg sync.WaitGroup
	for i := 0; i < pb.NumWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobChan {
				data, err := pb.buildTilePooledMultiLayer(job.ID, job.Features, job.LayerNames)
				results <- TileResult{
					ID:   job.ID,
					Data: data,
					Err:  err,
				}
			}
		}()
	}

	// Send jobs
	go func() {
		for _, job := range jobs {
			jobChan <- job
		}
		close(jobChan)
	}()

	// Wait for completion and close results
	go func() {
		wg.Wait()
		close(results)
	}()

	return results
}

// buildTilePooledMultiLayer builds a tile with multiple layers using pooled resources.
func (pb *ParallelBuilder) buildTilePooledMultiLayer(id TileID, features []*serial.Feature, layerNames []string) ([]byte, error) {
	// Group features by layer
	featuresByLayer := make(map[int64][]*serial.Feature)
	for _, f := range features {
		featuresByLayer[f.Layer] = append(featuresByLayer[f.Layer], f)
	}

	// Calculate tile bounds
	area := int64(1) << (32 - id.Z)
	minX := int64(id.X) * area
	minY := int64(id.Y) * area
	maxX := minX + area
	maxY := minY + area
	bufferWorld := pb.Buffer * area / 256

	// Build layers in order
	var layers []mvt.Layer
	for i, layerName := range layerNames {
		layerFeatures := featuresByLayer[int64(i)]
		if len(layerFeatures) == 0 {
			continue
		}

		layer := mvt.NewLayer(layerName)
		layer.Extent = pb.Extent

		for _, f := range layerFeatures {
			tileFeature := pb.featureToTile(f, id, minX, minY, maxX, maxY, bufferWorld)
			if tileFeature == nil {
				continue
			}

			mvtFeature := tileFeature.ToMVTFeature(layer)
			if len(mvtFeature.Geometry) > 0 {
				layer.Features = append(layer.Features, mvtFeature)
			}
		}

		if len(layer.Features) > 0 {
			layers = append(layers, *layer)
		}
	}

	if len(layers) == 0 {
		return nil, nil
	}

	tile := &mvt.Tile{
		Layers: layers,
	}

	data, err := tile.Encode()
	if err != nil {
		return nil, err
	}

	if pb.Compress {
		data, err = compressPooled(data)
		if err != nil {
			return nil, err
		}
	}

	return data, nil
}

// compressPooled compresses data using pooled gzip writer.
func compressPooled(data []byte) ([]byte, error) {
	buf := bytesBufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bytesBufferPool.Put(buf)

	gz := gzipWriterPool.Get().(*gzip.Writer)
	gz.Reset(buf)
	defer gzipWriterPool.Put(gz)

	if _, err := gz.Write(data); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}

	// Make a copy since we're returning the buffer to the pool
	result := make([]byte, buf.Len())
	copy(result, buf.Bytes())
	return result, nil
}

// BatchResult holds the results of batch tile generation.
type BatchResult struct {
	Tiles       map[TileID][]byte
	Errors      []error
	TotalTiles  int
	FailedTiles int
}

// BuildTilesBatch builds all tiles and collects results.
func (pb *ParallelBuilder) BuildTilesBatch(jobs []TileJob) *BatchResult {
	result := &BatchResult{
		Tiles:      make(map[TileID][]byte),
		TotalTiles: len(jobs),
	}

	for tr := range pb.BuildTilesParallel(jobs) {
		if tr.Err != nil {
			result.Errors = append(result.Errors, tr.Err)
			result.FailedTiles++
		} else if len(tr.Data) > 0 {
			result.Tiles[tr.ID] = tr.Data
		}
	}

	return result
}

// FeatureIndex provides spatial indexing for faster feature lookups.
type FeatureIndex struct {
	features []*serial.Feature
	// Grid-based spatial index
	grid    map[gridCell][]*serial.Feature
	cellBits int
}

type gridCell struct {
	z, x, y int
}

// NewFeatureIndex creates a new spatial index for the given features.
func NewFeatureIndex(features []*serial.Feature, indexZoom int) *FeatureIndex {
	if indexZoom <= 0 {
		indexZoom = 8 // Default index at zoom 8
	}

	fi := &FeatureIndex{
		features: features,
		grid:     make(map[gridCell][]*serial.Feature),
		cellBits: indexZoom,
	}

	// Build index
	for _, f := range features {
		cells := fi.getCells(f.BBox)
		for _, cell := range cells {
			fi.grid[cell] = append(fi.grid[cell], f)
		}
	}

	return fi
}

func (fi *FeatureIndex) getCells(bbox [4]int64) []gridCell {
	// Convert bbox to grid cells at index zoom level
	area := int64(1) << (32 - fi.cellBits)

	minCX := int(bbox[0] / area)
	minCY := int(bbox[1] / area)
	maxCX := int(bbox[2] / area)
	maxCY := int(bbox[3] / area)

	// Clamp to valid range
	maxCell := (1 << fi.cellBits) - 1
	if minCX < 0 {
		minCX = 0
	}
	if minCY < 0 {
		minCY = 0
	}
	if maxCX > maxCell {
		maxCX = maxCell
	}
	if maxCY > maxCell {
		maxCY = maxCell
	}

	var cells []gridCell
	for cx := minCX; cx <= maxCX; cx++ {
		for cy := minCY; cy <= maxCY; cy++ {
			cells = append(cells, gridCell{z: fi.cellBits, x: cx, y: cy})
		}
	}
	return cells
}

// FeaturesForTile returns features that may intersect the given tile.
func (fi *FeatureIndex) FeaturesForTile(id TileID, buffer int64) []*serial.Feature {
	// Calculate expanded tile bounds for buffer
	area := int64(1) << (32 - id.Z)
	bufferWorld := buffer * area / 256

	minX := int64(id.X)*area - bufferWorld
	minY := int64(id.Y)*area - bufferWorld
	maxX := int64(id.X+1)*area + bufferWorld
	maxY := int64(id.Y+1)*area + bufferWorld

	tileBBox := [4]int64{minX, minY, maxX, maxY}

	// Find candidate cells
	cells := fi.getCells(tileBBox)

	// Collect unique features from cells
	seen := make(map[*serial.Feature]bool)
	var result []*serial.Feature

	for _, cell := range cells {
		for _, f := range fi.grid[cell] {
			if seen[f] {
				continue
			}
			seen[f] = true

			// Fine-grained intersection check
			if intersects(f.BBox, tileBBox) {
				result = append(result, f)
			}
		}
	}

	return result
}

func intersects(a, b [4]int64) bool {
	return a[0] <= b[2] && a[2] >= b[0] && a[1] <= b[3] && a[3] >= b[1]
}

// Stats returns statistics about the index.
func (fi *FeatureIndex) Stats() (numCells, avgFeaturesPerCell int) {
	numCells = len(fi.grid)
	if numCells == 0 {
		return 0, 0
	}

	total := 0
	for _, features := range fi.grid {
		total += len(features)
	}
	avgFeaturesPerCell = total / numCells
	return
}
