package mesh

import (
	"cmp"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh/internal/earcut"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 反時計回り
type triangle [3]outline.GridPoint

func (t triangle) doubleArea() int64 {
	return (t[1].X-t[0].X)*(t[2].Y-t[0].Y) - (t[1].Y-t[0].Y)*(t[2].X-t[0].X)
}

// 多角形を三角形に分ける。どの三角形の辺の途中にも多角形の頂点がないので、輪から立てた壁とすき間なくつながる
func triangulate(p outline.Polygon) ([]triangle, error) {
	points := slices.Clone(p.Outer)
	holes := make([]int, 0, len(p.Holes))
	for _, h := range p.Holes {
		holes = append(holes, len(points))
		points = append(points, h...)
	}
	sorted := slices.Clone(points)
	slices.SortFunc(sorted, comparePoints)
	sorted = slices.Compact(sorted)
	var out []triangle
	for _, c := range earcut.Triangulate(points, holes) {
		out = appendSplit(out, triangle{points[c[0]], points[c[1]], points[c[2]]}, sorted)
	}
	if !covers(out, p) {
		return nil, errTriangulate
	}
	return out, nil
}

// from は comparePoints の順で to より前。n は from から to へ進む本数から逆向きの本数を引いたもの
type edge struct {
	from, to outline.GridPoint
	n        int
}

// 三角形の辺から向かい合うものを消すと、多角形の輪がちょうど残るか。反時計回りの三角形でこれが成り立てば
// 抜けも重なりもなく、面積も多角形と一致する（面積だけを比べると、抜けと重なりが同じ大きさのときに見落とす）
func covers(tris []triangle, p outline.Polygon) bool {
	total := len(tris)*len(triangle{}) + len(p.Outer)
	for _, h := range p.Holes {
		total += len(h)
	}
	edges := make([]edge, 0, total)
	add := func(ring []outline.GridPoint, n int) {
		for i, a := range ring {
			b := ring[(i+1)%len(ring)]
			switch comparePoints(a, b) {
			case -1:
				edges = append(edges, edge{from: a, to: b, n: n})
			case 1:
				edges = append(edges, edge{from: b, to: a, n: -n})
			default:
				// 同じ点が続くところに辺はない
			}
		}
	}
	for _, t := range tris {
		add(t[:], 1)
	}
	add(p.Outer, -1)
	for _, h := range p.Holes {
		add(h, -1)
	}
	return cancels(edges)
}

// どの辺も、同じ辺どうしで n を足すと 0 になるか。map で数えると、点が数万のとき TinyGo では GC に何秒もかかる
func cancels(edges []edge) bool {
	slices.SortFunc(edges, func(e, f edge) int {
		return cmp.Or(comparePoints(e.from, f.from), comparePoints(e.to, f.to))
	})
	left := 0
	for i, e := range edges {
		left += e.n
		last := i+1 == len(edges) || e.from != edges[i+1].from || e.to != edges[i+1].to
		if last && left != 0 {
			return false
		}
	}
	return true
}
