package earcut

import (
	"cmp"
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 頂点の並びを z 順の曲線の上の位置に写し、近くの点だけを調べられるようにする
type curve struct{ minX, minY, scale float64 }

func newCurve(outer []outline.GridPoint) curve {
	low, high := outer[0], outer[0]
	for _, p := range outer {
		low = outline.GridPoint{X: min(low.X, p.X), Y: min(low.Y, p.Y)}
		high = outline.GridPoint{X: max(high.X, p.X), Y: max(high.Y, p.Y)}
	}
	return curve{
		minX: float64(low.X), minY: float64(low.Y),
		// 1 軸 15 ビットに収める
		scale: math.MaxInt16 / float64(max(high.X-low.X, high.Y-low.Y)),
	}
}

func (c curve) link(start *node) {
	var nodes []*node
	for p := range start.ring() {
		p.z = c.at(p.x, p.y)
		nodes = append(nodes, p)
	}
	slices.SortStableFunc(nodes, func(p, q *node) int { return cmp.Compare(p.z, q.z) })
	var prev *node
	for _, p := range nodes {
		p.prevZ, p.nextZ = prev, nil
		if prev != nil {
			prev.nextZ = p
		}
		prev = p
	}
}

// 先に scale を掛けてから整数にする。順が逆だと、ほとんどの点が同じ位置になる
func (c curve) at(x, y float64) int {
	return spread(int((x-c.minX)*c.scale)) | spread(int((y-c.minY)*c.scale))<<1
}

// 下の 15 ビットを 1 つおきに広げる
func spread(v int) int {
	const by8, by4, by2, by1 = 0x00FF00FF, 0x0F0F0F0F, 0x33333333, 0x55555555
	v = (v | v<<8) & by8
	v = (v | v<<4) & by4
	v = (v | v<<2) & by2
	return (v | v<<1) & by1
}
