package outline_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func curved(f outline.Fill, tolerance float64) outline.Fill {
	f.Tolerance = tolerance
	return f
}

// 1 を 1 mm にして置く。ずれの上限が 0.01 なら、0.05 までの近さにある別の層の頂点に寄せる
func TestPlaceCutoutJoin(t *testing.T) {
	t.Parallel()
	const tolerance = 0.01
	all, logo := rect(0, 0, 100, 100), plain(rect(40, 40, 60, 60))
	const half = 50 * perMM
	whole, bottom := [4]int64{-half, -half, half, half}, [4]int64{-half, -30 * perMM, half, 30 * perMM}
	middle := [4]int64{-10 * perMM, -10 * perMM, 10 * perMM, 10 * perMM}
	// 下の端に高さ rest の帯を残す
	above := func(rest float64) outline.Fill { return cutout(rect(-10, rest, 110, 110)) }
	tests := []struct {
		name     string
		fills    []outline.Fill
		size     float64
		want     [4]int64
		polygons int
	}{
		{
			name:  "within reach of the shape below",
			fills: []outline.Fill{curved(plain(all), tolerance), above(0.0499), logo},
			size:  20, want: middle, polygons: 1,
		},
		{
			name:  "out of reach of the shape below",
			fills: []outline.Fill{curved(plain(all), tolerance), above(0.0501), logo},
			size:  100, want: bottom, polygons: 2,
		},
		// 切り抜く塗りの下の角に寄れば、左右の 2 つに分かれる
		{
			name:  "within reach of the cutout",
			fills: []outline.Fill{plain(rect(-10, -0.049, 110, 100)), curved(cutout(rect(0, 0, 100, 110)), tolerance), logo},
			size:  120, want: [4]int64{-60000, -50025, 60000, 50025}, polygons: 3,
		},
		{
			name:  "out of reach of the cutout",
			fills: []outline.Fill{plain(rect(-10, -0.051, 110, 100)), curved(cutout(rect(0, 0, 100, 110)), tolerance), logo},
			size:  120, want: [4]int64{-60000, -50026, 60000, 50026}, polygons: 2,
		},
		{
			name:  "corners within reach",
			fills: []outline.Fill{plain(all), curved(cutout(rect(0.035, 0.035, 99.965, 99.965)), tolerance), logo},
			size:  20, want: middle, polygons: 1,
		},
		{
			name:  "corners out of reach",
			fills: []outline.Fill{plain(all), curved(cutout(rect(0.051, 0.051, 99.949, 99.949)), tolerance), logo},
			size:  100, want: whole, polygons: 2,
		},
		{
			name:  "tolerance of the second shape in a run",
			fills: []outline.Fill{plain(all), curved(plain(rect(10, 10, 20, 20)), tolerance), above(0.0499), logo},
			size:  20, want: middle, polygons: 1,
		},
		// 三角の左下の角は (0, 0) と (0.04, 0) の両方に近い。(0, 0) に重なれば幅 60・高さ 30
		{
			name: "nearest corner",
			fills: []outline.Fill{
				curved(plain(all, rect(0.04, 0, 1, 1)), tolerance), cutout(rect(0, 0, 100, 100)),
				plain(outline.Ring{{X: 0.005, Y: 0}, {X: 60, Y: 0}, {X: 60, Y: 30}}),
			},
			size: 60, want: [4]int64{-30000, -15000, 30000, 15000}, polygons: 1,
		},
		// 切り抜く塗りの角は下の角に重なって動くので、上の四角の角は元の位置に残り、59.93×29.93 のまま
		{
			name: "corner near a moved one",
			fills: []outline.Fill{
				curved(plain(all), tolerance), cutout(rect(0.035, 0.035, 100, 100)), plain(rect(0.07, 0.07, 60, 30)),
			},
			size: 59.93, want: [4]int64{-29965, -14965, 29965, 14965}, polygons: 1,
		},
		{
			name:  "straight shapes",
			fills: []outline.Fill{plain(all), above(0.01), logo},
			size:  100, want: bottom, polygons: 2,
		},
		{
			name: "thin shapes away from the edges",
			fills: []outline.Fill{
				curved(plain(all), tolerance), curved(cutout(rect(1, 1, 99, 99)), tolerance),
				plain(outline.Ring{{X: 10, Y: 10}, {X: 89, Y: 10}, {X: 90, Y: 10.01}, {X: 11, Y: 10.01}}),
				plain(rect(20, 10.03, 80, 10.04)), plain(rect(20, 20, 20.01, 20.01)),
			},
			size: 100, want: whole, polygons: 4,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, err := outline.Place(tt.fills, nil, tt.size, tt.size)
			if err != nil {
				t.Fatal(err)
			}
			checkClean(t, region)
			if got := bounds(region); got != tt.want || len(region) != tt.polygons {
				t.Errorf("bounds = %v, polygons = %d, want %v and %d", got, len(region), tt.want, tt.polygons)
			}
		})
	}
}

// 円を区切る位置が違っても、何度重ねても、間にかけらを残さない
func TestPlaceCutoutSameCircle(t *testing.T) {
	t.Parallel()
	const radius, tolerance = 50, 0.004
	below := curved(plain(circle(250, radius)), tolerance)
	want := [4]int64{-50 * perMM, -50 * perMM, 50 * perMM, 50 * perMM}
	for _, points := range []int{249, 250, 251, 333, 500} {
		for _, times := range []int{1, 2, 3} {
			t.Run(fmt.Sprintf("%d points, %d times", points, times), func(t *testing.T) {
				t.Parallel()
				white := curved(cutout(circle(points, radius)), tolerance)
				fills := slices.Repeat([]outline.Fill{below, white}, times)
				region, err := outline.Place(append(fills, plain(rect(-5, -5, 5, 5))), nil, 100, 100)
				if err != nil {
					t.Fatal(err)
				}
				if got := bounds(region); got != want || len(region) != 1 {
					t.Errorf("bounds = %v, polygons = %d, want %v and 1", got, len(region), want)
				}
			})
		}
	}
}
