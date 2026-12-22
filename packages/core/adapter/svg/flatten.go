package svg

import (
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 折れ線と曲線のずれの上限を、図形全体の長辺に対する比で表したもの。A1 mini に載る最大の既定の幅 170 mm に
// 広げて 0.01 mm（ノズル 0.4 mm・層 0.2 mm より十分小さい）
const flatness = 0.01 / 170

// flatness と外接矩形から決まる数は 200 に届かない。長辺が 0 に近く割り算があふれたときの歯止め
const maxCurvePoints = 256

type bounds struct {
	outline.Rect

	set bool
}

func (b *bounds) add(p outline.Point) {
	if !b.set {
		b.Rect = outline.Rect{MinX: p.X, MinY: p.Y, MaxX: p.X, MaxY: p.Y}
		b.set = true
		return
	}
	b.MinX, b.MaxX = min(b.MinX, p.X), max(b.MaxX, p.X)
	b.MinY, b.MaxY = min(b.MinY, p.Y), max(b.MaxY, p.Y)
}

func (b *bounds) addSubpath(s subpath) {
	b.add(s.start)
	for _, seg := range s.segs {
		b.add(seg.end)
		if seg.curve {
			b.add(seg.c1)
			b.add(seg.c2)
		}
	}
}

func (b *bounds) tolerance() float64 {
	return max(b.MaxX-b.MinX, b.MaxY-b.MinY) * flatness
}

// 面積を持ちえないもの（違う点が 3 つに満たない）は nil
func (s subpath) ring(tolerance float64, points *budget) (outline.Ring, error) {
	const triangle = 3
	ring := outline.Ring{s.start}
	push := func(p outline.Point) {
		if p != ring[len(ring)-1] {
			ring = append(ring, p)
		}
	}
	from := s.start
	for _, seg := range s.segs {
		n := seg.divisions(from, tolerance)
		if err := points.take(n); err != nil {
			return nil, err
		}
		for i := 1; i < n; i++ {
			push(seg.at(from, float64(i)/float64(n)))
		}
		push(seg.end)
		from = seg.end
	}
	for len(ring) > 1 && ring[len(ring)-1] == ring[0] {
		ring = ring[:len(ring)-1]
	}
	if len(ring) < triangle {
		return nil, nil
	}
	return ring, nil
}

// n 等分した折れ線のずれは、2 階微分の大きさの最大を m として m/(8n²) 以下。3 次ベジェの m は
// 制御点の 2 階差分の大きいほうの 6 倍を超えない
func (s segment) divisions(from outline.Point, tolerance float64) int {
	// 曲線は制御点の凸包から出ない。直線を曲線で書いた書き出しもあり、下の式では点が増える
	flat := func(c outline.Point) bool { return distance(c, from, s.end) <= tolerance }
	if !s.curve || (flat(s.c1) && flat(s.c2)) {
		return 1
	}
	second := func(p, q, r outline.Point) float64 { return math.Hypot(p.X-2*q.X+r.X, p.Y-2*q.Y+r.Y) }
	const ratio = 6.0 / 8
	n := math.Ceil(math.Sqrt(ratio * max(second(from, s.c1, s.c2), second(s.c1, s.c2, s.end)) / tolerance))
	return int(max(1, min(n, maxCurvePoints)))
}

// 線分 ab までの距離
func distance(p, a, b outline.Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	t := 0.0
	if d2 := dx*dx + dy*dy; d2 > 0 {
		t = min(max(((p.X-a.X)*dx+(p.Y-a.Y)*dy)/d2, 0), 1)
	}
	q := lerp(a, b, t)
	return math.Hypot(p.X-q.X, p.Y-q.Y)
}

func (s segment) at(from outline.Point, t float64) outline.Point {
	p, q, r := lerp(from, s.c1, t), lerp(s.c1, s.c2, t), lerp(s.c2, s.end, t)
	return lerp(lerp(p, q, t), lerp(q, r, t), t)
}
