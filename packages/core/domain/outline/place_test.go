package outline_test

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func one(rule outline.FillRule, rings ...outline.Ring) []outline.Fill {
	return []outline.Fill{{Rings: rings, Rule: rule}}
}

type placeCase struct {
	name            string
	fills           []outline.Fill
	clip            *outline.Rect
	size            float64
	area            float64
	polygons, holes int
	// 接する角を寄せて減る面積の割合の上限
	loss float64
}

func checkPlaces(t *testing.T, tests []placeCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, err := outline.Place(tt.fills, tt.clip, 100, 100)
			if err != nil {
				t.Fatal(err)
			}
			checkSeparate(t, region)
			holes := 0
			for _, p := range region {
				holes += len(p.Holes)
			}
			if len(region) != tt.polygons || holes != tt.holes {
				t.Errorf("polygons = %d, holes = %d, want %d and %d: %v", len(region), holes, tt.polygons, tt.holes, region)
			}
			perUnit := 100 * outline.GridPerMM / tt.size
			got := float64(doubleArea(region)) / 2 / (perUnit * perUnit)
			// 丸めのずれは輪郭の長さ × 0.5 目盛りに収まる
			if got > (1+1e-4)*tt.area || got < (1-1e-4-tt.loss)*tt.area {
				t.Errorf("area = %g, want %g", got, tt.area)
			}
		})
	}
}

// どれも元の座標で面積が分かり、外接矩形の長いほうの辺が size。100 mm の正方形に置く
func TestPlace(t *testing.T) {
	t.Parallel()
	// 途中で交わる五芒星。真ん中の五角形は 2 重に巻くので、nonzero だけが塗る
	star := make(outline.Ring, 5)
	for i, p := range circle(5, 10) {
		star[i*3%5] = p
	}
	const inner = 10 / (math.Phi * math.Phi)
	sin36, sin72 := math.Sin(math.Pi/5), math.Sin(2*math.Pi/5)
	starArea, middleArea := 5*10*inner*sin36, 2.5*inner*inner*sin72
	checkPlaces(t, []placeCase{
		{name: "square", fills: one(outline.NonZero, rect(0, 0, 10, 10)), size: 10, area: 100, polygons: 1},
		{name: "clockwise", fills: one(outline.NonZero, reversed(rect(0, 0, 10, 10))), size: 10, area: 100, polygons: 1},
		{name: "wide", fills: one(outline.NonZero, rect(-5, 3, 15, 8)), size: 20, area: 100, polygons: 1},
		{name: "tall", fills: one(outline.EvenOdd, rect(3, -5, 8, 15)), size: 20, area: 100, polygons: 1},
		{
			name:  "hole by evenodd",
			fills: one(outline.EvenOdd, rect(0, 0, 10, 10), rect(2, 2, 8, 8)),
			size:  10, area: 64, polygons: 1, holes: 1,
		},
		{
			name:  "same direction by nonzero",
			fills: one(outline.NonZero, rect(0, 0, 10, 10), rect(2, 2, 8, 8)),
			size:  10, area: 100, polygons: 1,
		},
		{
			name:  "hole by nonzero",
			fills: one(outline.NonZero, rect(0, 0, 10, 10), reversed(rect(2, 2, 8, 8))),
			size:  10, area: 64, polygons: 1, holes: 1,
		},
		{
			name: "islands in holes",
			fills: one(outline.EvenOdd,
				rect(0, 0, 10, 10), rect(1, 1, 9, 9), rect(2, 2, 8, 8), rect(3, 3, 7, 7), rect(4, 4, 6, 6)),
			size: 10, area: 100 - 64 + 36 - 16 + 4, polygons: 3, holes: 2,
		},
		{
			// 上の穴の左端のすぐ下にあるのは外周でなく別の穴
			name:  "hole above a hole",
			fills: one(outline.EvenOdd, rect(0, 0, 10, 10), rect(2, 1, 8, 3), rect(4, 5, 6, 7), rect(4, 8, 6, 9)),
			size:  10, area: 100 - 12 - 4 - 2, polygons: 1, holes: 3,
		},
		{
			// 右の四角の中には、塗られたままの重なりの線が穴の下にある
			name: "overlap below a hole of the second polygon",
			fills: one(outline.NonZero,
				rect(0, 0, 1, 1), rect(4, 0, 10, 10), rect(5, 2, 9, 4), reversed(rect(6, 6, 8, 8))),
			size: 10, area: 1 + 60 - 4, polygons: 2, holes: 1,
		},
		{
			name: "overlapping fills",
			fills: []outline.Fill{
				{Rings: []outline.Ring{rect(0, 0, 6, 6)}},
				{Rings: []outline.Ring{reversed(rect(4, 4, 10, 10))}, Rule: outline.EvenOdd},
			},
			size: 10, area: 36 + 36 - 4, polygons: 1,
		},
		{
			name: "fill covers the hole of another",
			fills: []outline.Fill{
				{Rings: []outline.Ring{rect(0, 0, 10, 10), rect(2, 2, 8, 8)}, Rule: outline.EvenOdd},
				{Rings: []outline.Ring{rect(1, 1, 9, 9)}},
			},
			size: 10, area: 100, polygons: 1,
		},
		{
			name:  "fills share an edge",
			fills: append(one(outline.NonZero, rect(0, 0, 5, 10)), one(outline.NonZero, rect(5, 0, 10, 10))...),
			size:  10, area: 100, polygons: 1,
		},
		{
			name:  "outers touch at a point",
			fills: one(outline.NonZero, rect(0, 0, 5, 5), rect(5, 5, 10, 10)),
			size:  10, area: 50, polygons: 2, loss: 1e-4,
		},
		{
			// 点で触れ合う穴は 1 つの輪にまとまる
			name:  "holes touch at a point",
			fills: one(outline.EvenOdd, rect(0, 0, 10, 10), rect(2, 2, 5, 5), rect(5, 5, 8, 8)),
			size:  10, area: 82, polygons: 1, holes: 1,
		},
		{
			name: "hole touches the outer at a point",
			fills: one(outline.EvenOdd, rect(0, 0, 10, 10),
				outline.Ring{{X: 0, Y: 5}, {X: 4, Y: 3}, {X: 4, Y: 7}}),
			size: 10, area: 92, polygons: 1,
		},
		{
			name:  "zero width spike does not count",
			fills: one(outline.NonZero, append(rect(0, 0, 10, 10), outline.Point{X: 0, Y: 30}, outline.Point{X: 0, Y: 10})),
			size:  10, area: 100, polygons: 1,
		},
		{
			name:  "short rings are ignored",
			fills: one(outline.NonZero, nil, rect(0, 0, 10, 10), outline.Ring{{X: 50, Y: 0}}, outline.Ring{{}, {X: 50, Y: 0}}),
			size:  10, area: 100, polygons: 1,
		},
		{
			name:  "clip cuts each side",
			fills: one(outline.NonZero, rect(-10, -20, 30, 40)),
			clip:  &outline.Rect{MinX: 0, MinY: 1, MaxX: 10, MaxY: 9},
			size:  10, area: 80, polygons: 1,
		},
		{
			name:  "clip cuts a diagonal",
			fills: one(outline.NonZero, outline.Ring{{X: -10, Y: 0}, {X: 10, Y: 0}, {X: 0, Y: 10}}),
			clip:  &outline.Rect{MinX: 0, MinY: 0, MaxX: 10, MaxY: 10},
			size:  10, area: 50, polygons: 1,
		},
		{
			name:  "clip splits a ring",
			fills: one(outline.NonZero, rect(0, 0, 10, 3), rect(0, 7, 10, 10), rect(12, 0, 15, 10), rect(10, 4, 12, 6)),
			clip:  &outline.Rect{MinX: 0, MinY: 0, MaxX: 10, MaxY: 10},
			size:  10, area: 60, polygons: 2,
		},
		{
			name:  "clip larger than the outline",
			fills: one(outline.NonZero, rect(0, 0, 10, 10)),
			clip:  &outline.Rect{MinX: -1e300, MinY: -1e300, MaxX: 1e300, MaxY: 1e300},
			size:  10, area: 100, polygons: 1,
		},
		{
			name:  "clip of the largest coordinates",
			fills: one(outline.NonZero, rect(-math.MaxFloat64, -math.MaxFloat64, math.MaxFloat64, math.MaxFloat64)),
			clip:  &outline.Rect{MinX: 0, MinY: 0, MaxX: 10, MaxY: 10},
			size:  10, area: 100, polygons: 1,
		},
		{
			name:  "nonzero star",
			fills: one(outline.NonZero, star),
			size:  20 * sin72, area: starArea, polygons: 1,
		},
		{
			name:  "evenodd star",
			fills: one(outline.EvenOdd, star),
			size:  20 * sin72, area: starArea - middleArea, polygons: 5, loss: 5e-4,
		},
	})
}

// 座標の差が float64 の範囲を超える辺も、正しいところで切る
func TestPlaceClipLargest(t *testing.T) {
	t.Parallel()
	const m = math.MaxFloat64
	fills := one(outline.NonZero, outline.Ring{{X: -m, Y: -m}, {X: m, Y: -m}, {X: m, Y: m}})
	region, err := outline.Place(fills, &outline.Rect{MinX: 0, MinY: -m, MaxX: m, MaxY: m}, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	checkSeparate(t, region)
	// 50×100 mm に置いた台形で、左上の 4 分の 1 が欠ける
	if got, want := doubleArea(region), int64(2*50_000*100_000*3/4); got != want {
		t.Errorf("double area = %d, want %d", got, want)
	}
}

// どの大きさの座標でも、同じ形は同じところに置く
func TestPlaceScale(t *testing.T) {
	t.Parallel()
	fills := []outline.Fill{
		{Rings: []outline.Ring{circle(64, 1), circle(64, 0.5)}, Rule: outline.EvenOdd},
		{Rings: []outline.Ring{rect(-0.1, -1, 0.1, 1)}},
	}
	want, err := outline.Place(fills, nil, 80, 80)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name         string
		scale, shift float64
	}{
		{name: "within one", scale: 0.5, shift: 0.5},
		{name: "tiny", scale: 1e-300},
		{name: "small and far", scale: 1, shift: 1e6},
		{name: "tens of thousands", scale: 40000, shift: 30000},
		{name: "largest", scale: math.MaxFloat64},
		{name: "largest on one side", scale: math.MaxFloat64 / 4, shift: math.MaxFloat64 / 4 * 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := outline.Place(scaled(fills, tt.scale, tt.shift), nil, 80, 80)
			if err != nil {
				t.Fatal(err)
			}
			checkSeparate(t, got)
			if g, w := float64(doubleArea(got)), float64(doubleArea(want)); math.Abs(g-w) > 1e-5*w {
				t.Errorf("area = %g, want %g", g, w)
			}
			if g, w := bounds(got), bounds(want); g != w {
				t.Errorf("bounds = %v, want %v", g, w)
			}
		})
	}
}

func TestPlaceFit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		ring          outline.Ring
		width, height float64
		want          [4]int64
	}{
		{name: "same shape", ring: rect(0, 0, 2, 1), width: 20, height: 10, want: [4]int64{-10000, -5000, 10000, 5000}},
		{name: "width limits", ring: rect(5, 5, 7, 6), width: 20, height: 30, want: [4]int64{-10000, -5000, 10000, 5000}},
		{name: "height limits", ring: rect(5, 5, 7, 6), width: 30, height: 10, want: [4]int64{-10000, -5000, 10000, 5000}},
		// 中心を格子にのせるので、奇数の目盛りは 1 つ余らせる
		{name: "odd grid", ring: rect(0, 0, 1, 1), width: 0.005, height: 1, want: [4]int64{-2, -2, 2, 2}},
		// 32.3*1000 は 32299.999999999996
		{
			name: "inexact millimeters", ring: rect(0, 0, 1, 1), width: 32.3, height: 50,
			want: [4]int64{-16150, -16150, 16150, 16150},
		},
		{name: "smallest", ring: rect(0, 0, 1, 1), width: 0.002, height: 0.002, want: [4]int64{-1, -1, 1, 1}},
		{
			name: "largest", ring: rect(0, 0, 2, 1), width: 16777, height: 16777,
			want: [4]int64{-8388500, -4194250, 8388500, 4194250},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, err := outline.Place(one(outline.NonZero, tt.ring), nil, tt.width, tt.height)
			if err != nil {
				t.Fatal(err)
			}
			checkSeparate(t, region)
			if got := bounds(region); got != tt.want {
				t.Errorf("bounds = %v, want %v", got, tt.want)
			}
		})
	}
}

// 面積のない輪がどれだけ離れていても、残りの形の細かさは変わらない
func TestPlaceIgnoresFlatRings(t *testing.T) {
	t.Parallel()
	const far = 1e9
	shape := circle(64, 1)
	want, err := outline.Place(one(outline.NonZero, shape), nil, 80, 80)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		ring outline.Ring
		clip *outline.Rect
	}{
		{name: "empty"},
		{name: "one point", ring: outline.Ring{{X: far}}},
		{name: "two points", ring: outline.Ring{{}, {X: far, Y: far}}},
		{name: "same point three times", ring: outline.Ring{{X: far}, {X: far}, {X: far}}},
		{name: "horizontal line", ring: outline.Ring{{Y: 3}, {X: far, Y: 3}, {X: 5, Y: 3}}},
		{name: "vertical line", ring: outline.Ring{{X: 3}, {X: 3, Y: far}, {X: 3, Y: 5}, {X: 3, Y: 7}}},
		{name: "slanted line", ring: outline.Ring{{X: 0.1, Y: 0.3}, {X: far / 10, Y: far / 10 * 3}, {X: 0.7, Y: 2.1}}},
		{name: "largest line", ring: outline.Ring{{X: -math.MaxFloat64}, {X: math.MaxFloat64}, {}}},
		{
			// 切り取りの左の辺にのる線だけが残る
			name: "flattened by the clip",
			ring: outline.Ring{{X: -9, Y: 0}, {X: -8, Y: 0}, {X: -8, Y: far}, {X: -9, Y: far}},
			clip: &outline.Rect{MinX: -8, MinY: -far, MaxX: far, MaxY: far},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := outline.Place(one(outline.NonZero, tt.ring, shape), tt.clip, 80, 80)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("region = %v, want %v", got, want)
			}
		})
	}
}

// 薄くても、置いたときにつぶれない輪は残す
func TestPlaceKeepsThinRings(t *testing.T) {
	t.Parallel()
	const thin = 1e-6
	region, err := outline.Place(one(outline.NonZero, rect(0, 0, 1, thin)), nil, 16777, 16777)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := bounds(region), [4]int64{-8388500, -8, 8388500, 8}; got != want {
		t.Errorf("bounds = %v, want %v", got, want)
	}
}

// 最大の大きさに置いても、途中の格子に丸めたずれは目盛りの 1/32 に収まる
func TestPlaceFineness(t *testing.T) {
	t.Parallel()
	const n, radius, sizeMM = 4000, 8388500, 16777
	disc, huge := circle(n, 1), rect(-1e9, -1e9, 1e9, 1e9)
	tests := []struct {
		name  string
		fills []outline.Fill
	}{
		{"plain", one(outline.NonZero, disc)},
		{"huge mask", masked(one(outline.NonZero, disc), outline.NonZero, huge)},
		{"huge fill", masked(one(outline.NonZero, huge), outline.NonZero, disc)},
		{
			"huge fill after a plain one",
			append(one(outline.NonZero, circle(4, .5)), masked(one(outline.NonZero, huge), outline.NonZero, disc)...),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, err := outline.Place(tt.fills, nil, sizeMM, sizeMM)
			if err != nil {
				t.Fatal(err)
			}
			if len(region) != 1 || len(region[0].Outer) != n {
				t.Fatalf("polygons = %d, want one ring of %d points", len(region), n)
			}
			const step = 2 * math.Pi / n
			for _, p := range region[0].Outer {
				x, y := float64(p.X), float64(p.Y)
				sin, cos := math.Sincos(math.Round(math.Atan2(y, x)/step) * step)
				if off := max(math.Abs(x-radius*cos), math.Abs(y-radius*sin)); off > 0.5+1.0/32 {
					t.Errorf("%v is off by %g", p, off)
				}
			}
		})
	}
}

// 線を 1 回曲げるたびに次の点が線にのるよう並べた形。steps 回曲げ終わるまで決まらない
func cascade(steps int) []outline.Fill {
	// 途中の格子の端と同じ大きさなので、点はどれも丸めずにのる
	const far = 1 << 28
	from, to := grid{X: -far, Y: 0}, grid{X: far, Y: 100_000_007}
	rings := []outline.Ring{{
		{X: float64(from.X), Y: float64(from.Y)}, {X: -far, Y: -far}, {X: far, Y: -far}, {X: float64(to.X), Y: float64(to.Y)},
	}}
	// p が線の上側にあり、1 目盛りの半分までの近さにあるか
	near := func(from, p grid) bool {
		dx, dy := to.X-from.X, to.Y-from.Y
		off := 2 * (dx*(p.Y-from.Y) - dy*(p.X-from.X))
		return off > 0 && off < dx+dy
	}
	before := from
	for x := from.X; len(rings) <= steps; x++ {
		y := from.Y + ((x-from.X)*(to.Y-from.Y))/(to.X-from.X) + 1
		p := grid{X: x, Y: y}
		if x < from.X+10 || !near(from, p) || (from != before && near(before, p)) {
			continue
		}
		fx, fy := float64(p.X), float64(p.Y)
		rings = append(rings, outline.Ring{{X: fx, Y: fy}, {X: fx + 1, Y: fy + 90}, {X: fx - 1, Y: fy + 90}})
		before, from = from, p
	}
	return one(outline.NonZero, rings...)
}

// 決まるまで 64 回までやり直す。最後の 1 回は、もう曲がらないことを確かめるのに使う
func TestPlaceSettles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		steps   int
		settles bool
	}{
		{name: "one step", steps: 1, settles: true},
		{name: "most steps", steps: 63, settles: true},
		{name: "one step too many", steps: 64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, err := outline.Place(cascade(tt.steps), nil, 100, 100)
			if (err == nil) != tt.settles {
				t.Errorf("err = %v, want none: %t", err, tt.settles)
			}
			if errors.Is(err, outline.ErrNoArea) || (err != nil && region != nil) {
				t.Errorf("region = %v, err = %v", region, err)
			}
		})
	}
}

func TestPlaceError(t *testing.T) {
	t.Parallel()
	nan, inf := math.NaN(), math.Inf(1)
	square := one(outline.NonZero, rect(0, 0, 10, 10))
	at := func(x, y float64) []outline.Fill {
		return one(outline.NonZero, rect(0, 0, 10, 10), outline.Ring{{X: 1, Y: 1}, {X: x, Y: y}, {X: 2, Y: 3}})
	}
	tests := []struct {
		name          string
		fills         []outline.Fill
		clip          *outline.Rect
		width, height float64
		noArea        bool
	}{
		{name: "no fills", width: 10, height: 10, noArea: true},
		{name: "no rings", fills: one(outline.NonZero), width: 10, height: 10, noArea: true},
		{name: "one point", fills: one(outline.NonZero, outline.Ring{{X: 1, Y: 1}}), width: 10, height: 10, noArea: true},
		{
			name:  "line",
			fills: one(outline.NonZero, outline.Ring{{X: 0, Y: 0}, {X: 1, Y: 1}, {X: 2, Y: 2}}),
			width: 10, height: 10, noArea: true,
		},
		{
			name:  "evenodd cancels",
			fills: one(outline.EvenOdd, rect(0, 0, 10, 10), rect(0, 0, 10, 10)),
			width: 10, height: 10, noArea: true,
		},
		{
			name:  "opposite windings cancel",
			fills: one(outline.NonZero, rect(0, 0, 10, 10), reversed(rect(0, 0, 10, 10))),
			width: 10, height: 10, noArea: true,
		},
		{
			name: "thinner than the grid", fills: one(outline.NonZero, rect(0, 0, 100000, 1)),
			width: 10, height: 10, noArea: true,
		},
		{
			name: "outside the clip", fills: square, clip: &outline.Rect{MinX: 20, MinY: 0, MaxX: 30, MaxY: 10},
			width: 10, height: 10, noArea: true,
		},
		{
			name: "touches the clip", fills: square, clip: &outline.Rect{MinX: 10, MinY: 0, MaxX: 30, MaxY: 10},
			width: 10, height: 10, noArea: true,
		},
		{name: "empty clip", fills: square, clip: &outline.Rect{}, width: 10, height: 10, noArea: true},
		{
			name: "inverted clip", fills: square, clip: &outline.Rect{MinX: 8, MinY: 0, MaxX: 2, MaxY: 10},
			width: 10, height: 10, noArea: true,
		},
		{name: "NaN x", fills: at(nan, 0), width: 10, height: 10},
		{name: "NaN y", fills: at(0, nan), width: 10, height: 10},
		{name: "infinite x", fills: at(inf, 0), width: 10, height: 10},
		{name: "infinite y", fills: at(0, -inf), width: 10, height: 10},
		{
			name: "NaN mask", fills: masked(slices.Clone(square), outline.NonZero, at(nan, 0)[0].Rings...),
			width: 10, height: 10,
		},
		{
			name: "outside the mask", fills: masked(slices.Clone(square), outline.NonZero, rect(10, 0, 20, 10)),
			width: 10, height: 10, noArea: true,
		},
		{name: "NaN clip min x", fills: square, clip: &outline.Rect{MinX: nan, MaxX: 1, MaxY: 1}, width: 10, height: 10},
		{name: "NaN clip min y", fills: square, clip: &outline.Rect{MinY: nan, MaxX: 1, MaxY: 1}, width: 10, height: 10},
		{name: "infinite clip max x", fills: square, clip: &outline.Rect{MaxX: inf, MaxY: 1}, width: 10, height: 10},
		{name: "infinite clip max y", fills: square, clip: &outline.Rect{MaxX: 1, MaxY: inf}, width: 10, height: 10},
		{name: "zero width", fills: square, height: 10},
		{name: "zero height", fills: square, width: 10},
		{name: "negative width", fills: square, width: -10, height: 10},
		{name: "NaN width", fills: square, width: nan, height: 10},
		{name: "infinite height", fills: square, width: 10, height: inf},
		{name: "one grid step", fills: square, width: 0.001, height: 10},
		{name: "width over the limit", fills: square, width: 16778, height: 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, err := outline.Place(tt.fills, tt.clip, tt.width, tt.height)
			if err == nil {
				t.Fatalf("no error, region = %v", region)
			}
			if got := errors.Is(err, outline.ErrNoArea); got != tt.noArea {
				t.Errorf("err = %v, ErrNoArea = %t, want %t", err, got, tt.noArea)
			}
		})
	}
}

func TestPlaceManyPoints(t *testing.T) {
	t.Parallel()
	const n = 3000
	region, err := outline.Place(one(outline.EvenOdd, circle(n, 50), circle(n, 40)), nil, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(region) != 1 || len(region[0].Outer) != n || len(region[0].Holes) != 1 || len(region[0].Holes[0]) != n {
		t.Fatalf("polygons = %d, want one ring of %d points with one hole of %d", len(region), n, n)
	}
	want := math.Pi * (50*50 - 40*40) * 2 * outline.GridPerMM * outline.GridPerMM
	if got := float64(doubleArea(region)); math.Abs(got-want) > 1e-5*want {
		t.Errorf("double area = %g, want %g", got, want)
	}
}
