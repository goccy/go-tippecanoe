package geobuf

import (
	"testing"
)

func TestNewParser(t *testing.T) {
	p := NewParser()

	if p.LayerName != "geobuf" {
		t.Errorf("LayerName = %s, want geobuf", p.LayerName)
	}

	if p.dim != 2 {
		t.Errorf("dim = %d, want 2", p.dim)
	}

	if p.precision != 1e6 {
		t.Errorf("precision = %f, want 1e6", p.precision)
	}
}

func TestParser_ParseEmpty(t *testing.T) {
	p := NewParser()

	features, err := p.Parse([]byte{})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(features) != 0 {
		t.Errorf("Parse() returned %d features, want 0", len(features))
	}
}

func TestPbReader_ReadVarint(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want uint64
	}{
		{
			name: "single byte",
			data: []byte{0x01},
			want: 1,
		},
		{
			name: "single byte max",
			data: []byte{0x7f},
			want: 127,
		},
		{
			name: "two bytes",
			data: []byte{0x80, 0x01},
			want: 128,
		},
		{
			name: "three bytes",
			data: []byte{0xff, 0xff, 0x01},
			want: 32767,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &pbReader{data: tt.data}
			got := r.readVarint()
			if got != tt.want {
				t.Errorf("readVarint() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPbReader_ReadSignedVarint(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want int64
	}{
		{
			name: "zero",
			data: []byte{0x00},
			want: 0,
		},
		{
			name: "positive 1",
			data: []byte{0x02},
			want: 1,
		},
		{
			name: "negative 1",
			data: []byte{0x01},
			want: -1,
		},
		{
			name: "positive 2",
			data: []byte{0x04},
			want: 2,
		},
		{
			name: "negative 2",
			data: []byte{0x03},
			want: -2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &pbReader{data: tt.data}
			got := r.readSignedVarint()
			if got != tt.want {
				t.Errorf("readSignedVarint() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPbReader_ReadTag(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		wantTag  int
		wantWire int
	}{
		{
			name:     "tag 1 varint",
			data:     []byte{0x08}, // (1 << 3) | 0
			wantTag:  1,
			wantWire: 0,
		},
		{
			name:     "tag 2 length-delimited",
			data:     []byte{0x12}, // (2 << 3) | 2
			wantTag:  2,
			wantWire: 2,
		},
		{
			name:     "tag 3 fixed64",
			data:     []byte{0x19}, // (3 << 3) | 1
			wantTag:  3,
			wantWire: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &pbReader{data: tt.data}
			gotTag, gotWire := r.readTag()
			if gotTag != tt.wantTag {
				t.Errorf("readTag() tag = %d, want %d", gotTag, tt.wantTag)
			}
			if gotWire != tt.wantWire {
				t.Errorf("readTag() wireType = %d, want %d", gotWire, tt.wantWire)
			}
		})
	}
}

func TestPbReader_ReadBytes(t *testing.T) {
	// Length-prefixed bytes: length=3, then "abc"
	data := []byte{0x03, 'a', 'b', 'c'}
	r := &pbReader{data: data}

	got := r.readBytes()
	if string(got) != "abc" {
		t.Errorf("readBytes() = %q, want %q", string(got), "abc")
	}
}

func TestPbReader_ReadString(t *testing.T) {
	// Length-prefixed string: length=5, then "hello"
	data := []byte{0x05, 'h', 'e', 'l', 'l', 'o'}
	r := &pbReader{data: data}

	got := r.readString()
	if got != "hello" {
		t.Errorf("readString() = %q, want %q", got, "hello")
	}
}

func TestPbReader_EOF(t *testing.T) {
	r := &pbReader{data: []byte{}}
	if !r.eof() {
		t.Error("eof() = false for empty reader, want true")
	}

	r = &pbReader{data: []byte{0x01}}
	if r.eof() {
		t.Error("eof() = true for non-empty reader, want false")
	}

	r.pos = 1
	if !r.eof() {
		t.Error("eof() = false after reading all data, want true")
	}
}

func TestPbReader_Skip(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		wireType int
		wantPos  int
	}{
		{
			name:     "skip varint",
			data:     []byte{0x80, 0x01}, // 128 as varint
			wireType: 0,
			wantPos:  2,
		},
		{
			name:     "skip 64-bit",
			data:     []byte{0, 0, 0, 0, 0, 0, 0, 0},
			wireType: 1,
			wantPos:  8,
		},
		{
			name:     "skip length-delimited",
			data:     []byte{0x03, 'a', 'b', 'c'},
			wireType: 2,
			wantPos:  4,
		},
		{
			name:     "skip 32-bit",
			data:     []byte{0, 0, 0, 0},
			wireType: 5,
			wantPos:  4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &pbReader{data: tt.data}
			r.skip(tt.wireType)
			if r.pos != tt.wantPos {
				t.Errorf("skip() pos = %d, want %d", r.pos, tt.wantPos)
			}
		})
	}
}

func TestPbReader_ReadFixed64(t *testing.T) {
	// Little-endian 64-bit value: 0x0102030405060708
	data := []byte{0x08, 0x07, 0x06, 0x05, 0x04, 0x03, 0x02, 0x01}
	r := &pbReader{data: data}

	got := r.readFixed64()
	want := uint64(0x0102030405060708)
	if got != want {
		t.Errorf("readFixed64() = %d, want %d", got, want)
	}
}
