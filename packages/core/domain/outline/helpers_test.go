package outline_test

import (
	"cmp"
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

type grid = outline.GridPoint

func rect(x0, y0, x1, y1 float64) outline.Ring {
	return outline.Ring{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
}

func reversed(r outline.Ring) outline.Ring {
	out := slices.Clone(r)
	slices.Reverse(out)
	return out
}

func circle(n int, radius float64) outline.Ring {
	ring := make(outline.Ring, n)
	for i := range ring {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(n))
		ring[i] = outline.Point{X: radius * cos, Y: radius * sin}
	}
	return ring
}

func scaled(fills []outline.Fill, scale, shift float64) []outline.Fill {
	out := make([]outline.Fill, len(fills))
	for i, f := range fills {
		out[i].Rule = f.Rule
		for _, r := range f.Rings {
			ring := make(outline.Ring, len(r))
			for j, p := range r {
				ring[j] = outline.Point{X: p.X*scale + shift, Y: p.Y*scale + shift}
			}
			out[i].Rings = append(out[i].Rings, ring)
		}
	}
	return out
}

func ringsOf(region outline.Region) [][]grid {
	var rings [][]grid
	for _, p := range region {
		rings = append(append(rings, p.Outer), p.Holes...)
	}
	return rings
}

func doubleArea(region outline.Region) int64 {
	var sum int64
	for _, p := range region {
		sum += p.DoubleArea()
	}
	return sum
}

func bounds(region outline.Region) [4]int64 {
	b := [4]int64{math.MaxInt64, math.MaxInt64, math.MinInt64, math.MinInt64}
	for _, r := range ringsOf(region) {
		for _, p := range r {
			b = [4]int64{min(b[0], p.X), min(b[1], p.Y), max(b[2], p.X), max(b[3], p.Y)}
		}
	}
	return b
}

func turn(a, b, c grid) int {
	return cmp.Compare((b.X-a.X)*(c.Y-a.Y), (b.Y-a.Y)*(c.X-a.X))
}

func within(a, b, p grid) bool {
	return min(a.X, b.X) <= p.X && p.X <= max(a.X, b.X) && min(a.Y, b.Y) <= p.Y && p.Y <= max(a.Y, b.Y)
}

type edge struct{ a, b grid }

func (e edge) crosses(f edge) bool {
	return turn(e.a, e.b, f.a)*turn(e.a, e.b, f.b) < 0 && turn(f.a, f.b, e.a)*turn(f.a, f.b, e.b) < 0
}

func (e edge) passes(p grid) bool {
	return p != e.a && p != e.b && turn(e.a, e.b, p) == 0 && within(e.a, e.b, p)
}

func (e edge) overlaps(f edge) bool {
	return e == f || (e.a == f.b && e.b == f.a) || e.passes(f.a) || e.passes(f.b) || f.passes(e.a) || f.passes(e.b)
}

// 外周は反時計回り、穴は時計回りで、辺どうしは頂点でだけ触れる
func checkClean(t *testing.T, region outline.Region) {
	t.Helper()
	for i, p := range region {
		if (outline.Polygon{Outer: p.Outer}).DoubleArea() <= 0 {
			t.Errorf("polygon %d: outer is not counterclockwise: %v", i, p.Outer)
		}
		if p.DoubleArea() <= 0 {
			t.Errorf("polygon %d: holes do not fit in the outer: %v", i, p)
		}
		for _, h := range p.Holes {
			if (outline.Polygon{Outer: h}).DoubleArea() >= 0 {
				t.Errorf("polygon %d: hole is not clockwise: %v", i, h)
			}
		}
	}
	checkEdges(t, ringsOf(region))
}

func checkEdges(t *testing.T, rings [][]grid) {
	t.Helper()
	var edges []edge
	for _, r := range rings {
		for i, a := range r {
			e := edge{a: a, b: r[(i+1)%len(r)]}
			if e.a == e.b {
				t.Fatalf("edge %v has no length", e)
			}
			for _, f := range edges {
				if e.overlaps(f) || e.crosses(f) {
					t.Fatalf("edges %v and %v meet outside their ends", e, f)
				}
			}
			edges = append(edges, e)
		}
	}
}

type side struct {
	lo, hi  [2]float64
	winding int
}

func (s side) xAt(y float64) float64 {
	return s.lo[0] + (y-s.lo[1])/(s.hi[1]-s.lo[1])*(s.hi[0]-s.lo[0])
}

// 塗られる面積を、実装とは別のやり方（頂点と交点の高さで横に切った帯ごとの台形の和）で求める
func paintedArea(rings [][]grid, rule outline.FillRule) float64 {
	sides, heights := sidesOf(rings)
	var area float64
	for i := 1; i < len(heights); i++ {
		middle := (heights[i-1] + heights[i]) / 2
		var across []side
		for _, s := range sides {
			if s.lo[1] < middle && middle < s.hi[1] {
				across = append(across, s)
			}
		}
		slices.SortFunc(across, func(a, b side) int { return cmp.Compare(a.xAt(middle), b.xAt(middle)) })
		winding := 0
		for k, s := range across {
			if (rule == outline.NonZero && winding != 0) || (rule == outline.EvenOdd && winding%2 != 0) {
				area += (s.xAt(middle) - across[k-1].xAt(middle)) * (heights[i] - heights[i-1])
			}
			winding += s.winding
		}
	}
	return area
}

func sidesOf(rings [][]grid) ([]side, []float64) {
	var sides []side
	var heights []float64
	for _, r := range rings {
		for i, p := range r {
			q := r[(i+1)%len(r)]
			a, b := [2]float64{float64(p.X), float64(p.Y)}, [2]float64{float64(q.X), float64(q.Y)}
			heights = append(heights, a[1])
			if a[1] < b[1] {
				sides = append(sides, side{lo: a, hi: b, winding: 1})
			}
			if a[1] > b[1] {
				sides = append(sides, side{lo: b, hi: a, winding: -1})
			}
		}
	}
	for i, s := range sides {
		for _, u := range sides[:i] {
			if y, ok := s.meets(u); ok {
				heights = append(heights, y)
			}
		}
	}
	slices.Sort(heights)
	return sides, heights
}

func (s side) meets(u side) (float64, bool) {
	dsx, dsy, dux, duy := s.hi[0]-s.lo[0], s.hi[1]-s.lo[1], u.hi[0]-u.lo[0], u.hi[1]-u.lo[1]
	// 平行なら NaN か Inf になり、どの比べ方も外れる
	at := ((u.lo[0]-s.lo[0])*duy - (u.lo[1]-s.lo[1])*dux) / (dsx*duy - dsy*dux)
	y := s.lo[1] + at*dsy
	return y, 0 < at && at < 1 && u.lo[1] < y && y < u.hi[1]
}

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

func masked(fills []outline.Fill, rule outline.FillRule, rings ...outline.Ring) []outline.Fill {
	for i := range fills {
		fills[i].Mask = &outline.Area{Rings: rings, Rule: rule}
	}
	return fills
}

// 2 度以上通る点
func sharedPoints(region outline.Region) []grid {
	passes := map[grid]int{}
	var shared []grid
	for _, r := range ringsOf(region) {
		for _, p := range r {
			passes[p]++
			if passes[p] == 2 {
				shared = append(shared, p)
			}
		}
	}
	return shared
}

func checkSeparate(t *testing.T, region outline.Region) {
	t.Helper()
	checkClean(t, region)
	if shared := sharedPoints(region); len(shared) > 0 {
		t.Errorf("points %v are passed more than once", shared)
	}
}

func plain(rings ...outline.Ring) outline.Fill {
	return outline.Fill{Rings: rings, Rule: outline.EvenOdd}
}

func cutout(rings ...outline.Ring) outline.Fill {
	return outline.Fill{Rings: rings, Rule: outline.EvenOdd, Cutout: true}
}

const perMM = outline.GridPerMM

// 輪の始まりをいちばん小さい点にそろえる
func fromLowest(ring []grid) []grid {
	first := 0
	for i, p := range ring {
		if p.X < ring[first].X || (p.X == ring[first].X && p.Y < ring[first].Y) {
			first = i
		}
	}
	return slices.Concat(ring[first:], ring[:first])
}
