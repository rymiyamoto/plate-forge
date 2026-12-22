package earcut_test

import (
	"math"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh/internal/earcut"
)

// 15 ビットに収まるすべての値を、1 ビットずつ広げたものと比べる
func TestSpread(t *testing.T) {
	t.Parallel()
	for v := range math.MaxInt16 + 1 {
		want := 0
		for bit := range 15 {
			want |= v >> bit & 1 << (bit + bit)
		}
		if got := earcut.SpreadBits(v); got != want {
			t.Fatalf("spread(%#x) = %#x, want %#x", v, got, want)
		}
	}
}

func TestPositionOf(t *testing.T) {
	t.Parallel()
	const most = math.MaxInt16
	tests := []struct {
		name  string
		outer []grid
		at    grid
		want  int
	}{
		{name: "lower left", outer: ring(-5, 7, 95, 7, 95, 57, -5, 57), at: grid{X: -5, Y: 7}},
		{name: "lower right", outer: ring(-5, 7, 95, 7, 95, 57, -5, 57), at: grid{X: 95, Y: 7}, want: 0x15555555},
		// 短いほうの辺にも同じ目盛りを使う
		{name: "upper left of a wide one", outer: ring(0, 0, 2*most, 0, 0, most), at: grid{Y: most}, want: 0x0AAAAAAA},
		{name: "lower right of a tall one", outer: ring(0, 0, most, 0, 0, 2*most), at: grid{X: most}, want: 0x05555555},
		{name: "upper right", outer: ring(0, 0, most, 0, most, most), at: grid{X: most, Y: most}, want: 0x3FFFFFFF},
		{name: "x one, y two", outer: ring(0, 0, most, 0, most, most), at: grid{X: 1, Y: 2}, want: 0b1001},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := earcut.PositionOf(tt.outer, tt.at); got != tt.want {
				t.Errorf("position = %#x, want %#x", got, tt.want)
			}
		})
	}
}
