package outline

import (
	"math"
	"slices"
)

// 角だけで接したまま押し出すと、その縦の辺を 4 枚以上の面が共有し、スライサーが形を直そうとして崩しうる。
// 接する点を通る輪ごとに、角を自分の内側へ寄せて離す。どの点も 1 度だけ通る領域を返し、接していなければ r のまま
func (r Region) separate() (Region, error) {
	// 接する点は 1 周ごとに 1/10 ほどに減るので、目盛りほどの細かさで数万点が接する形でも 6 周ほどで終わり、ここまで届かない
	const maxRounds = 16
	return r.separateWithin(maxRounds)
}

func (r Region) separateWithin(rounds int) (Region, error) {
	for {
		shared := r.sharedPoints()
		if len(shared) == 0 {
			return r, nil
		}
		if rounds == 0 {
			return nil, errNotSettled
		}
		rounds--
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
	out := make([]GridPoint, 0, len(ring))
	for i, p := range ring {
		if _, found := slices.BinarySearchFunc(shared, p, GridPoint.compare); found {
			moved, ok := pull(ring[(i+len(ring)-1)%len(ring)], p, ring[(i+1)%len(ring)])
			if !ok {
				continue
			}
			p = moved
		}
		out = append(out, p)
	}
	return out
}

// 角 at を、prev と next への向きの真ん中へ寄せる。離せないほど細ければ、角を外すよう false を返す。
// 内側の角度が 180 度以上のものは 1 点に 1 つしかなく、ほかが離れれば足りるので動かさない
func pull(prev, at, next GridPoint) (GridPoint, bool) {
	// 目盛り。向かい合う 2 つの角の間が、刷り上がりに出ない 0.01 mm ほどになる
	const gap = 5
	a, b := prev.sub(at), next.sub(at)
	cross := float64(b.cross(a))
	if cross <= 0 {
		return at, true
	}
	// 端数がちょうど半分のとき CPU で丸めが割れないよう、積和を 1 度に丸める命令（FMA）になる式と math.Hypot を避ける。
	// 2 乗の和は 2^49 までなので、float64 にしても誤差が出ない
	squareA, squareB := float64(a.dot(a)), float64(b.dot(b))
	product := math.Sqrt(squareA * squareB)
	// 1 点に集まる細い角どうしが、丸めて同じ点に戻らないよう、幅が 2 目盛りになる所まで寄せる
	wide := (product + float64(a.dot(b))) / cross
	// 短い辺を使い切らないよう、辺の半分までにする。ただし、1 目盛りより短いと、丸めて動かないことがある
	const half = 0.5
	limit := max(1, math.Sqrt(min(squareA, squareB))*half)
	if wide > limit {
		// 途中まで寄せてもまた接し、長い辺ほど何周もかかる。外してなくなるのは、幅 0.004 mm までの部分
		return at, false
	}
	distance := min(max(gap, wide), limit)
	lengthA, lengthB := math.Sqrt(squareA), math.Sqrt(squareB)
	x := float64(a.X)/lengthA + float64(b.X)/lengthB
	y := float64(a.Y)/lengthA + float64(b.Y)/lengthB
	scale := distance / math.Sqrt(float64(x*x)+float64(y*y))
	return GridPoint{X: at.X + int64(math.Round(x*scale)), Y: at.Y + int64(math.Round(y*scale))}, true
}
