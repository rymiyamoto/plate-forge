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

type precision struct {
	// 折れ線と曲線のずれの上限
	tolerance float64
	// これより細い輪は線とみなす
	thin float64
}

func (b *bounds) precision() precision {
	const (
		// 長辺を 170 mm にしても 1e-6 mm に満たず、刷れる図形を消すことはない
		thinRatio = 1e-9
		// 原点から遠い図形では座標の丸め（float64 で 1.1e-16 倍）が上の幅を超える。変換を重ねたぶんの余裕を見る
		rounding = 1e-14
	)
	size := max(b.MaxX-b.MinX, b.MaxY-b.MinY)
	far := max(math.Abs(b.MinX), math.Abs(b.MaxX), math.Abs(b.MinY), math.Abs(b.MaxY))
	return precision{tolerance: size * flatness, thin: max(size*thinRatio, far*rounding)}
}

// すべての点が 1 本の直線に乗る輪か。符号付き面積は 8 の字でも 0 になるので使わない
func (p precision) straight(ring outline.Ring) bool {
	a, b := ring[0], ring[0]
	length := 0.0
	for _, q := range ring {
		if d := math.Hypot(q.X-a.X, q.Y-a.Y); d > length {
			b, length = q, d
		}
	}
	for _, q := range ring {
		if math.Abs((b.X-a.X)*(q.Y-a.Y)-(b.Y-a.Y)*(q.X-a.X)) > p.thin*length {
			return false
		}
	}
	return true
}

// 面積を持たないものは nil
func (s subpath) ring(limits precision, points *budget) (outline.Ring, error) {
	ring := outline.Ring{s.start}
	push := func(p outline.Point) {
		if p != ring[len(ring)-1] {
			ring = append(ring, p)
		}
	}
	from := s.start
	for _, seg := range s.segs {
		n := seg.divisions(from, limits.tolerance)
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
	if limits.straight(ring) {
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
	bend := ratio * max(second(from, s.c1, s.c2), second(s.c1, s.c2, s.end))
	// 等間隔に並ぶ制御点は直線。tolerance も 0 だと 0/0 になる
	if bend == 0 {
		return 1
	}
	n := math.Ceil(math.Sqrt(bend / tolerance))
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
