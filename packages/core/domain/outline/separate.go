package outline

import (
	"math"
	"slices"
)

// 角だけで接したまま押し出すと、その縦の辺を 4 枚以上の面が共有し、スライサーが形を直そうとして崩しうる。
// 接する点を通る輪ごとに、角を自分の内側へ寄せて離す。どの点も 1 度だけ通る領域を返し、接していなければ r のまま
func (r Region) separate() (Region, error) {
	// 寄せたことで、近くにあった別の辺に届くことがある
	const maxRounds = 64
	for range maxRounds {
		shared := r.sharedPoints()
		if len(shared) == 0 {
			return r, nil
		}
		var segs []segment
		for ring := range r.rings() {
			segs = appendRing(segs, pullCorners(ring, shared))
		}
		// 寄せて裏返った細かいかけらは、巻き数が 0 以下になるので落ちる
		separated, err := overlay(segs, func(winding int) int { return min(max(winding, 0), 1) })
		if err != nil {
			return nil, err
		}
		r = separated
	}
	return nil, errNotSettled
}

// 2 度以上通る点を、compare の順に返す
func (r Region) sharedPoints() []GridPoint {
	var points []GridPoint
	for ring := range r.rings() {
		points = append(points, ring...)
	}
	slices.SortFunc(points, GridPoint.compare)
	var shared []GridPoint
	for i, p := range points[min(1, len(points)):] {
		if p == points[i] {
			shared = append(shared, p)
		}
	}
	return slices.Compact(shared)
}

func pullCorners(ring, shared []GridPoint) []GridPoint {
	out := slices.Clone(ring)
	for i, p := range ring {
		if _, found := slices.BinarySearchFunc(shared, p, GridPoint.compare); found {
			out[i] = pull(ring[(i+len(ring)-1)%len(ring)], p, ring[(i+1)%len(ring)])
		}
	}
	return out
}

// 角 at を、prev と next への向きの真ん中へ寄せる。内側の角度が 180 度以上のものは 1 点に 1 つしかなく、
// ほかが離れれば足りるので動かさない
func pull(prev, at, next GridPoint) GridPoint {
	// 目盛り。向かい合う 2 つの角の間が、刷り上がりに出ない 0.01 mm ほどになる
	const gap = 5
	a, b := prev.sub(at), next.sub(at)
	cross := float64(b.cross(a))
	if cross <= 0 {
		return at
	}
	lengthA, lengthB := a.length(), b.length()
	// 1 点に集まる細い角どうしが、丸めて同じ点に戻らないよう、幅が 2 目盛りになる所まで寄せる
	distance := max(gap, (lengthA*lengthB+float64(a.dot(b)))/cross)
	// 短い辺を使い切らない。1 目盛りより短いと、丸めて動かないことがある
	const half = 0.5
	distance = max(1, min(distance, lengthA*half, lengthB*half))
	x := float64(a.X)/lengthA + float64(b.X)/lengthB
	y := float64(a.Y)/lengthA + float64(b.Y)/lengthB
	scale := distance / math.Hypot(x, y)
	return GridPoint{X: at.X + int64(math.Round(x*scale)), Y: at.Y + int64(math.Round(y*scale))}
}
