package filter

import (
	"testing"
)

func TestParseFilter(t *testing.T) {
	tests := []struct {
		name    string
		json    string
		wantErr bool
	}{
		{"empty object", "{}", false},
		{"simple has", `{"layer": ["has", "name"]}`, false},
		{"comparison", `{"layer": ["==", "type", "city"]}`, false},
		{"all filter", `{"layer": ["all", ["has", "name"], ["==", "type", "city"]]}`, false},
		{"any filter", `{"layer": ["any", ["==", "type", "city"], ["==", "type", "town"]]}`, false},
		{"in filter", `{"layer": ["in", "type", "city", "town", "village"]}`, false},
		{"invalid json", `{"layer": `, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseFilter(tt.json)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseFilter() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestFilter_EvaluateSimple(t *testing.T) {
	tests := []struct {
		name   string
		filter string
		props  map[string]any
		want   bool
	}{
		// has / !has
		{
			name:   "has - exists",
			filter: `["has", "name"]`,
			props:  map[string]any{"name": "Tokyo"},
			want:   true,
		},
		{
			name:   "has - not exists",
			filter: `["has", "name"]`,
			props:  map[string]any{"type": "city"},
			want:   false,
		},
		{
			name:   "!has - not exists",
			filter: `["!has", "name"]`,
			props:  map[string]any{"type": "city"},
			want:   true,
		},
		{
			name:   "!has - exists",
			filter: `["!has", "name"]`,
			props:  map[string]any{"name": "Tokyo"},
			want:   false,
		},

		// == / !=
		{
			name:   "== string match",
			filter: `["==", "type", "city"]`,
			props:  map[string]any{"type": "city"},
			want:   true,
		},
		{
			name:   "== string no match",
			filter: `["==", "type", "city"]`,
			props:  map[string]any{"type": "town"},
			want:   false,
		},
		{
			name:   "!= string match",
			filter: `["!=", "type", "city"]`,
			props:  map[string]any{"type": "town"},
			want:   true,
		},
		{
			name:   "== number match",
			filter: `["==", "population", 1000000]`,
			props:  map[string]any{"population": 1000000.0},
			want:   true,
		},
		{
			name:   "== key not found",
			filter: `["==", "type", "city"]`,
			props:  map[string]any{},
			want:   false,
		},
		{
			name:   "!= key not found",
			filter: `["!=", "type", "city"]`,
			props:  map[string]any{},
			want:   true,
		},

		// > >= < <=
		{
			name:   "> number",
			filter: `[">", "population", 500000]`,
			props:  map[string]any{"population": 1000000.0},
			want:   true,
		},
		{
			name:   ">= number",
			filter: `[">=", "population", 1000000]`,
			props:  map[string]any{"population": 1000000.0},
			want:   true,
		},
		{
			name:   "< number",
			filter: `["<", "population", 500000]`,
			props:  map[string]any{"population": 1000000.0},
			want:   false,
		},
		{
			name:   "<= number",
			filter: `["<=", "population", 1000000]`,
			props:  map[string]any{"population": 1000000.0},
			want:   true,
		},

		// all / any / none
		{
			name:   "all - both true",
			filter: `["all", ["has", "name"], ["==", "type", "city"]]`,
			props:  map[string]any{"name": "Tokyo", "type": "city"},
			want:   true,
		},
		{
			name:   "all - one false",
			filter: `["all", ["has", "name"], ["==", "type", "city"]]`,
			props:  map[string]any{"name": "Tokyo", "type": "town"},
			want:   false,
		},
		{
			name:   "any - one true",
			filter: `["any", ["==", "type", "city"], ["==", "type", "town"]]`,
			props:  map[string]any{"type": "town"},
			want:   true,
		},
		{
			name:   "any - none true",
			filter: `["any", ["==", "type", "city"], ["==", "type", "town"]]`,
			props:  map[string]any{"type": "village"},
			want:   false,
		},
		{
			name:   "none - none true",
			filter: `["none", ["==", "type", "city"], ["==", "type", "town"]]`,
			props:  map[string]any{"type": "village"},
			want:   true,
		},
		{
			name:   "none - one true",
			filter: `["none", ["==", "type", "city"], ["==", "type", "town"]]`,
			props:  map[string]any{"type": "city"},
			want:   false,
		},

		// in / !in
		{
			name:   "in - found",
			filter: `["in", "type", "city", "town", "village"]`,
			props:  map[string]any{"type": "town"},
			want:   true,
		},
		{
			name:   "in - not found",
			filter: `["in", "type", "city", "town", "village"]`,
			props:  map[string]any{"type": "hamlet"},
			want:   false,
		},
		{
			name:   "!in - not found",
			filter: `["!in", "type", "city", "town", "village"]`,
			props:  map[string]any{"type": "hamlet"},
			want:   true,
		},
		{
			name:   "!in - found",
			filter: `["!in", "type", "city", "town", "village"]`,
			props:  map[string]any{"type": "city"},
			want:   false,
		},

		// ! (negation)
		{
			name:   "! negation",
			filter: `["!", ["==", "type", "city"]]`,
			props:  map[string]any{"type": "town"},
			want:   true,
		},

		// boolean/null/number literals
		{
			name:   "true literal",
			filter: `true`,
			props:  map[string]any{},
			want:   true,
		},
		{
			name:   "false literal",
			filter: `false`,
			props:  map[string]any{},
			want:   false,
		},
		{
			name:   "null literal",
			filter: `null`,
			props:  map[string]any{},
			want:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := ParseFilter(tt.filter)
			if err != nil {
				t.Fatalf("ParseFilter() error = %v", err)
			}

			getter := MakeGetter(tt.props)
			got := f.EvaluateSimple(getter)
			if got != tt.want {
				t.Errorf("EvaluateSimple() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFilter_Evaluate(t *testing.T) {
	filter := `{
		"cities": ["==", "type", "city"],
		"*": ["has", "name"]
	}`

	f, err := ParseFilter(filter)
	if err != nil {
		t.Fatalf("ParseFilter() error = %v", err)
	}

	tests := []struct {
		name  string
		layer string
		props map[string]any
		want  bool
	}{
		{
			name:  "cities layer - matches",
			layer: "cities",
			props: map[string]any{"name": "Tokyo", "type": "city"},
			want:  true,
		},
		{
			name:  "cities layer - no match (wrong type)",
			layer: "cities",
			props: map[string]any{"name": "Tokyo", "type": "town"},
			want:  false,
		},
		{
			name:  "cities layer - no match (no name)",
			layer: "cities",
			props: map[string]any{"type": "city"},
			want:  false,
		},
		{
			name:  "other layer - matches wildcard",
			layer: "other",
			props: map[string]any{"name": "Something"},
			want:  true,
		},
		{
			name:  "other layer - no match (no name)",
			layer: "other",
			props: map[string]any{"type": "something"},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getter := MakeGetter(tt.props)
			got := f.Evaluate(getter, tt.layer)
			if got != tt.want {
				t.Errorf("Evaluate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMakeFeatureGetter(t *testing.T) {
	props := map[string]any{
		"name": "Tokyo",
		"type": "city",
	}

	getter := MakeFeatureGetter(props, "Point", 12345, true, 10)

	tests := []struct {
		key      string
		wantType ValueType
		wantVal  any
	}{
		{"$type", ValueTypeString, "Point"},
		{"$id", ValueTypeNumber, 12345.0},
		{"$zoom", ValueTypeNumber, 10.0},
		{"name", ValueTypeString, "Tokyo"},
		{"type", ValueTypeString, "city"},
		{"unknown", ValueTypeNoKey, nil},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			v := getter(tt.key)
			if v.Type != tt.wantType {
				t.Errorf("getter(%q).Type = %v, want %v", tt.key, v.Type, tt.wantType)
			}
			if tt.wantType == ValueTypeString && v.String != tt.wantVal.(string) {
				t.Errorf("getter(%q).String = %v, want %v", tt.key, v.String, tt.wantVal)
			}
			if tt.wantType == ValueTypeNumber && v.Number != tt.wantVal.(float64) {
				t.Errorf("getter(%q).Number = %v, want %v", tt.key, v.Number, tt.wantVal)
			}
		})
	}
}

func TestValueCreators(t *testing.T) {
	sv := StringValue("hello")
	if sv.Type != ValueTypeString || sv.String != "hello" {
		t.Errorf("StringValue failed")
	}

	nv := NumberValue(42.5)
	if nv.Type != ValueTypeNumber || nv.Number != 42.5 {
		t.Errorf("NumberValue failed")
	}

	bv := BoolValue(true)
	if bv.Type != ValueTypeBool || !bv.Bool {
		t.Errorf("BoolValue failed")
	}

	nullv := NullValue()
	if nullv.Type != ValueTypeNull {
		t.Errorf("NullValue failed")
	}

	nokv := NoKeyValue()
	if nokv.Type != ValueTypeNoKey {
		t.Errorf("NoKeyValue failed")
	}
}
