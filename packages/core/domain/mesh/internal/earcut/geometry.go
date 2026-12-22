package earcut

// p から q を通って r へ、左に曲がれば負、右に曲がれば正。一直線なら 0
func area(p, q, r *node) float64 {
	return (q.y-p.y)*(r.x-q.x) - (q.x-p.x)*(r.y-q.y)
}

func equals(p, q *node) bool { return p.x == q.x && p.y == q.y }

func isConvex(start *node) bool {
	for p := range start.ring() {
		if area(p.prev, p, p.next) >= 0 {
			return false
		}
	}
	return true
}

// 辺の上も含む
func inTriangle(a, b, c, p *node) bool {
	return (c.x-p.x)*(a.y-p.y) >= (a.x-p.x)*(c.y-p.y) &&
		(a.x-p.x)*(b.y-p.y) >= (b.x-p.x)*(a.y-p.y) &&
		(b.x-p.x)*(c.y-p.y) >= (c.x-p.x)*(b.y-p.y)
}

// 線分 p1-q1 と p2-q2 が 1 点でも共有するか
func touches(p1, q1, p2, q2 *node) bool {
	// 4 点が 1 本の直線にのるときは meetsLine では分からないので、外接矩形でも比べる
	return max(p1.x, q1.x) >= min(p2.x, q2.x) && max(p2.x, q2.x) >= min(p1.x, q1.x) &&
		max(p1.y, q1.y) >= min(p2.y, q2.y) && max(p2.y, q2.y) >= min(p1.y, q1.y) &&
		meetsLine(p1, q1, p2, q2) && meetsLine(p2, q2, p1, q1)
}

// 線分 p-q が、a と b を通る直線に触れるか
func meetsLine(p, q, a, b *node) bool { return area(a, b, p)*area(a, b, q) <= 0 }

func isValidDiagonal(a, b *node) bool {
	return locallyInside(a, b) && locallyInside(b, a) && !intersectsRing(a, b)
}

func intersectsRing(a, b *node) bool {
	for p := range a.ring() {
		q := p.next
		if p.index != a.index && q.index != a.index && p.index != b.index && q.index != b.index &&
			touches(p, q, a, b) {
			return true
		}
	}
	return false
}

// a から見て、b が輪の内側の向きにあるか。隣の辺と同じ向きのものは、つなぐと辺に重なるので数えない
func locallyInside(a, b *node) bool {
	if area(a.prev, a, a.next) < 0 {
		return area(a, b, a.next) > 0 && area(a, a.prev, b) > 0
	}
	return area(a, b, a.prev) < 0 || area(a, a.next, b) < 0
}
