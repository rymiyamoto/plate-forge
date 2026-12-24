package earcut

import (
	"cmp"
	"math"
	"slices"
)

// 穴を左から順に外周へつなぎ、穴のない 1 つの輪にする。先に左の穴をつなぐので、つないだ線が残りの穴を横切らない
func eliminateHoles(holes []*node, outer *node) {
	queue := make([]*node, len(holes))
	for i, h := range holes {
		queue[i] = leftmost(h)
	}
	// zorder.go と同じ並べ替えを使う。SortFunc も使うと WASM が約 5 KB 増える（TinyGo 0.42.0）
	slices.SortStableFunc(queue, func(p, q *node) int { return cmp.Compare(p.x, q.x) })
	for _, h := range queue {
		if bridge := findBridge(h, outer); bridge != nil {
			connect(bridge, h)
		}
	}
}

// 左端の点。穴がその点を 2 度通るときは、左が穴の外に開いているほうを選ぶ。
// もう一方からつなぐと、つないだ線が輪を横切る（本家はこの形で抜けを残す）
func leftmost(start *node) *node {
	found := start
	for p := range start.ring() {
		if p.x < found.x || (equals(p, found) && locallyInside(p, &node{x: p.x - 1, y: p.y})) {
			found = p
		}
	}
	return found
}

// 穴の左端から見える外周の点を探す（David Eberly の方法）。なければ nil
func findBridge(hole, outer *node) *node {
	// 左へ伸ばした線が最初に当たる辺の、左の端を候補にする
	hitX := -math.MaxFloat64
	var found *node
	for p := range outer.ring() {
		q := p.next
		x, ok := crossX(p, q, hole.y)
		if !ok || x > hole.x || x <= hitX {
			continue
		}
		hitX = x
		found = p
		if q.x <= p.x {
			found = q
		}
	}
	if found == nil {
		return nil
	}
	return nearestVisible(hole, outer, found, hitX)
}

// 下へ向かう辺 p-q が高さ y を通るところ。外周は反時計回りなので、右側が内側の辺だけが下へ向かう
func crossX(p, q *node, y float64) (float64, bool) {
	if y > p.y || y < q.y || p.y == q.y {
		return 0, false
	}
	return p.x + (y-p.y)*(q.x-p.x)/(q.y-p.y), true
}

// 穴の点・当たったところ・候補の三角形の中に点があれば、線との角度がいちばん小さい点に替える。
// 同じ角度なら穴に近いほうにする
func nearestVisible(hole, outer, found *node, hitX float64) *node {
	hit := &node{x: hitX, y: hole.y}
	first, last := hit, hole
	if hole.y < found.y {
		first, last = hole, hit
	}
	middle := found
	best := math.MaxFloat64
	for p := range outer.ring() {
		if p.x >= hole.x || !inTriangle(first, middle, last, p) {
			continue
		}
		tangent := math.Abs(hole.y-p.y) / (hole.x - p.x)
		if tangent > best || (tangent == best && p.x <= found.x) {
			continue
		}
		if locallyInside(p, hole) {
			found = p
			best = tangent
		}
	}
	return found
}
