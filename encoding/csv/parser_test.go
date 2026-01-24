package csv

import (
	"strings"
	"testing"

	"github.com/goccy/go-tippecanoe/geometry"
)

func TestParser_Parse(t *testing.T) {
	tests := []struct {
		name    string
		csv     string
		wantLen int
		wantErr bool
	}{
		{
			name: "simple lat/lon",
			csv: `lat,lon,name
40.7128,-74.0060,New York
34.0522,-118.2437,Los Angeles`,
			wantLen: 2,
			wantErr: false,
		},
		{
			name: "x/y columns",
			csv: `x,y,name
-74.0060,40.7128,New York
-118.2437,34.0522,Los Angeles`,
			wantLen: 2,
			wantErr: false,
		},
		{
			name: "latitude/longitude columns",
			csv: `latitude,longitude,city
40.7128,-74.0060,NYC
34.0522,-118.2437,LA`,
			wantLen: 2,
			wantErr: false,
		},
		{
			name: "missing columns",
			csv: `name,value
foo,bar`,
			wantLen: 0,
			wantErr: true,
		},
		{
			name: "empty values",
			csv: `lat,lon,name
40.7128,-74.0060,New York
,,Empty`,
			wantLen: 1,
			wantErr: false,
		},
		{
			name: "numeric properties",
			csv: `lat,lon,population,area
40.7128,-74.0060,8336817,302.6
34.0522,-118.2437,3979576,468.7`,
			wantLen: 2,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewParser()
			features, err := p.Parse(strings.NewReader(tt.csv))

			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && len(features) != tt.wantLen {
				t.Errorf("Parse() returned %d features, want %d", len(features), tt.wantLen)
			}
		})
	}
}

func TestParser_ParseWithExplicitColumns(t *testing.T) {
	csv := `longitude,latitude,name
-74.0060,40.7128,New York
-118.2437,34.0522,Los Angeles`

	p := NewParser()
	p.LatColumn = "latitude"
	p.LonColumn = "longitude"

	features, err := p.Parse(strings.NewReader(csv))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 2 {
		t.Errorf("Parse() returned %d features, want 2", len(features))
	}
}

func TestParser_FeatureProperties(t *testing.T) {
	csv := `lat,lon,name,population,active
40.7128,-74.0060,New York,8336817,true`

	p := NewParser()
	features, err := p.Parse(strings.NewReader(csv))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 1 {
		t.Fatalf("Parse() returned %d features, want 1", len(features))
	}

	f := features[0]

	// Check feature type
	if f.T != int8(geometry.GeomTypePoint) {
		t.Errorf("Feature type = %d, want %d", f.T, geometry.GeomTypePoint)
	}

	// Check properties
	if len(f.FullKeys) != 3 {
		t.Errorf("Feature has %d keys, want 3", len(f.FullKeys))
	}

	// Verify keys
	expectedKeys := []string{"name", "population", "active"}
	for i, k := range expectedKeys {
		if i < len(f.FullKeys) && f.FullKeys[i] != k {
			t.Errorf("Key[%d] = %s, want %s", i, f.FullKeys[i], k)
		}
	}
}

func TestParser_Geometry(t *testing.T) {
	csv := `lat,lon,name
0,0,Origin`

	p := NewParser()
	features, err := p.Parse(strings.NewReader(csv))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 1 {
		t.Fatalf("Parse() returned %d features, want 1", len(features))
	}

	f := features[0]

	// Point at origin should have geometry
	if len(f.Geometry) == 0 {
		t.Error("Feature geometry is empty")
	}

	// Should be a MoveTo operation
	if f.Geometry[0].Op != geometry.OpMoveTo {
		t.Errorf("First geometry op = %d, want %d (MoveTo)", f.Geometry[0].Op, geometry.OpMoveTo)
	}
}

func TestFindLatLonColumns(t *testing.T) {
	tests := []struct {
		name     string
		header   []string
		wantLat  int
		wantLon  int
	}{
		{
			name:    "lat/lon",
			header:  []string{"lat", "lon", "name"},
			wantLat: 0,
			wantLon: 1,
		},
		{
			name:    "y/x",
			header:  []string{"x", "y", "name"},
			wantLat: 1,
			wantLon: 0,
		},
		{
			name:    "latitude/longitude",
			header:  []string{"name", "latitude", "longitude"},
			wantLat: 1,
			wantLon: 2,
		},
		{
			name:    "lng variant",
			header:  []string{"lng", "lat"},
			wantLat: 1,
			wantLon: 0,
		},
		{
			name:    "long variant",
			header:  []string{"long", "lat"},
			wantLat: 1,
			wantLon: 0,
		},
		{
			name:    "not found",
			header:  []string{"name", "value"},
			wantLat: -1,
			wantLon: -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewParser()
			gotLat, gotLon := p.findLatLonColumns(tt.header)

			if gotLat != tt.wantLat {
				t.Errorf("findLatLonColumns() latCol = %d, want %d", gotLat, tt.wantLat)
			}
			if gotLon != tt.wantLon {
				t.Errorf("findLatLonColumns() lonCol = %d, want %d", gotLon, tt.wantLon)
			}
		})
	}
}

func TestIsNumber(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"123", true},
		{"-123", true},
		{"+123", true},
		{"123.456", true},
		{"-123.456", true},
		{"1e10", true},
		{"1.5e-10", true},
		{"", false},
		{"abc", false},
		{"12.34.56", false},
		{"-", false},
		{"+", false},
		{"1e", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := isNumber(tt.input); got != tt.want {
				t.Errorf("isNumber(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
