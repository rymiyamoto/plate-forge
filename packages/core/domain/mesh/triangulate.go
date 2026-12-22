package mesh

import (
	"slices"

	"github.com/rclancey/go-earcut"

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
	for _, v := range views() {
		tris, ok := cut(points, holes, v)
		if !ok {
			continue
		}
		var out []triangle
		for _, t := range tris {
			out = appendSplit(out, t, sorted)
		}
		if covers(out, p) {
			return out, nil
		}
	}
	return nil, errTriangulate
}

// x・y に掛ける 2 行 2 列
type view [2][2]int64

func (v view) apply(p outline.GridPoint) outline.GridPoint {
	return outline.GridPoint{X: v[0][0]*p.X + v[0][1]*p.Y, Y: v[1][0]*p.X + v[1][1]*p.Y}
}

// earcut は穴を左端の点で外周につなぐので、穴が点で触れ合うところでは左端の選び方しだいで失敗する。
// 面積と向きの変わらない変換（90 度ずつの回転とせん断）を掛けると、別の点でつながる
func views() []view {
	return []view{
		{{1, 0}, {0, 1}},
		{{0, -1}, {1, 0}},
		{{-1, 0}, {0, -1}},
		{{0, 1}, {-1, 0}},
		{{1, 1}, {0, 1}},
		{{1, 0}, {1, 1}},
	}
}

// 格子の整数のまま渡すので、earcut の中の面積や内外の判定は float64 でも誤差なく決まる
func cut(points []outline.GridPoint, holes []int, v view) ([]triangle, bool) {
	const dim = 2
	flat := make([]float64, 0, len(points)*dim)
	for _, p := range points {
		q := v.apply(p)
		flat = append(flat, float64(q.X), float64(q.Y))
	}
	index, err := earcut.Earcut(flat, holes, dim)
	if err != nil {
		return nil, false
	}
	const corners = len(triangle{})
	tris := make([]triangle, 0, len(index)/corners)
	for c := range slices.Chunk(index, corners) {
		t := triangle{points[c[0]], points[c[1]], points[c[2]]}
		if t.doubleArea() <= 0 {
			return nil, false
		}
		tris = append(tris, t)
	}
	return tris, true
}

// 三角形の辺から向かい合うものを消すと、多角形の輪がちょうど残るか。反時計回りの三角形でこれが成り立てば
// 抜けも重なりもなく、面積も多角形と一致する（面積だけを比べると、抜けと重なりが同じ大きさのときに見落とす）
func covers(tris []triangle, p outline.Polygon) bool {
	type edge struct{ from, to outline.GridPoint }
	left := map[edge]int{}
	add := func(ring []outline.GridPoint, n int) {
		for i, a := range ring {
			b := ring[(i+1)%len(ring)]
			left[edge{from: a, to: b}] += n
			left[edge{from: b, to: a}] -= n
		}
	}
	for _, t := range tris {
		add(t[:], 1)
	}
	add(p.Outer, -1)
	for _, h := range p.Holes {
		add(h, -1)
	}
	for _, n := range left {
		if n != 0 {
			return false
		}
	}
	return true
}
