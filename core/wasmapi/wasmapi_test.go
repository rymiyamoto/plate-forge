package wasmapi

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/core/params"
)

func TestParseParams(t *testing.T) {
	def := params.Default()
	withWidth := func(w float64) params.Params {
		p := def
		p.WidthMM = w
		return p
	}
	tests := []struct {
		name    string
		in      string
		want    params.Params
		wantErr bool
	}{
		{name: "empty object", in: `{}`, want: def},
		{name: "one key", in: `{"widthMm":200}`, want: withWidth(200)},
		{name: "width below min", in: `{"widthMm":0.09999999999999999}`, wantErr: true},
		{name: "width at min", in: `{"widthMm":0.1}`, want: withWidth(0.1)},
		{name: "width in middle", in: `{"widthMm":500}`, want: withWidth(500)},
		{name: "width at max", in: `{"widthMm":1000}`, want: withWidth(1000)},
		{name: "width above max", in: `{"widthMm":1000.0000000000001}`, wantErr: true},
		{name: "empty input", in: ``, wantErr: true},
		{name: "unterminated object", in: `{`, wantErr: true},
		{name: "null", in: `null`, wantErr: true},
		{name: "unknown key", in: `{"x":1}`, wantErr: true},
		{name: "null value", in: `{"widthMm":null}`, wantErr: true},
		{name: "negative height", in: `{"heightMm":-1}`, wantErr: true},
		{name: "huge width", in: `{"widthMm":1e39}`, wantErr: true},
		{name: "tiny raise", in: `{"raiseMm":1e-300}`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseParams(tt.in)
			if tt.wantErr {
				if err == nil || !strings.HasPrefix(err.Error(), "invalid params: ") {
					t.Errorf("ParseParams(%q) error = %v, want invalid params", tt.in, err)
				}
				if got != (params.Params{}) {
					t.Errorf("ParseParams(%q) = %+v with error, want zero Params", tt.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseParams(%q) error = %v, want nil", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("ParseParams(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func TestFloat32Bytes(t *testing.T) {
	tests := []struct {
		name string
		in   []float32
	}{
		{name: "nil", in: nil},
		{name: "empty", in: []float32{}},
		{name: "zero", in: []float32{0}},
		{name: "negative zero", in: []float32{float32(math.Copysign(0, -1))}},
		{name: "one", in: []float32{1}},
		{name: "negative", in: []float32{-85}},
		{name: "fraction", in: []float32{2.6}},
		{name: "infinity", in: []float32{float32(math.Inf(1))}},
		{name: "largest", in: []float32{math.MaxFloat32}},
		{name: "smallest subnormal", in: []float32{math.SmallestNonzeroFloat32}},
		{name: "several", in: []float32{0, 1, -85, 2.6}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := Float32Bytes(tt.in)
			if len(b) != len(tt.in)*4 {
				t.Fatalf("len(Float32Bytes(%v)) = %d, want %d", tt.in, len(b), len(tt.in)*4)
			}
			for i, f := range tt.in {
				if got, want := binary.LittleEndian.Uint32(b[i*4:]), math.Float32bits(f); got != want {
					t.Errorf("Float32Bytes(%v)[%d] = %#x, want %#x", tt.in, i, got, want)
				}
			}
		})
	}
}

func TestRecover(t *testing.T) {
	onPanic := func(msg string) string { return "panic: " + msg }
	tests := []struct {
		name   string
		f      func() string
		want   string
		prefix bool
	}{
		{name: "no panic", f: func() string { return "ok" }, want: "ok"},
		{name: "string", f: func() string { panic("boom") }, want: "panic: internal error: boom"},
		{name: "error", f: func() string { panic(errors.New("bad")) }, want: "panic: internal error: bad"},
		{
			name: "runtime error",
			f:    func() string { var m map[string]int; m["x"] = 1; return "" },
			want: "panic: internal error: assignment to entry in nil map",
		},
		// panic(nil) の文言は Go の版で変わる
		{name: "nil", f: func() string { panic(nil) }, want: "panic: internal error: ", prefix: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Recover(tt.f, onPanic)
			if got != tt.want && !(tt.prefix && strings.HasPrefix(got, tt.want)) {
				t.Errorf("Recover() = %q, want %q", got, tt.want)
			}
		})
	}
}

// panicnil=1 では recover が nil を返すので、戻り値で判定すると panic(nil) を取りこぼす
func TestRecoverPanicNil(t *testing.T) {
	t.Setenv("GODEBUG", "panicnil=1")
	got := Recover(func() string { panic(nil) }, func(msg string) string { return "panic: " + msg })
	if want := "panic: internal error: <nil>"; got != want {
		t.Errorf("Recover() = %q, want %q", got, want)
	}
}
