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

// 1 を 1 mm にして置く。ずれの上限が 0.005 なら、0.04 までの近さにある別の層の頂点に寄せる
func TestPlaceCutoutJoin(t *testing.T) {
	t.Parallel()
	const tolerance = 0.005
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
			fills: []outline.Fill{curved(plain(all), tolerance), above(0.0399), logo},
			size:  20, want: middle, polygons: 1,
		},
		{
			name:  "out of reach of the shape below",
			fills: []outline.Fill{curved(plain(all), tolerance), above(0.0401), logo},
			size:  100, want: bottom, polygons: 2,
		},
		// 切り抜く塗りの下の角に寄れば、左右の 2 つに分かれる
		{
			name:  "within reach of the cutout",
			fills: []outline.Fill{plain(rect(-10, -0.039, 110, 100)), curved(cutout(rect(0, 0, 100, 110)), tolerance), logo},
			size:  120, want: [4]int64{-60000, -50020, 60000, 50020}, polygons: 3,
		},
		{
			name:  "out of reach of the cutout",
			fills: []outline.Fill{plain(rect(-10, -0.041, 110, 100)), curved(cutout(rect(0, 0, 100, 110)), tolerance), logo},
			size:  120, want: [4]int64{-60000, -50020, 60000, 50020}, polygons: 2,
		},
		{
			name:  "corners within reach",
			fills: []outline.Fill{plain(all), curved(cutout(rect(0.028, 0.028, 99.972, 99.972)), tolerance), logo},
			size:  20, want: middle, polygons: 1,
		},
		{
			name:  "corners out of reach",
			fills: []outline.Fill{plain(all), curved(cutout(rect(0.041, 0.041, 99.959, 99.959)), tolerance), logo},
			size:  100, want: whole, polygons: 2,
		},
		{
			name:  "tolerance of the second shape in a run",
			fills: []outline.Fill{plain(all), curved(plain(rect(10, 10, 20, 20)), tolerance), above(0.0399), logo},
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
		// 切り抜く塗りの角は下の角に重なって動くので、上の四角の角は元の位置に残り、59.95×29.95 のまま
		{
			name: "corner near a moved one",
			fills: []outline.Fill{
				curved(plain(all), tolerance), cutout(rect(0.025, 0.025, 100, 100)), plain(rect(0.05, 0.05, 60, 30)),
			},
			size: 59.95, want: [4]int64{-29975, -14975, 29975, 14975}, polygons: 1,
		},
		// 左右を逆にして、右の層の頂点ほど先に描く
		{
			name: "corner to the left of a moved one",
			fills: []outline.Fill{
				curved(plain(rect(-100, 0, 0, 100)), tolerance), cutout(rect(-100, 0.025, -0.025, 100)),
				plain(rect(-60, 0.05, -0.05, 30)),
			},
			size: 59.95, want: [4]int64{-29975, -14975, 29975, 14975}, polygons: 1,
		},
		// 下の三角の左の角が上の三角の角に寄ると、幅が縮んで、置いた高さが 60.012 mm になる
		{
			name: "corner below another shape",
			fills: []outline.Fill{
				curved(plain(outline.Ring{{X: 0, Y: 0}, {X: 100, Y: -20}, {X: 100, Y: 40}}), tolerance),
				cutout(rect(60, 0, 70, 1)), plain(outline.Ring{{X: 0.02, Y: 0}, {X: 50, Y: 0}, {X: 50, Y: 1}}),
			},
			size: 100, want: [4]int64{-50000, -30000, 50000, 30000}, polygons: 1,
		},
		{
			name:  "tolerance of the first shape in a run",
			fills: []outline.Fill{curved(plain(all), tolerance), plain(rect(10, 10, 20, 20)), above(0.0399), logo},
			size:  20, want: middle, polygons: 1,
		},
		// 頂点を重ねると左右の順が入れ替わる
		{
			name: "vertices that change order",
			fills: []outline.Fill{
				curved(plain(outline.Ring{{X: 0, Y: 0.01}, {X: 10.06, Y: 0.09}, {X: 0.08, Y: 0.05}}), tolerance),
				cutout(outline.Ring{{X: 10.01, Y: 10.09}, {X: 0.01, Y: 10.11}, {X: 0.08, Y: 0.02}}),
				plain(rect(-1, -1, -0.5, -0.5), rect(20, 20, 21, 21)),
			},
			size: 22, want: [4]int64{-11000, -11000, 11000, 11000}, polygons: 3,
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

// 1 を 2 mm にして置く。寄せる近さは、全体を置いた大きさで 0.08 mm まで
func TestPlaceCutoutJoinLimit(t *testing.T) {
	t.Parallel()
	const tolerance = 0.05
	all := curved(plain(rect(0, 0, 100, 50)), tolerance)
	inner := func(inset float64) outline.Ring { return rect(40+inset, 20+inset, 60-inset, 40-inset) }
	gap := func(width float64) []outline.Fill { return []outline.Fill{all, cutout(inner(0)), plain(inner(width))} }
	line := func(width float64) []outline.Fill {
		return []outline.Fill{all, cutout(inner(0)), plain(inner(1)), cutout(inner(1 + width))}
	}
	tests := []struct {
		name            string
		fills           []outline.Fill
		width, height   float64
		polygons, holes int
	}{
		{name: "gap above the limit, fit to the width", fills: gap(0.0401), width: 200, height: 400, polygons: 2, holes: 1},
		{name: "gap below the limit, fit to the width", fills: gap(0.0399), width: 200, height: 400, polygons: 1},
		{name: "gap above the limit, fit to the height", fills: gap(0.0401), width: 400, height: 100, polygons: 2, holes: 1},
		{name: "gap below the limit, fit to the height", fills: gap(0.0399), width: 400, height: 100, polygons: 1},
		{name: "line above the limit", fills: line(0.0401), width: 200, height: 100, polygons: 2, holes: 2},
		{name: "line below the limit", fills: line(0.0399), width: 200, height: 100, polygons: 1, holes: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, err := outline.Place(tt.fills, nil, tt.width, tt.height)
			if err != nil {
				t.Fatal(err)
			}
			checkClean(t, region)
			if holes := len(ringsOf(region)) - len(region); len(region) != tt.polygons || holes != tt.holes {
				t.Errorf("polygons = %d, holes = %d, want %d and %d", len(region), holes, tt.polygons, tt.holes)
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
