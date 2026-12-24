// 曲線を折れ線にする計算（SVG の図形とフォントの字形で共有する）
package curve

import (
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 折れ線と曲線のずれの上限を、刷る範囲の長辺に対する比で表したもの。A1 mini で刷ったプレートの幅 170 mm に
// 広げて 0.01 mm（ノズル 0.4 mm・層 0.2 mm より十分小さい）
const flatness = 0.01 / 170

// 1 つの入力から作る折れ線の点の数の上限。合成と押し出しまで通すと、TinyGo の WASM のメモリは 6 万点で最大 512 MiB、
// 20 万点では 1〜2 GiB になり、モバイルで落ちうる。時間も 6 万点なら、測った形のほとんどが画面側の期限 10 秒に収まる
const MaxPoints = 60_000

// size は刷る範囲の長辺。極端に小さい図形でも 0 にしない（0 では曲線をいくら分けても届かない）
func Tolerance(size float64) float64 { return max(size*flatness, math.SmallestNonzeroFloat64) }

// 直線か 3 次ベジェ。始点は持たない
type Segment struct {
	C1, C2, End outline.Point
	Curve       bool
}

// 2 次ベジェを 3 次にする。q が制御点
func Quad(from, q, end outline.Point) Segment {
	const third = 2.0 / 3
	return Segment{C1: Lerp(from, q, third), C2: Lerp(end, q, third), End: end, Curve: true}
}

func Lerp(p, q outline.Point, t float64) outline.Point {
	return outline.Point{X: p.X + (q.X-p.X)*t, Y: p.Y + (q.Y-p.Y)*t}
}

// n 等分した折れ線のずれは、2 階微分の大きさの最大を m として m/(8n²) 以下。3 次ベジェの m は
// 制御点の 2 階差分の大きいほうの 6 倍を超えない
func (s Segment) Divisions(from outline.Point, tolerance float64) int {
	// 曲線は制御点の凸包から出ない。直線を曲線で書いた書き出しもあり、下の式では点が増える
	flat := func(c outline.Point) bool { return distance(c, from, s.End) <= tolerance }
	if !s.Curve || (flat(s.C1) && flat(s.C2)) {
		return 1
	}
	second := func(p, q, r outline.Point) float64 { return math.Hypot(p.X-2*q.X+r.X, p.Y-2*q.Y+r.Y) }
	const ratio = 6.0 / 8
	bend := ratio * max(second(from, s.C1, s.C2), second(s.C1, s.C2, s.End))
	// 図形が刷る範囲に収まっていれば 200 に届かない。大きくはみ出す曲線では増えるので、粗くせずに
	// 呼び出し側が MaxPoints でエラーにする
	n := math.Ceil(math.Sqrt(bend / tolerance))
	return int(max(1, min(n, MaxPoints+1)))
}

// 線分 ab までの距離
func distance(p, a, b outline.Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	t := 0.0
	if d2 := dx*dx + dy*dy; d2 > 0 {
		t = min(max(((p.X-a.X)*dx+(p.Y-a.Y)*dy)/d2, 0), 1)
	}
	q := Lerp(a, b, t)
	return math.Hypot(p.X-q.X, p.Y-q.Y)
}

// ring の最後の点から、n 等分した折れ線を足す。前と同じ点は足さない
func (s Segment) AppendTo(ring outline.Ring, n int) outline.Ring {
	from := ring[len(ring)-1]
	for i := 1; i < n; i++ {
		ring = appendDistinct(ring, s.At(from, float64(i)/float64(n)))
	}
	return appendDistinct(ring, s.End)
}

func appendDistinct(ring outline.Ring, p outline.Point) outline.Ring {
	if p == ring[len(ring)-1] {
		return ring
	}
	return append(ring, p)
}

func (s Segment) At(from outline.Point, t float64) outline.Point {
	p, q, r := Lerp(from, s.C1, t), Lerp(s.C1, s.C2, t), Lerp(s.C2, s.End, t)
	return Lerp(Lerp(p, q, t), Lerp(q, r, t), t)
}
