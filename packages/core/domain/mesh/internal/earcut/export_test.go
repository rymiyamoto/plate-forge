package earcut

import "github.com/rymiyamoto/plate-forge/packages/core/domain/outline"

// 三角形と、調べた点の数
func TriangulateCounting(points []outline.GridPoint, holes []int) ([][3]int, int) {
	c := clipAll(points, holes)
	return c.triangles, c.checked
}

// 三角形の数の上限を limit にして、穴のない輪を切る
func ClipWithLimit(points []outline.GridPoint, limit int) [][3]int {
	c := &clipper{triangles: make([][3]int, 0, limit), curve: newCurve(points)}
	c.clip(newRing(points, 0, len(points)))
	return c.triangles
}

func nodes(points ...outline.GridPoint) []*node {
	out := make([]*node, len(points))
	for i := range points {
		out[i] = newRing(points, i, i+1)
	}
	return out
}

func SegmentsTouch(p1, q1, p2, q2 outline.GridPoint) bool {
	n := nodes(p1, q1, p2, q2)
	return touches(n[0], n[1], n[2], n[3])
}

func TriangleContains(a, b, c, p outline.GridPoint) bool {
	n := nodes(a, b, c, p)
	return inTriangle(n[0], n[1], n[2], n[3])
}

// a・b・c と続く角の外接矩形に p が入るか
func CornerNear(a, b, c, p outline.GridPoint) bool {
	corner := newCorner(newRing([]outline.GridPoint{c, a, b}, 0, 3))
	return corner.near(nodes(p)[0])
}

// 輪が prev・a・next と続く角 a から b を見る
func LooksInside(prev, a, next, b outline.GridPoint) bool {
	corner := newRing([]outline.GridPoint{next, prev, a}, 0, 3)
	return locallyInside(corner, nodes(b)[0])
}

func ringOf(points []outline.GridPoint) *node { return newRing(points, 0, len(points)).next }

func HoleStart(hole []outline.GridPoint) int { return leftmost(ringOf(hole)).index }

// 見つからなければ -1
func BridgeFor(hole outline.GridPoint, outer []outline.GridPoint) int {
	if found := findBridge(nodes(hole)[0], ringOf(outer)); found != nil {
		return found.index
	}
	return -1
}

// 残った点の番号と、1 つでも外したか
func WithoutLinePoints(points []outline.GridPoint) ([]int, bool) {
	kept, removed := filterPoints(ringOf(points))
	var out []int
	for p := range kept.ring() {
		out = append(out, p.index)
	}
	return out, removed
}

func SpreadBits(v int) int { return spread(v) }

func PositionOf(outer []outline.GridPoint, p outline.GridPoint) int {
	return newCurve(outer).at(float64(p.X), float64(p.Y))
}
