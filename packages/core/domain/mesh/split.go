package mesh

import (
	"cmp"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 辺の上に頂点がのっている三角形を、その頂点で分ける。earcut は一直線に並ぶ点を飛ばすので、
// そのままでは隣の三角形や壁と辺が食い違う（T 字接合）。points は comparePoints の順に並んでいること
func appendSplit(out []triangle, t triangle, points []outline.GridPoint) []triangle {
	var sides [3][]outline.GridPoint
	for i := range t {
		sides[i] = pointsOn(t[i], t[(i+1)%len(t)], points)
	}
	for i := range t {
		if len(sides[i]) > 0 {
			next, prev := (i+1)%len(t), (i+len(t)-1)%len(t)
			return appendFans(out, triangle{t[i], t[next], t[prev]}, sides[i], sides[next], sides[prev])
		}
	}
	return append(out, t)
}

// ab には 1 つ以上の点がのっている。ab の点と c を結んで分けると、bc・ca の点は両端の三角形の 1 辺だけに残る
func appendFans(out []triangle, t triangle, ab, bc, ca []outline.GridPoint) []triangle {
	a, b, c := t[0], t[1], t[2]
	first, last := ab[0], ab[len(ab)-1]
	out = appendFan(out, first, c, ca, a)
	for i := 1; i < len(ab); i++ {
		out = append(out, triangle{c, ab[i-1], ab[i]})
	}
	return appendFan(out, last, b, bc, c)
}

// from から to へ並ぶ点を順に apex と結ぶ
func appendFan(
	out []triangle, apex, from outline.GridPoint, between []outline.GridPoint, to outline.GridPoint,
) []triangle {
	for _, p := range between {
		out = append(out, triangle{apex, from, p})
		from = p
	}
	return append(out, triangle{apex, from, to})
}

// a と b の間にのっている点を、a に近い順に返す
func pointsOn(a, b outline.GridPoint, points []outline.GridPoint) []outline.GridPoint {
	lo, hi := a, b
	if comparePoints(a, b) > 0 {
		lo, hi = b, a
	}
	// 線分の上の点は、並びの中でも両端の間にある
	start, _ := slices.BinarySearchFunc(points, lo, comparePoints)
	end, _ := slices.BinarySearchFunc(points, hi, comparePoints)
	var on []outline.GridPoint
	for _, p := range points[start+1 : end] {
		if (triangle{lo, hi, p}).doubleArea() == 0 {
			on = append(on, p)
		}
	}
	if lo != a {
		slices.Reverse(on)
	}
	return on
}

func comparePoints(p, q outline.GridPoint) int {
	return cmp.Or(cmp.Compare(p.X, q.X), cmp.Compare(p.Y, q.Y))
}
