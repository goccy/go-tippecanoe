package geojson

import (
	"strings"
	"testing"
)

func TestStreamParser_ParseStream_FeatureCollection(t *testing.T) {
	input := `{
		"type": "FeatureCollection",
		"features": [
			{"type": "Feature", "geometry": {"type": "Point", "coordinates": [0, 0]}},
			{"type": "Feature", "geometry": {"type": "Point", "coordinates": [1, 1]}}
		]
	}`

	sp := NewStreamParser(32)
	var count int
	err := sp.ParseStream(strings.NewReader(input), func(f ParsedFeature) error {
		count++
		return nil
	})

	if err != nil {
		t.Fatalf("ParseStream error: %v", err)
	}

	if count != 2 {
		t.Errorf("count = %d, want 2", count)
	}
}

func TestStreamParser_ParseStream_SingleFeature(t *testing.T) {
	input := `{"type": "Feature", "geometry": {"type": "Point", "coordinates": [10, 20]}}`

	sp := NewStreamParser(32)
	var count int
	err := sp.ParseStream(strings.NewReader(input), func(f ParsedFeature) error {
		count++
		if len(f.Geometry) == 0 {
			t.Error("Expected non-empty geometry")
		}
		return nil
	})

	if err != nil {
		t.Fatalf("ParseStream error: %v", err)
	}

	if count != 1 {
		t.Errorf("count = %d, want 1", count)
	}
}

func TestStreamParser_ParseStream_Array(t *testing.T) {
	input := `[
		{"type": "Feature", "geometry": {"type": "Point", "coordinates": [0, 0]}},
		{"type": "Feature", "geometry": {"type": "Point", "coordinates": [1, 1]}},
		{"type": "Feature", "geometry": {"type": "Point", "coordinates": [2, 2]}}
	]`

	sp := NewStreamParser(32)
	var count int
	err := sp.ParseStream(strings.NewReader(input), func(f ParsedFeature) error {
		count++
		return nil
	})

	if err != nil {
		t.Fatalf("ParseStream error: %v", err)
	}

	if count != 3 {
		t.Errorf("count = %d, want 3", count)
	}
}

func TestStreamParser_ParseStream_Geometry(t *testing.T) {
	input := `{"type": "Point", "coordinates": [10, 20]}`

	sp := NewStreamParser(32)
	var count int
	err := sp.ParseStream(strings.NewReader(input), func(f ParsedFeature) error {
		count++
		return nil
	})

	if err != nil {
		t.Fatalf("ParseStream error: %v", err)
	}

	if count != 1 {
		t.Errorf("count = %d, want 1", count)
	}
}

func TestStreamingFeatureCollector_Batch(t *testing.T) {
	var batches []int
	collector := NewStreamingFeatureCollector(3, func(batch []ParsedFeature) error {
		batches = append(batches, len(batch))
		return nil
	})

	// Add 7 features (should result in 2 full batches + 1 partial)
	for range 7 {
		err := collector.Collect(ParsedFeature{})
		if err != nil {
			t.Fatalf("Collect error: %v", err)
		}
	}

	if err := collector.Flush(); err != nil {
		t.Fatalf("Flush error: %v", err)
	}

	if len(batches) != 3 {
		t.Errorf("batches = %d, want 3", len(batches))
	}

	expected := []int{3, 3, 1}
	for i, want := range expected {
		if i < len(batches) && batches[i] != want {
			t.Errorf("batch[%d] = %d, want %d", i, batches[i], want)
		}
	}
}

func TestStreamingFeatureCollector_NoBatch(t *testing.T) {
	collector := &StreamingFeatureCollector{}

	for range 5 {
		err := collector.Collect(ParsedFeature{})
		if err != nil {
			t.Fatalf("Collect error: %v", err)
		}
	}

	if len(collector.Features) != 5 {
		t.Errorf("Features = %d, want 5", len(collector.Features))
	}
}

func BenchmarkStreamParser(b *testing.B) {
	// Create a large-ish GeoJSON
	var sb strings.Builder
	sb.WriteString(`{"type": "FeatureCollection", "features": [`)
	for i := range 1000 {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`{"type": "Feature", "geometry": {"type": "Point", "coordinates": [0, 0]}, "properties": {"id": `)
		sb.WriteString(string(rune(i)))
		sb.WriteString(`}}`)
	}
	sb.WriteString(`]}`)
	input := sb.String()

	sp := NewStreamParser(32)
	b.ResetTimer()

	for b.Loop() {
		_ = sp.ParseStream(strings.NewReader(input), func(f ParsedFeature) error {
			return nil
		})
	}
}

func BenchmarkParser(b *testing.B) {
	// Create a large-ish GeoJSON
	var sb strings.Builder
	sb.WriteString(`{"type": "FeatureCollection", "features": [`)
	for i := range 1000 {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`{"type": "Feature", "geometry": {"type": "Point", "coordinates": [0, 0]}, "properties": {"id": `)
		sb.WriteString(string(rune(i)))
		sb.WriteString(`}}`)
	}
	sb.WriteString(`]}`)
	input := sb.String()

	p := NewParser(32)
	b.ResetTimer()

	for b.Loop() {
		_, _ = p.Parse(strings.NewReader(input))
	}
}
