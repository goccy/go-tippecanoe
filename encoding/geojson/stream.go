package geojson

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
)

// StreamParser parses GeoJSON features from a stream, processing one feature at a time.
// This is useful for large files that don't fit in memory.
type StreamParser struct {
	*Parser
}

// NewStreamParser creates a new streaming GeoJSON parser.
func NewStreamParser(zoom int) *StreamParser {
	return &StreamParser{
		Parser: NewParser(zoom),
	}
}

// FeatureCallback is called for each parsed feature.
type FeatureCallback func(feature ParsedFeature) error

// ParseStream parses GeoJSON from a reader and calls the callback for each feature.
// This allows processing large files without loading them entirely into memory.
func (sp *StreamParser) ParseStream(r io.Reader, callback FeatureCallback) error {
	br := bufio.NewReaderSize(r, 64*1024) // 64KB buffer

	// Read the first non-whitespace character to determine the type
	firstByte, err := peekNonWhitespace(br)
	if err != nil {
		return err
	}

	switch firstByte {
	case '{':
		// Could be a single Feature, FeatureCollection, or Geometry
		return sp.parseStreamObject(br, callback)
	case '[':
		// Array of features or geometries
		return sp.parseStreamArray(br, callback)
	default:
		return fmt.Errorf("unexpected character: %c", firstByte)
	}
}

func peekNonWhitespace(br *bufio.Reader) (byte, error) {
	for {
		b, err := br.Peek(1)
		if err != nil {
			return 0, err
		}
		if b[0] != ' ' && b[0] != '\t' && b[0] != '\n' && b[0] != '\r' {
			return b[0], nil
		}
		_, _ = br.ReadByte() // consume whitespace
	}
}

func (sp *StreamParser) parseStreamObject(r io.Reader, callback FeatureCallback) error {
	// Use a json decoder
	decoder := json.NewDecoder(r)

	// Parse the outer object
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return err
	}

	// Determine the type
	var typeCheck struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &typeCheck); err != nil {
		return err
	}

	switch typeCheck.Type {
	case "FeatureCollection":
		return sp.parseStreamFeatureCollection(raw, callback)
	case "Feature":
		return sp.parseStreamSingleFeature(raw, callback)
	default:
		// Try as geometry
		return sp.parseStreamGeometry(raw, callback)
	}
}

func (sp *StreamParser) parseStreamFeatureCollection(data json.RawMessage, callback FeatureCallback) error {
	// Parse the FeatureCollection
	var fc struct {
		Features []json.RawMessage `json:"features"`
	}
	if err := json.Unmarshal(data, &fc); err != nil {
		return err
	}

	// Process each feature
	for i, featureData := range fc.Features {
		if err := sp.parseStreamSingleFeature(featureData, callback); err != nil {
			return fmt.Errorf("feature %d: %w", i, err)
		}
	}

	return nil
}

func (sp *StreamParser) parseStreamSingleFeature(data json.RawMessage, callback FeatureCallback) error {
	var f Feature
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}

	// Skip null geometry
	if f.Geometry == nil {
		return nil
	}

	// Parse the feature using the parent parser
	features, err := sp.parseFeature(&f)
	if err != nil {
		return err
	}

	for _, pf := range features {
		if err := callback(pf); err != nil {
			return err
		}
	}

	return nil
}

func (sp *StreamParser) parseStreamGeometry(data json.RawMessage, callback FeatureCallback) error {
	var g Geometry
	if err := json.Unmarshal(data, &g); err != nil {
		return err
	}

	// Create a feature from the geometry
	f := Feature{
		Type:     "Feature",
		Geometry: &g,
	}

	features, err := sp.parseFeature(&f)
	if err != nil {
		return err
	}

	for _, pf := range features {
		if err := callback(pf); err != nil {
			return err
		}
	}

	return nil
}

func (sp *StreamParser) parseStreamArray(r io.Reader, callback FeatureCallback) error {
	decoder := json.NewDecoder(r)

	// Consume opening bracket
	_, err := decoder.Token()
	if err != nil {
		return err
	}

	// Read each element
	i := 0
	for decoder.More() {
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return fmt.Errorf("element %d: %w", i, err)
		}

		// Try as feature first
		if err := sp.parseStreamSingleFeature(raw, callback); err != nil {
			// Try as geometry
			if err := sp.parseStreamGeometry(raw, callback); err != nil {
				return fmt.Errorf("element %d: %w", i, err)
			}
		}
		i++
	}

	// Consume closing bracket
	_, err = decoder.Token()
	return err
}

// StreamingFeatureCollector collects features from a stream with optional batching.
type StreamingFeatureCollector struct {
	Features  []ParsedFeature
	BatchSize int
	OnBatch   func([]ParsedFeature) error

	current []ParsedFeature
}

// NewStreamingFeatureCollector creates a collector that batches features.
func NewStreamingFeatureCollector(batchSize int, onBatch func([]ParsedFeature) error) *StreamingFeatureCollector {
	return &StreamingFeatureCollector{
		BatchSize: batchSize,
		OnBatch:   onBatch,
		current:   make([]ParsedFeature, 0, batchSize),
	}
}

// Collect is a callback that collects features.
func (sfc *StreamingFeatureCollector) Collect(feature ParsedFeature) error {
	if sfc.OnBatch != nil && sfc.BatchSize > 0 {
		sfc.current = append(sfc.current, feature)
		if len(sfc.current) >= sfc.BatchSize {
			if err := sfc.OnBatch(sfc.current); err != nil {
				return err
			}
			sfc.current = sfc.current[:0] // Reset slice
		}
	} else {
		sfc.Features = append(sfc.Features, feature)
	}
	return nil
}

// Flush flushes any remaining features in the current batch.
func (sfc *StreamingFeatureCollector) Flush() error {
	if sfc.OnBatch != nil && len(sfc.current) > 0 {
		if err := sfc.OnBatch(sfc.current); err != nil {
			return err
		}
		sfc.current = sfc.current[:0]
	}
	return nil
}
