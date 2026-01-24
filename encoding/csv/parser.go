// Package csv implements CSV/GeoCSV input parsing.
package csv

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/goccy/go-tippecanoe/geometry"
	"github.com/goccy/go-tippecanoe/serial"
)

// Parser parses CSV files with lat/lon columns into features.
type Parser struct {
	// LatColumn is the name of the latitude column (default: auto-detect)
	LatColumn string
	// LonColumn is the name of the longitude column (default: auto-detect)
	LonColumn string
	// Layer is the layer index
	Layer int
	// LayerName is the name of the layer
	LayerName string
}

// NewParser creates a new CSV parser with default settings.
func NewParser() *Parser {
	return &Parser{
		LayerName: "csv",
	}
}

// ParseFile parses a CSV file and returns features.
func (p *Parser) ParseFile(filename string) ([]*serial.Feature, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer func() { _ = f.Close() }()

	return p.Parse(f)
}

// Parse parses CSV data from a reader and returns features.
func (p *Parser) Parse(r io.Reader) ([]*serial.Feature, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1 // Allow variable number of fields

	// Read header
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("failed to read header: %w", err)
	}

	// Find lat/lon columns
	latCol, lonCol := p.findLatLonColumns(header)
	if latCol < 0 || lonCol < 0 {
		return nil, fmt.Errorf("could not find latitude and longitude columns")
	}

	var features []*serial.Feature
	var seq int64

	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read record: %w", err)
		}

		if len(record) <= latCol || len(record) <= lonCol {
			continue
		}

		// Parse coordinates
		latStr := strings.TrimSpace(record[latCol])
		lonStr := strings.TrimSpace(record[lonCol])

		if latStr == "" || lonStr == "" {
			continue
		}

		lat, err := strconv.ParseFloat(latStr, 64)
		if err != nil {
			continue
		}

		lon, err := strconv.ParseFloat(lonStr, 64)
		if err != nil {
			continue
		}

		// Convert to tile coordinates
		x, y := geometry.LonLatToTile(lon, lat, 32)

		// Create geometry
		geom := geometry.DrawVec{
			geometry.NewDraw(geometry.OpMoveTo, x, y),
		}

		// Build properties
		keys := make([]string, 0, len(header)-2)
		values := make([]serial.Val, 0, len(header)-2)

		for i, col := range header {
			if i == latCol || i == lonCol {
				continue
			}

			if i >= len(record) {
				continue
			}

			value := strings.TrimSpace(record[i])
			keys = append(keys, col)

			// Try to parse as number
			if isNumber(value) {
				values = append(values, serial.NewVal(serial.ValueTypeDouble, value))
				continue
			}

			// String value
			values = append(values, serial.NewVal(serial.ValueTypeString, value))
		}

		// Create feature
		bbox := [4]int64{x, y, x, y}
		feature := &serial.Feature{
			Layer:      int64(p.Layer),
			Seq:        seq,
			T:          int8(geometry.GeomTypePoint),
			Geometry:   geom,
			FullKeys:   keys,
			FullValues: values,
			BBox:       bbox,
		}

		features = append(features, feature)
		seq++
	}

	return features, nil
}

// findLatLonColumns finds the latitude and longitude column indices.
func (p *Parser) findLatLonColumns(header []string) (latCol, lonCol int) {
	latCol, lonCol = -1, -1

	// Use explicit column names if provided
	if p.LatColumn != "" && p.LonColumn != "" {
		for i, col := range header {
			if strings.EqualFold(col, p.LatColumn) {
				latCol = i
			}
			if strings.EqualFold(col, p.LonColumn) {
				lonCol = i
			}
		}
		return
	}

	// Auto-detect columns
	for i, col := range header {
		lower := strings.ToLower(col)

		// Latitude detection
		if lower == "y" || lower == "lat" || strings.Contains(lower, "latitude") {
			latCol = i
		}

		// Longitude detection
		if lower == "x" || lower == "lon" || lower == "lng" || lower == "long" || strings.Contains(lower, "longitude") {
			lonCol = i
		}
	}

	return
}

// isNumber checks if a string represents a number.
func isNumber(s string) bool {
	if s == "" {
		return false
	}

	// Handle optional sign
	start := 0
	if s[0] == '+' || s[0] == '-' {
		start = 1
		if len(s) == 1 {
			return false
		}
	}

	hasDigit := false
	hasDecimal := false

	for i := start; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			hasDigit = true
		} else if c == '.' {
			if hasDecimal {
				return false // Multiple decimal points
			}
			hasDecimal = true
		} else if c == 'e' || c == 'E' {
			// Scientific notation
			if !hasDigit || i == len(s)-1 {
				return false
			}
			// Check exponent part
			i++
			if i < len(s) && (s[i] == '+' || s[i] == '-') {
				i++
			}
			for ; i < len(s); i++ {
				if s[i] < '0' || s[i] > '9' {
					return false
				}
			}
			return true
		} else {
			return false
		}
	}

	return hasDigit
}
