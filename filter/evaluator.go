// Package filter implements Mapbox GL-style filter expression evaluation.
package filter

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Value represents a property value that can be compared.
type Value struct {
	Type    ValueType
	String  string
	Number  float64
	Bool    bool
	IsNull  bool
	NoValue bool // indicates the key doesn't exist
}

// ValueType represents the type of a filter value.
type ValueType int

const (
	ValueTypeString ValueType = iota
	ValueTypeNumber
	ValueTypeBool
	ValueTypeNull
	ValueTypeNoKey
)

// PropertyGetter is a function that retrieves a property value by key.
type PropertyGetter func(key string) Value

// Filter represents a parsed filter expression.
type Filter struct {
	raw any
}

// ParseFilter parses a JSON filter string into a Filter.
func ParseFilter(s string) (*Filter, error) {
	var raw any
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil, fmt.Errorf("failed to parse filter: %w", err)
	}
	return &Filter{raw: raw}, nil
}

// ReadFilter reads a filter from a file.
func ReadFilter(filename string) (*Filter, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read filter file: %w", err)
	}
	return ParseFilter(string(data))
}

// Evaluate evaluates the filter against a feature using the given property getter.
// The layer parameter is used to match layer-specific filters.
// Returns true if the feature passes the filter.
func (f *Filter) Evaluate(getter PropertyGetter, layer string) bool {
	if f == nil || f.raw == nil {
		return true
	}

	// Top-level filter should be a hash/object with layer names as keys
	hash, ok := f.raw.(map[string]any)
	if !ok {
		return true
	}

	// Check layer-specific filter
	if layerFilter, exists := hash[layer]; exists {
		if !eval(getter, layerFilter) {
			return false
		}
	}

	// Check wildcard filter
	if wildcardFilter, exists := hash["*"]; exists {
		if !eval(getter, wildcardFilter) {
			return false
		}
	}

	return true
}

// EvaluateSimple evaluates a simple filter (not wrapped in layer hash) against a feature.
func (f *Filter) EvaluateSimple(getter PropertyGetter) bool {
	if f == nil || f.raw == nil {
		return true
	}
	return eval(getter, f.raw)
}

// eval evaluates a filter expression.
// Returns: true (pass), false (fail)
func eval(getter PropertyGetter, filter any) bool {
	if filter == nil {
		return true
	}

	switch v := filter.(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return evalArray(getter, v)
	}

	return true
}

func evalArray(getter PropertyGetter, arr []any) bool {
	if len(arr) < 1 {
		return true
	}

	op, ok := arr[0].(string)
	if !ok {
		return true
	}

	switch op {
	case "has", "!has":
		return evalHas(getter, arr, op == "!has")

	case "==", "!=", ">", ">=", "<", "<=":
		return evalComparison(getter, arr, op)

	case "all":
		return evalAll(getter, arr)

	case "any":
		return evalAny(getter, arr)

	case "none":
		return !evalAny(getter, arr)

	case "in", "!in":
		return evalIn(getter, arr, op == "!in")

	case "!":
		if len(arr) != 2 {
			return true
		}
		return !eval(getter, arr[1])

	case "attribute-filter":
		// attribute-filter is handled specially - it always returns true
		// but marks attributes for exclusion if the sub-filter fails
		// For now, we just evaluate the sub-filter
		if len(arr) != 3 {
			return true
		}
		return eval(getter, arr[2])
	}

	return true
}

func evalHas(getter PropertyGetter, arr []any, negate bool) bool {
	if len(arr) != 2 {
		return true
	}

	key, ok := arr[1].(string)
	if !ok {
		return true
	}

	val := getter(key)
	hasKey := val.Type != ValueTypeNoKey

	if negate {
		return !hasKey
	}
	return hasKey
}

func evalComparison(getter PropertyGetter, arr []any, op string) bool {
	if len(arr) != 3 {
		return true
	}

	key, ok := arr[1].(string)
	if !ok {
		return true
	}

	val := getter(key)
	if val.Type == ValueTypeNoKey {
		// Key not found - != returns true, others return false
		return op == "!="
	}

	cmp, ok := compare(val, arr[2])
	if !ok {
		// Type mismatch - != returns true, others return false
		return op == "!="
	}

	switch op {
	case "==":
		return cmp == 0
	case "!=":
		return cmp != 0
	case ">":
		return cmp > 0
	case ">=":
		return cmp >= 0
	case "<":
		return cmp < 0
	case "<=":
		return cmp <= 0
	}

	return true
}

func evalAll(getter PropertyGetter, arr []any) bool {
	for i := 1; i < len(arr); i++ {
		if !eval(getter, arr[i]) {
			return false
		}
	}
	return true
}

func evalAny(getter PropertyGetter, arr []any) bool {
	for i := 1; i < len(arr); i++ {
		if eval(getter, arr[i]) {
			return true
		}
	}
	return false
}

func evalIn(getter PropertyGetter, arr []any, negate bool) bool {
	if len(arr) < 2 {
		return true
	}

	key, ok := arr[1].(string)
	if !ok {
		return true
	}

	val := getter(key)
	if val.Type == ValueTypeNoKey {
		// Key not found - !in returns true, in returns false
		return negate
	}

	found := false
	for i := 2; i < len(arr); i++ {
		cmp, ok := compare(val, arr[i])
		if ok && cmp == 0 {
			found = true
			break
		}
	}

	if negate {
		return !found
	}
	return found
}

// compare compares a Value with a JSON value.
// Returns (comparison result, success).
// comparison result: -1 (less), 0 (equal), 1 (greater)
func compare(val Value, jsonVal any) (int, bool) {
	switch val.Type {
	case ValueTypeString:
		s, ok := jsonVal.(string)
		if !ok {
			return 0, false
		}
		return strings.Compare(val.String, s), true

	case ValueTypeNumber:
		n, ok := jsonVal.(float64)
		if !ok {
			return 0, false
		}
		if val.Number < n {
			return -1, true
		} else if val.Number > n {
			return 1, true
		}
		return 0, true

	case ValueTypeBool:
		b, ok := jsonVal.(bool)
		if !ok {
			return 0, false
		}
		if val.Bool == b {
			return 0, true
		}
		if val.Bool {
			return 1, true
		}
		return -1, true

	case ValueTypeNull:
		if jsonVal == nil {
			return 0, true
		}
		return 0, false

	case ValueTypeNoKey:
		return 0, false
	}

	return 0, false
}

// StringValue creates a string Value.
func StringValue(s string) Value {
	return Value{Type: ValueTypeString, String: s}
}

// NumberValue creates a number Value.
func NumberValue(n float64) Value {
	return Value{Type: ValueTypeNumber, Number: n}
}

// BoolValue creates a boolean Value.
func BoolValue(b bool) Value {
	return Value{Type: ValueTypeBool, Bool: b}
}

// NullValue creates a null Value.
func NullValue() Value {
	return Value{Type: ValueTypeNull, IsNull: true}
}

// NoKeyValue creates a Value indicating the key doesn't exist.
func NoKeyValue() Value {
	return Value{Type: ValueTypeNoKey, NoValue: true}
}

// MakeGetter creates a PropertyGetter from a map of properties.
func MakeGetter(props map[string]any) PropertyGetter {
	return func(key string) Value {
		v, exists := props[key]
		if !exists {
			return NoKeyValue()
		}

		switch val := v.(type) {
		case string:
			return StringValue(val)
		case float64:
			return NumberValue(val)
		case int:
			return NumberValue(float64(val))
		case int64:
			return NumberValue(float64(val))
		case bool:
			return BoolValue(val)
		case nil:
			return NullValue()
		default:
			return NoKeyValue()
		}
	}
}

// MakeFeatureGetter creates a PropertyGetter that also handles special keys:
// - $type: the geometry type ("Point", "LineString", "Polygon")
// - $id: the feature ID
// - $zoom: the current zoom level
func MakeFeatureGetter(props map[string]any, geomType string, featureID uint64, hasID bool, zoom int) PropertyGetter {
	return func(key string) Value {
		switch key {
		case "$type":
			return StringValue(geomType)
		case "$id":
			if hasID {
				return NumberValue(float64(featureID))
			}
			return NoKeyValue()
		case "$zoom":
			return NumberValue(float64(zoom))
		}

		v, exists := props[key]
		if !exists {
			return NoKeyValue()
		}

		switch val := v.(type) {
		case string:
			return StringValue(val)
		case float64:
			return NumberValue(val)
		case int:
			return NumberValue(float64(val))
		case int64:
			return NumberValue(float64(val))
		case bool:
			return BoolValue(val)
		case nil:
			return NullValue()
		default:
			return NoKeyValue()
		}
	}
}
