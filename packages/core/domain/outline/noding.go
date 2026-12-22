package outline

import (
	"cmp"
	"errors"
	"slices"
	"sort"
)

var errNotSettled = errors.New("outline does not settle on the grid")

// from は compare で to より前。weight は from から to へ進む本数から逆向きの本数を引いたもの
type segment struct {
	from, to GridPoint
	weight   int
}

func appendRing(segs []segment, ring []GridPoint) []segment {
	for i, p := range ring {
		segs = appendSegment(segs, p, ring[(i+1)%len(ring)], 1)
	}
	return segs
}

func appendSegment(segs []segment, from, to GridPoint, weight int) []segment {
	switch from.compare(to) {
	case -1:
		return append(segs, segment{from: from, to: to, weight: weight})
	case 1:
		return append(segs, segment{from: to, to: from, weight: -weight})
	default:
		return segs
	}
}

// 線分どうしが端点でだけ触れるように、交点と、線分の上にある頂点で分ける。交点は格子に丸めるので、
// 線分も丸めた点を通るように曲げる（snap rounding）。曲げたことで別の頂点を通ることがあるので、
// 分けるところがなくなるまで繰り返す
func node(segs []segment) ([]segment, error) {
	const maxRounds = 64
	segs = mergeSame(segs)
	for range maxRounds {
		split := splitAt(segs, hotPoints(segs))
		if len(split) == len(segs) {
			return segs, nil
		}
		segs = mergeSame(split)
	}
	return nil, errNotSettled
}

// 重なった線分を 1 本にまとめる。向きが打ち消し合ったものは、両側の巻き数が同じなので捨てる
func mergeSame(segs []segment) []segment {
	slices.SortFunc(segs, func(s, t segment) int {
		return cmp.Or(s.from.compare(t.from), s.to.compare(t.to))
	})
	var out []segment
	for i := 0; i < len(segs); {
		s := segs[i]
		for i++; i < len(segs) && segs[i].from == s.from && segs[i].to == s.to; i++ {
			s.weight += segs[i].weight
		}
		if s.weight != 0 {
			out = append(out, s)
		}
	}
	return out
}

// すべての端点と、丸めた交点を、compare の順に重なりなく返す。segs は from の順に並んでいること
func hotPoints(segs []segment) []GridPoint {
	points := make([]GridPoint, 0, len(segs)+len(segs))
	var active []segment
	for _, s := range segs {
		points = append(points, s.from, s.to)
		active = slices.DeleteFunc(active, func(t segment) bool { return t.to.X < s.from.X })
		for _, t := range active {
			if p, ok := crossing(s, t); ok {
				points = append(points, p)
			}
		}
		active = append(active, s)
	}
	slices.SortFunc(points, GridPoint.compare)
	return slices.Compact(points)
}

// 端点で触れるだけのもの、重なるものは数えない（端点はもともと hotPoints に入る）
func crossing(s, t segment) (GridPoint, bool) {
	if max(s.from.Y, s.to.Y) < min(t.from.Y, t.to.Y) || max(t.from.Y, t.to.Y) < min(s.from.Y, s.to.Y) {
		return GridPoint{}, false
	}
	ds, dt := s.to.sub(s.from), t.to.sub(t.from)
	if !opposite(ds.cross(t.from.sub(s.from)), ds.cross(t.to.sub(s.from))) ||
		!opposite(dt.cross(s.from.sub(t.from)), dt.cross(s.to.sub(t.from))) {
		return GridPoint{}, false
	}
	num, den := t.from.sub(s.from).cross(dt), ds.cross(dt)
	return GridPoint{X: s.from.X + scaleRound(ds.X, num, den), Y: s.from.Y + scaleRound(ds.Y, num, den)}, true
}

func opposite(a, b int64) bool { return (a < 0 && b > 0) || (a > 0 && b < 0) }

// v*num/den を、ちょうど半分なら大きいほうへ丸める。num/den は 0 から 1 の間。
// 積は int64 に収まらないので、v を上の桁から 1 ビットずつ見て、筆算で割る
func scaleRound(v, num, den int64) int64 {
	const bits = 32
	size, n, d := max(v, -v), max(num, -num), max(den, -den)
	var q, rest int64
	for bit := bits - 1; bit >= 0; bit-- {
		rest += rest
		if size>>bit&1 == 1 {
			rest += n
		}
		q += q
		for ; rest >= d; rest -= d {
			q++
		}
	}
	if v < 0 {
		if rest > d-rest {
			q++
		}
		return -q
	}
	if rest >= d-rest {
		q++
	}
	return q
}

// points は compare の順に並んでいること
func splitAt(segs []segment, points []GridPoint) []segment {
	out := make([]segment, 0, len(segs))
	var on []GridPoint
	for _, s := range segs {
		on = on[:0]
		first := sort.Search(len(points), func(i int) bool { return points[i].X >= s.from.X })
		for _, p := range points[first:] {
			if p.X > s.to.X {
				break
			}
			if s.passes(p) {
				on = append(on, p)
			}
		}
		d := s.to.sub(s.from)
		slices.SortFunc(on, func(p, q GridPoint) int { return cmp.Compare(p.dot(d), q.dot(d)) })
		// 端点も自分のマスを通るので、on の最初と最後は from と to になる
		for i := 1; i < len(on); i++ {
			out = appendSegment(out, on[i-1], on[i], s.weight)
		}
	}
	return out
}

// p を中心とする 1 辺 1 のマスを通るか。マスは左と下の辺だけを含み、scaleRound の丸めと揃える
// （どの点もちょうど 1 つのマスに入るので、交わる 2 本は必ず同じ点を通る）
func (s segment) passes(p GridPoint) bool {
	minY, maxY := min(s.from.Y, s.to.Y), max(s.from.Y, s.to.Y)
	if p.X < s.from.X || p.X > s.to.X || p.Y < minY || p.Y > maxY {
		return false
	}
	d := s.to.sub(s.from)
	off, reach := d.cross(p.sub(s.from)), d.X+maxY-minY
	// 1 辺の半分までの距離を整数のまま比べるため、2 倍する
	off += off
	if max(off, -off) < reach {
		return true
	}
	// 左下の角だけを通るのは、右下がりの線が p の左下を通るとき
	return off == reach && d.Y < 0
}
