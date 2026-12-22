package earcut_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh/internal/earcut"
)

func TestLeftmost(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// 穴なので時計回り
		hole []grid
		want int
	}{
		{name: "first", hole: ring(0, 0, 4, 4, 4, 0), want: 0},
		{name: "last", hole: ring(4, 4, 4, 0, 0, 0), want: 2},
		{name: "first of two on the left", hole: ring(4, 0, 0, 0, 0, 4, 4, 4), want: 1},
		{name: "last of two on the left", hole: ring(0, 4, 4, 4, 4, 0, 0, 0), want: 0},
		{name: "same height is not the same point", hole: ring(0, 0, 2, 4, 4, 0), want: 0},
		{
			name: "point to the right at the same height also opens to the left",
			hole: ring(0, 0, 1, 6, 8, 6, 8, -2, 3, 0, 7, 4, 2, 4, 1, -1), want: 0,
		},
		// 左端の (0, 4) で 2 つの穴が触れ合う。左が穴の外に開いているのは、その点を通る 2 度のうち片方だけ
		{name: "opens to the left at the first pass", hole: ring(0, 4, 2, 9, 5, 6, 0, 4, 5, 2, 2, 0), want: 0},
		{name: "opens to the left at the second pass", hole: ring(0, 4, 5, 2, 2, 0, 0, 4, 2, 9, 5, 6), want: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := earcut.HoleStart(tt.hole); got != tt.want {
				t.Errorf("leftmost = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFindBridge(t *testing.T) {
	t.Parallel()
	square := ring(-10, -10, 10, -10, 10, 10, -10, 10)
	// 左の辺の端 (-10, -10) か (-10, 10) と穴 (10, 0) を結ぶ線より内側に、先の 2 つある輪。
	// 下からは左のものが、上からは右のものが先に並ぶ
	below := func(x0, y0, x1, y1 int64) []grid {
		return ring(-10, -10, x0-1, -10, x0, y0, x0+1, -10, x1-1, -10, x1, y1, x1+1, -10, 20, -10, 20, 10, -10, 10)
	}
	above := func(x0, y0, x1, y1 int64) []grid {
		return ring(-9, -10, 20, -10, 20, 10, x1+1, 10, x1, y1, x1-1, 10, x0+1, 10, x0, y0, x0-1, 10, -10, 10)
	}
	tests := []struct {
		name  string
		hole  grid
		outer []grid
		want  int
	}{
		{name: "left side", hole: grid{X: 5, Y: 1}, outer: square, want: 0},
		// 左の辺 (-10, 10)-(-10, -10) は、始まる点と終わる点の x が同じ
		{name: "level with the upper end", hole: grid{X: 5, Y: 9}, outer: square, want: 0},
		{name: "right of the outer", hole: grid{X: 20, Y: 0}, outer: square, want: 0},
		{name: "smaller angle wins, near one first", hole: grid{X: 10}, outer: above(-5, 2, 5, 2), want: 7},
		{name: "smaller angle wins, far one first", hole: grid{X: 10}, outer: below(-5, -2, 5, -2), want: 2},
		{name: "smaller angle wins even if near", hole: grid{X: 10}, outer: below(-5, -6, 0, -1), want: 5},
		{name: "nearer of the same angle wins, near one first", hole: grid{X: 10}, outer: above(-5, 3, 0, 2), want: 4},
		{name: "nearer of the same angle wins, far one first", hole: grid{X: 10}, outer: below(-5, -3, 0, -2), want: 5},
		{name: "left of the outer", hole: grid{X: -20, Y: 0}, outer: square, want: -1},
		{name: "above the outer", hole: grid{X: 0, Y: 11}, outer: square, want: -1},
		{name: "below the outer", hole: grid{X: 0, Y: -11}, outer: square, want: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := earcut.BridgeFor(tt.hole, tt.outer); got != tt.want {
				t.Errorf("findBridge = %d, want %d", got, tt.want)
			}
		})
	}
}
