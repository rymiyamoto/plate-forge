package outline_test

import (
	"math"
	"math/rand/v2"
	"reflect"
	"strconv"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func TestOverlaySnap(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		rings [][]grid
		want  outline.Region
	}{
		{
			// (0.5, 0.5) で交わる。半分は大きいほうへ丸める
			name:  "crossing rounds up",
			rings: [][]grid{{{X: 0, Y: 0}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 1}}},
			want:  outline.Region{{Outer: []grid{{X: 0, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}}},
		},
		{
			// 頂点 (2, 1) は辺 (0, 0)-(5, 2) から半目盛りより近いので、辺のほうを曲げて重ねる
			name: "edge bends to a near vertex",
			rings: [][]grid{
				{{X: 0, Y: 0}, {X: 5, Y: 2}, {X: 5, Y: 9}, {X: 0, Y: 9}},
				{{X: 2, Y: 1}, {X: 2, Y: -5}, {X: 3, Y: -5}},
			},
			want: outline.Region{
				{Outer: []grid{{X: 0, Y: 0}, {X: 2, Y: 1}, {X: 5, Y: 2}, {X: 5, Y: 9}, {X: 0, Y: 9}}},
				{Outer: []grid{{X: 2, Y: -5}, {X: 3, Y: -5}, {X: 2, Y: 1}}},
			},
		},
		{
			// (1, 2) のマスは右下の角だけが辺 (0, 0)-(3, 3) に触れる。角は左下しか含まないので曲げない
			name:  "corner on a rising edge",
			rings: [][]grid{{{X: 0, Y: 0}, {X: 3, Y: 3}, {X: 1, Y: 2}}},
			want:  outline.Region{{Outer: []grid{{X: 0, Y: 0}, {X: 3, Y: 3}, {X: 1, Y: 2}}}},
		},
		{
			name:  "upper right corner on a falling edge",
			rings: [][]grid{{{X: 0, Y: 3}, {X: 1, Y: 1}, {X: 3, Y: 0}}},
			want:  outline.Region{{Outer: []grid{{X: 0, Y: 3}, {X: 1, Y: 1}, {X: 3, Y: 0}}}},
		},
		{
			name:  "lower left corner on a falling edge",
			rings: [][]grid{{{X: 0, Y: 3}, {X: 3, Y: 0}, {X: 2, Y: 2}}},
		},
		{
			name:  "sliver collapses",
			rings: [][]grid{{{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 50, Y: 0}}, {{X: 0, Y: 5}, {X: 9, Y: 5}}},
		},
		{name: "nothing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := outline.OverlayRings(tt.rings, outline.NonZero)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("region = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRoundScaled(t *testing.T) {
	t.Parallel()
	const big, huge = int64(1) << 29, int64(1) << 59
	tests := []struct{ v, num, den, want int64 }{
		{v: 10, num: 1, den: 4, want: 3},
		{v: -10, num: 1, den: 4, want: -2},
		{v: 10, num: 24, den: 100, want: 2},
		{v: 10, num: 26, den: 100, want: 3},
		{v: -10, num: 24, den: 100, want: -2},
		{v: -10, num: 26, den: 100, want: -3},
		{v: 10, num: -26, den: -100, want: 3},
		{v: 0, num: 1, den: 2, want: 0},
		{v: 7, num: 99, den: 100, want: 7},
		{v: big, num: huge - 1, den: huge, want: big},
		{v: -big, num: huge / 2, den: huge, want: -big / 2},
		{v: big - 1, num: huge / 3, den: huge, want: (big - 1) / 3},
	}
	for _, tt := range tests {
		if got := outline.RoundScaled(tt.v, tt.num, tt.den); got != tt.want {
			t.Errorf("RoundScaled(%d, %d, %d) = %d, want %d", tt.v, tt.num, tt.den, got, tt.want)
		}
	}
}

// 粗い格子では点や辺が重なる形が、細かい格子では途中で交わる形が多く出る
func TestOverlayRandom(t *testing.T) {
	t.Parallel()
	const rounds = 400
	for _, size := range []int64{3, 8, 30, 1000, 1 << 20, 1 << 28} {
		t.Run(strconv.FormatInt(size, 10), func(t *testing.T) {
			t.Parallel()
			for seed := range uint64(rounds) {
				//nolint:gosec // 同じシードから同じ形を作り直すためで、秘密の値には使わない
				rng := rand.New(rand.NewPCG(seed, uint64(size)))
				rings := make([][]grid, 1+rng.IntN(4))
				for i := range rings {
					for range 3 + rng.IntN(7) {
						rings[i] = append(rings[i], grid{X: rng.Int64N(2*size+1) - size, Y: rng.Int64N(2*size+1) - size})
					}
				}
				rule := outline.FillRule(seed % 2)
				region, err := outline.OverlayRings(rings, rule)
				if err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
				checkClean(t, region)
				got, want := float64(doubleArea(region))/2, paintedArea(rings, rule)
				// 丸めで動く面積は、線の長さの和 × 0.5 目盛りより十分小さい
				if math.Abs(got-want) > 8*float64(size)+1e-9*want {
					t.Errorf("seed %d: area = %g, want %g: %v", seed, got, want, rings)
				}
				if t.Failed() {
					t.Fatalf("seed %d: %v", seed, rings)
				}
			}
		})
	}
}
