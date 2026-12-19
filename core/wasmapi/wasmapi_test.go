package wasmapi

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/core/params"
)

func TestParseParams(t *testing.T) {
	p, err := ParseParams(`{"widthMm":200}`)
	if err != nil {
		t.Fatal(err)
	}
	want := params.Default()
	want.WidthMM = 200
	if p != want {
		t.Errorf("got %+v, want %+v", p, want)
	}

	for _, in := range []string{
		``,
		`{`,
		`null`,
		`{"x":1}`,
		`{"widthMm":null}`,
		`{"heightMm":-1}`,
		`{"widthMm":1e39}`,
		`{"raiseMm":1e-300}`,
	} {
		p, err := ParseParams(in)
		if err == nil || !strings.HasPrefix(err.Error(), "invalid params: ") {
			t.Errorf("%q: err = %v, want invalid params", in, err)
		}
		if p != (params.Params{}) {
			t.Errorf("%q: got %+v with error", in, p)
		}
	}
}

func TestFloat32Bytes(t *testing.T) {
	v := []float32{0, float32(math.Copysign(0, -1)), 1, -85, 2.6, float32(math.Inf(1)), math.MaxFloat32, math.SmallestNonzeroFloat32}
	b := Float32Bytes(v)
	if len(b) != len(v)*4 {
		t.Fatalf("len = %d", len(b))
	}
	for i, f := range v {
		if got := binary.LittleEndian.Uint32(b[i*4:]); got != math.Float32bits(f) {
			t.Errorf("%d: %#x, want %#x", i, got, math.Float32bits(f))
		}
	}
	if len(Float32Bytes(nil)) != 0 {
		t.Error("nil should give no bytes")
	}
}
