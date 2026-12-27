package trace

import (
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 小さいドット絵か。level と alpha はどちらも同じ絵のもので、透明な所を見ないなら alpha は nil。
// 片方だけを画素どおりにすると、共有する縁がずれるので、まとめて決める
func (img Image) pixelArt(level, alpha []uint8) bool {
	const (
		// 1 マスの画素の数。4 画素あれば、sharpen が角を戻せる
		coarsest = 3
		// 長い辺のマスの数。これより小さい絵の 1 画素は汚れとみなし、大きい 2 値の絵は斜めの縁を滑らかにする
		fewest, most = 8, 48
	)
	long := max(img.Width, img.Height)
	if long > most*coarsest || !twoValued(level) || !twoValued(alpha) {
		return false
	}
	cell := img.cellOf(alpha, img.cellOf(level, gcd(img.Width, img.Height)))
	return cell <= coarsest && long >= fewest*cell && long <= most*cell
}

// 内側の値も外側の値も 1 種類までか
func twoValued(level []uint8) bool {
	kinds := map[bool]uint8{}
	for _, v := range level {
		inside := v >= threshold
		if kind, ok := kinds[inside]; ok && kind != v {
			return false
		}
		kinds[inside] = v
	}
	return true
}

// cell と、値の変わる位置すべての最大公約数
func (img Image) cellOf(level []uint8, cell int) int {
	for i, v := range level {
		x, y := i%img.Width, i/img.Width
		if x > 0 && v != level[i-1] {
			cell = gcd(cell, x)
		}
		if y > 0 && v != level[i-img.Width] {
			cell = gcd(cell, y)
		}
	}
	return cell
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// 画素の境の真ん中を通る点の列から、向きの変わる角だけを取る
func cornersOf(raw []vertex) outline.Ring {
	var ring outline.Ring
	for i, p := range raw {
		q := raw[(i+1)%len(raw)]
		switch {
		case p.out == q.out:
		case p.out.x != 0:
			ring = append(ring, outline.Point{X: p.X, Y: q.Y})
		default:
			ring = append(ring, outline.Point{X: q.X, Y: p.Y})
		}
	}
	return ring
}

// 離れた 1 画素の点しかないか
func onlyDots(rings []outline.Ring) bool {
	return !slices.ContainsFunc(rings, func(r outline.Ring) bool { return math.Abs(area(r)) > dot })
}
