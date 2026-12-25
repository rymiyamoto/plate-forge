package outline_test

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func plain(rings ...outline.Ring) outline.Fill {
	return outline.Fill{Rings: rings, Rule: outline.EvenOdd}
}

func cutout(rings ...outline.Ring) outline.Fill {
	return outline.Fill{Rings: rings, Rule: outline.EvenOdd, Cutout: true}
}

// どれも元の座標で面積と残る範囲が分かる。1 を 1 mm にして置く
func TestPlaceCutout(t *testing.T) {
	t.Parallel()
	all, middle := rect(0, 0, 10, 10), rect(2, 2, 8, 8)
	tests := []struct {
		name            string
		fills           []outline.Fill
		clip            *outline.Rect
		width, height   float64
		area            float64
		polygons, holes int
	}{
		{
			name:  "above",
			fills: []outline.Fill{plain(all), cutout(middle)},
			width: 10, height: 10, area: 64, polygons: 1, holes: 1,
		},
		{name: "below", fills: []outline.Fill{cutout(all), plain(middle)}, width: 6, height: 6, area: 36, polygons: 1},
		{
			name:  "between",
			fills: []outline.Fill{plain(all), cutout(middle), plain(rect(4, 4, 6, 6))},
			width: 10, height: 10, area: 64 + 4, polygons: 2, holes: 1,
		},
		{
			name: "ends with a cutout",
			fills: []outline.Fill{
				cutout(rect(-9, -9, 19, 19)), plain(all), cutout(middle), plain(rect(3, 3, 7, 7)), cutout(rect(4, 4, 6, 6)),
			},
			width: 10, height: 10, area: 64 + 16 - 4, polygons: 2, holes: 2,
		},
		{
			name:  "hole of a cutout",
			fills: []outline.Fill{plain(all), cutout(all, middle)},
			width: 6, height: 6, area: 36, polygons: 1,
		},
		{
			name:  "part of the edge",
			fills: []outline.Fill{plain(all), cutout(rect(8, 8, 12, 12))},
			width: 10, height: 10, area: 96, polygons: 1,
		},
		{
			name:  "rest is smaller",
			fills: []outline.Fill{plain(all), cutout(rect(-1, -1, 11, 6))},
			width: 10, height: 4, area: 40, polygons: 1,
		},
		{
			name:  "splits in two",
			fills: []outline.Fill{plain(all), cutout(rect(4, -1, 6, 11))},
			width: 10, height: 10, area: 80, polygons: 2,
		},
		{
			name:  "shares an edge from outside",
			fills: []outline.Fill{plain(all), cutout(rect(10, 0, 20, 10))},
			width: 10, height: 10, area: 100, polygons: 1,
		},
		{
			name:  "shares an edge from inside",
			fills: []outline.Fill{plain(all), cutout(rect(5, 0, 10, 10))},
			width: 5, height: 10, area: 50, polygons: 1,
		},
		{
			name:  "same direction overlap in one run",
			fills: []outline.Fill{plain(all), cutout(rect(1, 1, 5, 5)), cutout(rect(3, 3, 7, 7))},
			width: 10, height: 10, area: 100 - 16 - 16 + 4, polygons: 1, holes: 1,
		},
		{
			name:  "clipped before the cut",
			fills: []outline.Fill{plain(rect(0, 0, 100, 100)), cutout(rect(5, -50, 100, 100))},
			clip:  &outline.Rect{MinX: 0, MinY: 0, MaxX: 10, MaxY: 10},
			width: 5, height: 10, area: 50, polygons: 1,
		},
		{
			name:  "only cutouts",
			fills: []outline.Fill{cutout(all), cutout(middle)},
			width: 10, height: 10, area: 100, polygons: 1,
		},
		{
			name:  "nothing else in the clip",
			fills: []outline.Fill{plain(rect(20, 0, 30, 10)), cutout(all)},
			clip:  &outline.Rect{MinX: 0, MinY: 0, MaxX: 10, MaxY: 10},
			width: 10, height: 10, area: 100, polygons: 1,
		},
		{
			name:  "nothing else with an area",
			fills: []outline.Fill{cutout(all), plain(middle, middle), cutout(middle)},
			width: 10, height: 10, area: 100, polygons: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, err := outline.Place(tt.fills, tt.clip, tt.width, tt.height)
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
			if got, want := doubleArea(region), int64(2*tt.area*perMM*perMM); got != want {
				t.Errorf("double area = %d, want %d", got, want)
			}
			w, h := int64(tt.width*perMM/2), int64(tt.height*perMM/2)
			if got, want := bounds(region), [4]int64{-w, -h, w, h}; got != want {
				t.Errorf("bounds = %v, want %v", got, want)
			}
		})
	}
}

const perMM = outline.GridPerMM

func TestPlaceCutoutCoversAll(t *testing.T) {
	t.Parallel()
	triangle := func(height float64) outline.Ring {
		return outline.Ring{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 10, Y: height}}
	}
	// 斜めの辺を同じ線の上で延ばす。端の座標が割り切れず、格子に丸めると元の辺とずれて細いかけらが残る
	extended := func(height, ratio float64) outline.Ring {
		by, up := 10*ratio, height*ratio
		return outline.Ring{{X: -by, Y: -up}, {X: 10 + by, Y: -up}, {X: 10 + by, Y: height + up}}
	}
	tests := []struct {
		name         string
		below, above outline.Ring
	}{
		{name: "same shape", below: triangle(7), above: triangle(7)},
		{name: "larger", below: triangle(7), above: rect(-1, -1, 11, 11)},
		{name: "low slope on the same line", below: triangle(1), above: extended(1, 1.0/6)},
		{name: "middle slope on the same line", below: triangle(3), above: extended(3, 1.0/12)},
		{name: "high slope on the same line", below: triangle(7), above: extended(7, 1.0/10)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, err := outline.Place([]outline.Fill{plain(tt.below), cutout(tt.above)}, nil, 100, 100)
			if !errors.Is(err, outline.ErrNoArea) {
				t.Errorf("region = %v, err = %v, want ErrNoArea", region, err)
			}
			// 離れたところにかけらが残っても、後に描いた形の大きさは変わらない
			logo := plain(rect(1, 8, 2, 9))
			got, err := outline.Place([]outline.Fill{plain(tt.below), cutout(tt.above), logo}, nil, 100, 100)
			if err != nil {
				t.Fatal(err)
			}
			want := outline.Region{{Outer: []grid{
				{X: -50 * perMM, Y: -50 * perMM}, {X: 50 * perMM, Y: -50 * perMM},
				{X: 50 * perMM, Y: 50 * perMM}, {X: -50 * perMM, Y: 50 * perMM},
			}}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("region = %v, want %v", got, want)
			}
		})
	}
}

func winding(r outline.Ring, p outline.Point) int {
	n := 0
	for i, a := range r {
		b := r[(i+1)%len(r)]
		if (a.Y <= p.Y) == (b.Y <= p.Y) || a.X+(p.Y-a.Y)/(b.Y-a.Y)*(b.X-a.X) <= p.X {
			continue
		}
		if a.Y < b.Y {
			n++
		} else {
			n--
		}
	}
	return n
}

func covers(f outline.Fill, p outline.Point) bool {
	n := 0
	for _, r := range f.Rings {
		n += winding(r, p)
	}
	if f.Rule == outline.EvenOdd {
		return n%2 != 0
	}
	return n != 0
}

// 描く順に点をたどって、いちばん上の塗りが残るものか
func painted(fills []outline.Fill, p outline.Point) bool {
	kept := false
	for _, f := range fills {
		if covers(f, p) {
			kept = !f.Cutout
		}
	}
	return kept
}

func contains(region outline.Region, p outline.Point) bool {
	n := 0
	for _, r := range ringsOf(region) {
		ring := make(outline.Ring, len(r))
		for i, q := range r {
			ring[i] = outline.Point{X: float64(q.X), Y: float64(q.Y)}
		}
		n += winding(ring, p)
	}
	return n != 0
}

// 整数の座標の四角を重ね、マスごとに描く順をたどった結果と、面積も位置もちょうど合うかを見る
func TestPlaceCutoutCells(t *testing.T) {
	t.Parallel()
	const rounds, size = 150, 12
	for _, count := range []int{1, 2, 3, 4, 5, 8, 9, 40} {
		t.Run(fmt.Sprintf("%d fills", count), func(t *testing.T) {
			t.Parallel()
			for seed := range uint64(rounds) {
				//nolint:gosec // 同じ種から同じ形を作り直すためで、秘密の値には使わない
				rng := rand.New(rand.NewPCG(seed, uint64(count)))
				fills := make([]outline.Fill, count)
				for i := range fills {
					fills[i] = outline.Fill{Rule: outline.FillRule(rng.IntN(2)), Cutout: rng.IntN(2) == 0}
					for range 1 + rng.IntN(3) {
						x, y := rng.IntN(size-1), rng.IntN(size-1)
						r := rect(float64(x), float64(y), float64(x+1+rng.IntN(size-x)), float64(y+1+rng.IntN(size-y)))
						if rng.IntN(3) == 0 {
							r = reversed(r)
						}
						fills[i].Rings = append(fills[i].Rings, r)
					}
				}
				checkCells(t, fills, size+1)
				if t.Failed() {
					t.Fatalf("seed %d: %v", seed, fills)
				}
			}
		})
	}
}

func checkCells(t *testing.T, fills []outline.Fill, size int) {
	t.Helper()
	cells := remainingCells(fills, size)
	if len(cells) == 0 {
		if region, err := outline.Place(fills, nil, 1, 1); !errors.Is(err, outline.ErrNoArea) {
			t.Errorf("region = %v, err = %v, want ErrNoArea", region, err)
		}
		return
	}
	lo, hi := outline.Point{X: math.Inf(1), Y: math.Inf(1)}, outline.Point{}
	for c := range cells {
		lo = outline.Point{X: min(lo.X, c.X-0.5), Y: min(lo.Y, c.Y-0.5)}
		hi = outline.Point{X: max(hi.X, c.X+0.5), Y: max(hi.Y, c.Y+0.5)}
	}
	region, err := outline.Place(fills, nil, hi.X-lo.X, hi.Y-lo.Y)
	if err != nil {
		t.Error(err)
		return
	}
	checkSeparate(t, region)
	// 角で接する 2 つは、どちらの角も縦横に 4 目盛り寄る。1 つの角で動く辺は 2 本で、長さは size まで
	const moved = 2 * 2 * 4 * perMM
	want := int64(2 * len(cells) * perMM * perMM)
	if got, loss := doubleArea(region), int64(touchingCorners(cells)*moved*size); got > want || got < want-loss {
		t.Errorf("double area = %d, want %d to %d", got, want-loss, want)
	}
	for c := range cells {
		p := outline.Point{X: (c.X - (lo.X+hi.X)/2) * perMM, Y: (c.Y - (lo.Y+hi.Y)/2) * perMM}
		if !contains(region, p) {
			t.Errorf("cell %v is not in the region", c)
		}
	}
}

// 残るマスが斜めに 2 つだけ並ぶ所の数
func touchingCorners(cells map[outline.Point]bool) int {
	n := 0
	for c := range cells {
		for _, dy := range []float64{-1, 1} {
			if cells[outline.Point{X: c.X + 1, Y: c.Y + dy}] &&
				!cells[outline.Point{X: c.X + 1, Y: c.Y}] && !cells[outline.Point{X: c.X, Y: c.Y + dy}] {
				n++
			}
		}
	}
	return n
}

// 面積のある塗りが切り抜くものしかなければ、それが残る
func remainingCells(fills []outline.Fill, size int) map[outline.Point]bool {
	if slices.ContainsFunc(fills, func(f outline.Fill) bool {
		return !f.Cutout && len(paintedCells([]outline.Fill{f}, size)) > 0
	}) {
		return paintedCells(fills, size)
	}
	kept := slices.Clone(fills)
	for i := range kept {
		kept[i].Cutout = false
	}
	return paintedCells(kept, size)
}

// 塗られて残るマスの真ん中
func paintedCells(fills []outline.Fill, size int) map[outline.Point]bool {
	cells := map[outline.Point]bool{}
	for x := range size {
		for y := range size {
			if p := (outline.Point{X: float64(x) + 0.5, Y: float64(y) + 0.5}); painted(fills, p) {
				cells[p] = true
			}
		}
	}
	return cells
}

// 斜めの辺が格子の途中で交わる形でも、点ごとに描く順をたどった結果と合う
func TestPlaceCutoutPolygons(t *testing.T) {
	t.Parallel()
	const rounds, size = 200, 20
	// 残る範囲が決まるよう、両端の角に最後に描く
	corners := plain(rect(0, 0, 1, 1), rect(size-1, size-1, size, size))
	for seed := range uint64(rounds) {
		//nolint:gosec // 同じ種から同じ形を作り直すためで、秘密の値には使わない
		rng := rand.New(rand.NewPCG(seed, rounds))
		count := 2 + rng.IntN(12)
		fills := make([]outline.Fill, 0, count+1)
		for range count {
			ring := make(outline.Ring, 3+rng.IntN(4))
			for j := range ring {
				ring[j] = outline.Point{X: float64(rng.IntN(size + 1)), Y: float64(rng.IntN(size + 1))}
			}
			fills = append(fills, outline.Fill{
				Rings: []outline.Ring{ring}, Rule: outline.FillRule(rng.IntN(2)), Cutout: rng.IntN(2) == 0,
			})
		}
		fills = append(fills, corners)
		// 別の層の頂点に寄せる種も混ぜる
		tolerance := float64(seed%3) * 0.2 / perMM
		fills[0].Tolerance = tolerance
		region, err := outline.Place(fills, nil, size, size)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		checkSeparate(t, region)
		for range 200 {
			p := outline.Point{X: rng.Float64() * size, Y: rng.Float64() * size}
			// 辺のすぐそばは、格子の丸めと、頂点や接する角を寄せる分でどちらにもなる
			if edgeNear(fills, p, 8.0/perMM+8*tolerance) {
				continue
			}
			placed := outline.Point{X: (p.X - size/2) * perMM, Y: (p.Y - size/2) * perMM}
			if got, want := contains(region, placed), painted(fills, p); got != want {
				t.Fatalf("seed %d: %v in the region = %t, want %t: %v", seed, p, got, want, fills)
			}
		}
	}
}

func edgeNear(fills []outline.Fill, p outline.Point, reach float64) bool {
	for _, f := range fills {
		for _, d := range [...]outline.Point{{X: -reach}, {X: reach}, {Y: -reach}, {Y: reach}} {
			if covers(f, outline.Point{X: p.X + d.X, Y: p.Y + d.Y}) != covers(f, p) {
				return true
			}
		}
	}
	return false
}

// 組にして重ねる途中のどこで決まらなくても、エラーを返す
func TestPlaceCutoutSettles(t *testing.T) {
	t.Parallel()
	// 途中の格子の大きさを変えないよう、線の下の空いたところに置く
	patch := rect(1e8, -2e8, 2e8, -1e8)
	tests := []struct {
		name string
		// 線にのる点のほうを切り抜く塗りにする
		cut   bool
		above []outline.Fill
	}{
		{name: "in one run", above: []outline.Fill{cutout(patch)}},
		{name: "in the last pair", cut: true},
		{name: "in an earlier pair", cut: true, above: []outline.Fill{plain(patch)}},
	}
	for _, tt := range tests {
		for _, steps := range []int{63, 64} {
			t.Run(fmt.Sprintf("%s, %d steps", tt.name, steps), func(t *testing.T) {
				t.Parallel()
				rings := cascade(steps)[0].Rings
				fills := []outline.Fill{plain(rings[0])}
				for _, r := range rings[1:] {
					fills = append(fills, outline.Fill{Rings: []outline.Ring{r}, Cutout: tt.cut})
				}
				region, err := outline.Place(append(fills, tt.above...), nil, 100, 100)
				if settles := steps < 64; (err == nil) != settles || (err != nil && region != nil) {
					t.Errorf("region = %v, err = %v, want an error: %t", region, err, !settles)
				}
				if errors.Is(err, outline.ErrNoArea) {
					t.Error("err is ErrNoArea")
				}
			})
		}
	}
}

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

func TestTrim(t *testing.T) {
	t.Parallel()
	box := func(x0, y0, x1, y1 int64) []grid {
		return []grid{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
	}
	hole := func(ring []grid) []grid {
		slices.Reverse(ring)
		return ring
	}
	// 1 辺 100 の四角の右上から、右へ長さ 1000、太さ width のトゲを出す
	spiked := func(width int64) []grid {
		return []grid{
			{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 100 - width}, {X: 1100, Y: 100 - width}, {X: 1100, Y: 100}, {X: 0, Y: 100},
		}
	}
	// 右上へ 45 度に出て、縦に測って width だけ離れた線の上を戻る
	slanted := func(width int64) []grid {
		return []grid{{}, {X: 1000, Y: 1000}, {X: 500, Y: 500 + width}, {X: -1000, Y: 1000}}
	}
	tests := []struct {
		name       string
		outer      []grid
		holes      [][]grid
		want       []grid
		wantHoles  int
		holePoints int
	}{
		{name: "square", outer: box(0, 0, 100, 100), want: box(0, 0, 100, 100)},
		{name: "four steps wide", outer: box(0, 0, 1000, 4)},
		{name: "five steps wide", outer: box(0, 0, 1000, 5), want: box(0, 0, 1000, 5)},
		{name: "four steps high", outer: box(-4, -1000, 0, 0)},
		{name: "five steps high", outer: box(-5, -1000, 0, 0), want: box(-5, -1000, 0, 0)},
		{
			name: "thin spike", outer: spiked(4),
			want: []grid{{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 96}, {X: 0, Y: 100}},
		},
		{
			name: "thin spike with points on both sides",
			outer: []grid{
				{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 98}, {X: 800, Y: 98}, {X: 1100, Y: 99}, {X: 600, Y: 100}, {X: 0, Y: 100},
			},
			want: []grid{{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 98}, {X: 0, Y: 100}},
		},
		{name: "thick spike", outer: spiked(5), want: spiked(5)},
		{
			name: "thin slanted spike", outer: slanted(4),
			want: []grid{{}, {X: 500, Y: 504}, {X: -1000, Y: 1000}},
		},
		{name: "thick slanted spike", outer: slanted(5), want: slanted(5)},
		{
			name:  "sharp corner",
			outer: []grid{{}, {X: 1000, Y: 0}, {X: 1000, Y: 5}}, want: []grid{{}, {X: 1000, Y: 0}, {X: 1000, Y: 5}},
		},
		// 向きが変わらない頂点は、隣と近くても残す
		{
			name:  "point on a side",
			outer: []grid{{}, {X: 50, Y: 0}, {X: 51, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 100}},
			want:  []grid{{}, {X: 50, Y: 0}, {X: 51, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 100}},
		},
		{
			name: "holes", outer: box(-10, -10, 2000, 2000),
			holes: [][]grid{hole(box(0, 200, 1000, 204)), hole(spiked(4)), hole(box(0, 300, 1000, 305))},
			want:  box(-10, -10, 2000, 2000), wantHoles: 2, holePoints: 4 + 4,
		},
		{name: "hole of a thin shape", outer: box(0, 0, 1000, 4), holes: [][]grid{hole(box(1, 1, 999, 3))}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// 輪がどの頂点から始まっていても同じになる
			for i := range tt.outer {
				got := outline.Trim(outline.Region{{Outer: slices.Concat(tt.outer[i:], tt.outer[:i]), Holes: tt.holes}})
				if tt.want == nil {
					if len(got) > 0 {
						t.Errorf("from %d: region = %v, want none", i, got)
					}
					continue
				}
				if len(got) != 1 || !slices.Equal(fromLowest(got[0].Outer), fromLowest(tt.want)) {
					t.Fatalf("from %d: region = %v, want %v", i, got, tt.want)
				}
				if h := got[0].Holes; len(h) != tt.wantHoles || len(slices.Concat(h...)) != tt.holePoints {
					t.Errorf("from %d: holes = %v, want %d with %d points", i, h, tt.wantHoles, tt.holePoints)
				}
			}
		})
	}
}

// 下の塗りと切り抜く塗りが斜めの辺の線を共有しても、残った形がいっぱいに広がる
func TestPlaceCutoutSharedEdge(t *testing.T) {
	t.Parallel()
	view := &outline.Rect{MinX: 0, MinY: 0, MaxX: 120, MaxY: 120}
	triangle := func(width, height float64) outline.Fill {
		return plain(outline.Ring{{X: 0, Y: 0}, {X: width, Y: 0}, {X: width, Y: height}})
	}
	// 斜めの辺は (x0, y0) から (x1, y1) まで
	under := func(x0, y0, x1, y1 float64) outline.Fill {
		return cutout(outline.Ring{{X: x0, Y: -5}, {X: x1, Y: -5}, {X: x1, Y: y1}, {X: x0, Y: y0}})
	}
	tests := []struct {
		name  string
		fills []outline.Fill
		clip  *outline.Rect
		// 100×100 に置いたときの高さ
		height float64
	}{
		{name: "4 %", fills: []outline.Fill{triangle(100, 4), under(20, 0.8, 110, 4.4)}, clip: view, height: 4},
		{name: "3 %", fills: []outline.Fill{triangle(100, 3), under(70, 2.1, 100, 3)}, clip: view, height: 3},
		{name: "55 %", fills: []outline.Fill{triangle(100, 55), under(80, 44, 100, 55)}, clip: view, height: 55},
		{name: "10 %", fills: []outline.Fill{triangle(10, 1), under(3, 0.3, 13, 1.3)}, height: 10},
		{
			name: "cut twice", height: 4,
			fills: []outline.Fill{triangle(100, 4), under(50, 2, 110, 4.4), triangle(100, 4), under(20, 0.8, 110, 4.4)},
		},
		// 幅 100 のうち 0.02 は、100 mm に置くと 0.02 mm
		{
			name: "fine line", height: 0.02,
			fills: []outline.Fill{plain(rect(0, 0, 100, 0.02)), cutout(rect(40, -1, 60, 1))},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, err := outline.Place(tt.fills, tt.clip, 100, 100)
			if err != nil {
				t.Fatal(err)
			}
			checkSeparate(t, region)
			h := int64(math.Round(tt.height * perMM / 2))
			if got, want := bounds(region), [4]int64{-50 * perMM, -h, 50 * perMM, h}; got != want {
				t.Errorf("bounds = %v, want %v: %v", got, want, region)
			}
		})
	}
}
