package wasmapi_test

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/wasmapi"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

func TestParseParams(t *testing.T) {
	t.Parallel()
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
		wantErr string
	}{
		{name: "empty object", in: `{}`, want: def},
		{name: "one key", in: `{"widthMm":200}`, want: withWidth(200)},
		{
			name:    "width below min",
			in:      `{"widthMm":0.09999999999999999}`,
			wantErr: "widthMm must be between 0.1 and 1000 mm: 0.09999999999999999",
		},
		{name: "width at min", in: `{"widthMm":0.1}`, want: withWidth(0.1)},
		{name: "width in middle", in: `{"widthMm":500}`, want: withWidth(500)},
		{name: "width at max", in: `{"widthMm":1000}`, want: withWidth(1000)},
		{
			name:    "width above max",
			in:      `{"widthMm":1000.0000000000001}`,
			wantErr: "widthMm must be between 0.1 and 1000 mm: 1000.0000000000001",
		},
		{name: "empty input", in: ``, wantErr: "params must be a JSON object"},
		{name: "unterminated object", in: `{`, wantErr: "invalid JSON at offset 1: expected a string"},
		{name: "null", in: `null`, wantErr: "params must be a JSON object"},
		{name: "unknown key", in: `{"x":1}`, wantErr: `unknown key "x"`},
		{name: "null value", in: `{"widthMm":null}`, wantErr: "widthMm must be a number, got null"},
		{name: "negative height", in: `{"heightMm":-1}`, wantErr: "heightMm must be between 0.1 and 1000 mm: -1"},
		{name: "huge width", in: `{"widthMm":1e39}`, wantErr: "widthMm must be between 0.1 and 1000 mm: 1e+39"},
		{name: "tiny raise", in: `{"raiseMm":1e-300}`, wantErr: "raiseMm must be 0 or between 0.1 and 1000 mm: 1e-300"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := wasmapi.ParseParams(tt.in)
			if tt.wantErr != "" {
				if want := "invalid params: " + tt.wantErr; err == nil || err.Error() != want {
					t.Errorf("ParseParams(%q) error = %v, want %q", tt.in, err, want)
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

func TestAppendSVGWarning(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		warnings []string
		svg      []byte
		want     []string
	}{
		{name: "nil svg", warnings: []string{}, svg: nil, want: []string{}},
		{name: "empty svg", warnings: []string{}, svg: []byte{}, want: []string{}},
		{name: "one byte svg", warnings: []string{}, svg: []byte("<"), want: []string{"svg_not_supported"}},
		{name: "several bytes", warnings: []string{}, svg: []byte("<svg/>"), want: []string{"svg_not_supported"}},
		{
			name:     "after other warnings",
			warnings: []string{params.WarnExceedsBed},
			svg:      []byte("<svg/>"),
			want:     []string{params.WarnExceedsBed, "svg_not_supported"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := wasmapi.AppendSVGWarning(tt.warnings, tt.svg)
			if got == nil || !slices.Equal(got, tt.want) {
				t.Errorf("AppendSVGWarning(%v, %q) = %#v, want %#v", tt.warnings, tt.svg, got, tt.want)
			}
		})
	}
}

func TestFloat32Bytes(t *testing.T) {
	t.Parallel()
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
			t.Parallel()
			b := wasmapi.Float32Bytes(tt.in)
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
	t.Parallel()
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
			f: func() string {
				var m map[string]int
				m["x"] = 1 //nolint:govet,staticcheck // 実行時の panic を起こすため、わざと nil の map に書く
				return ""
			},
			want: "panic: internal error: assignment to entry in nil map",
		},
		// panic(nil) の文言は Go の版で変わる
		{
			name:   "nil",
			f:      func() string { panic(nil) }, //nolint:govet // recover できるかを見るため、わざと panic(nil) する
			want:   "panic: internal error: ",
			prefix: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := wasmapi.Recover(tt.f, onPanic)
			if got != tt.want && (!tt.prefix || !strings.HasPrefix(got, tt.want)) {
				t.Errorf("Recover() = %q, want %q", got, tt.want)
			}
		})
	}
}

// panicnil=1 では recover が nil を返すので、戻り値で判定すると panic(nil) を取りこぼす
func TestRecoverPanicNil(t *testing.T) {
	t.Setenv("GODEBUG", "panicnil=1")
	//nolint:govet // recover できるかを見るため、わざと panic(nil) する
	got := wasmapi.Recover(func() string { panic(nil) }, func(msg string) string { return "panic: " + msg })
	if want := "panic: internal error: <nil>"; got != want {
		t.Errorf("Recover() = %q, want %q", got, want)
	}
}
