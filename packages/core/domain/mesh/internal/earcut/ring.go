package earcut

import (
	"iter"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func newRing(points []outline.GridPoint, start, end int) *node {
	var last *node
	for i := start; i < end; i++ {
		last = insertAfter(last, i, points[i])
	}
	return last
}

func insertAfter(last *node, index int, at outline.GridPoint) *node {
	p := &node{index: index, x: float64(at.X), y: float64(at.Y)}
	if last == nil {
		p.prev, p.next = p, p
		return p
	}
	p.prev, p.next = last, last.next
	last.next.prev = p
	last.next = p
	return p
}

// p 自身の前後は残すので、外したあとも p から輪に戻れる
func (p *node) remove() {
	p.next.prev = p.prev
	p.prev.next = p.next
	if p.prevZ != nil {
		p.prevZ.nextZ = p.nextZ
	}
	if p.nextZ != nil {
		p.nextZ.prevZ = p.prevZ
	}
}

func (p *node) ring() iter.Seq[*node] {
	return func(yield func(*node) bool) {
		for q := p; ; {
			if !yield(q) {
				return
			}
			q = q.next
			if q == p {
				return
			}
		}
	}
}

// 前後と一直線に並ぶ点を、なくなるまで外す。前後と重なる点も、面積が 0 になるので外れる。
// 残った点の 1 つと、1 つでも外したかを返す
func filterPoints(start *node) (*node, bool) {
	removed := false
	p, end := start, start
	for {
		if p != p.next && area(p.prev, p, p.next) == 0 {
			p.remove()
			removed = true
			// 外したことで前の点も一直線になりうるので、戻って見直す
			p = p.prev
			end = p
			continue
		}
		p = p.next
		if p == end {
			return end, removed
		}
	}
}

// a と b を結ぶ。同じ輪なら 2 つに分かれ、外周と穴なら 1 つの輪になる。返すのは b のコピー
func connect(a, b *node) *node {
	a2 := &node{index: a.index, x: a.x, y: a.y}
	b2 := &node{index: b.index, x: b.x, y: b.y}
	an, bp := a.next, b.prev
	a.next, b.prev = b, a
	a2.next, an.prev = an, a2
	b2.next, a2.prev = a2, b2
	bp.next, b2.prev = b2, bp
	return b2
}
