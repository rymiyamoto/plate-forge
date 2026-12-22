package outline

// 矩形の外へ出た部分を矩形の辺の上に寄せる（Sutherland–Hodgman）。辺の上で重なった線は面積を持たず、
// 内側の巻き数は変わらないので、fill-rule を当てる前に切り取れる
func (r Rect) clip(ring Ring) Ring {
	swap := func(p Point) Point { return Point{X: p.Y, Y: p.X} }
	negate := func(p Point) Point { return Point{X: -p.X, Y: -p.Y} }
	flip := func(p Point) Point { return negate(swap(p)) }
	ring = clipLeft(ring, r.MinX)
	ring = mapRing(clipLeft(mapRing(ring, negate), -r.MaxX), negate)
	ring = mapRing(clipLeft(mapRing(ring, swap), r.MinY), swap)
	return mapRing(clipLeft(mapRing(ring, flip), -r.MaxY), flip)
}

func mapRing(ring Ring, f func(Point) Point) Ring {
	out := make(Ring, len(ring))
	for i, p := range ring {
		out[i] = f(p)
	}
	return out
}

// x が minX 以上の側を残す
func clipLeft(ring Ring, minX float64) Ring {
	var out Ring
	for i, b := range ring {
		a := ring[(i+len(ring)-1)%len(ring)]
		if (a.X < minX) != (b.X < minX) {
			out = append(out, Point{X: minX, Y: yAt(a, b, minX)})
		}
		if b.X >= minX {
			out = append(out, b)
		}
	}
	return out
}

// 差が float64 の範囲を超えないよう、半分にしてから引く
func yAt(a, b Point, x float64) float64 {
	const half = 0.5
	t := (x*half - a.X*half) / (b.X*half - a.X*half)
	return a.Y*(1-t) + b.Y*t
}
