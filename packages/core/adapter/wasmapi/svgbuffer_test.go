package wasmapi_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/wasmapi"
)

func TestSVGBufferTake(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		first, second int
		// 2 回目も 1 回目と同じ場所を返す
		reused bool
	}{
		{name: "same length", first: 4, second: 4, reused: true},
		{name: "shorter", first: svg.MaxBytes, second: 1, reused: true},
		{name: "up to the next power of two", first: 5, second: 8, reused: true},
		{name: "over the power of two", first: 5, second: 9},
		{name: "over a power of two", first: 8, second: 9},
		{name: "from one byte", first: 1, second: 2},
		{name: "rounded up to the limit", first: svg.MaxBytes/2 + svg.MaxBytes/3, second: svg.MaxBytes, reused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var b wasmapi.SVGBuffer
			first := take(t, &b, tt.first)
			second := take(t, &b, tt.second)
			if got := &first[0] == &second[0]; got != tt.reused {
				t.Errorf("Take(%d) after Take(%d) reused = %t, want %t", tt.second, tt.first, got, tt.reused)
			}
		})
	}
}

// 前の SVG の残りが後ろに見えないよう、長さも容量も n にする
func take(t *testing.T, b *wasmapi.SVGBuffer, n int) []byte {
	t.Helper()
	got, err := b.Take(n)
	if err != nil {
		t.Fatalf("Take(%d) error = %v, want nil", n, err)
	}
	if len(got) != n || cap(got) != n {
		t.Fatalf("Take(%d) has length %d and capacity %d, want %d", n, len(got), cap(got), n)
	}
	return got
}

func TestSVGBufferTakeTooLarge(t *testing.T) {
	t.Parallel()
	var b wasmapi.SVGBuffer
	got, err := b.Take(svg.MaxBytes + 1)
	if want := "invalid svg: svg must be at most 10485760 bytes"; err == nil || err.Error() != want {
		t.Errorf("Take() error = %v, want %q", err, want)
	}
	if got != nil {
		t.Errorf("Take() = %d bytes with error, want nil", len(got))
	}
}
