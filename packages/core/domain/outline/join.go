package outline

import (
	"cmp"
	"math"
	"slices"
)

// 同じ曲線でも、区切る位置が違うと折れ線どうしがずれ、間に細いかけらが残る。残すと、その先まで収めるために
// ほかの形が縮むので、近くにある別の層の頂点を通るように曲げて、同じ折れ線にする。
// 同じ層の中の細い形をつぶさないよう、同じ層の頂点には寄せない
//
// reach は、大きさが size の図形の辺を寄せる近さ。大きさの違う図形どうしは広いほうで、どれも widest までにする
func join(layers []layer, widest float64, reach func(size GridPoint) float64) []layer {
	ends := endsOf(layers, reach)
	moveNear(ends, widest)
	moved := make([]layer, len(layers))
	for i, l := range layers {
		moved[i] = l.each(func(p part) []segment { return move(p.segs, ends, i, reach(p.box.size())) })
	}
	for i := range ends {
		ends[i].at = ends[i].to
	}
	slices.SortFunc(ends, end.compare)
	for i, l := range moved {
		moved[i] = l.each(func(p part) []segment { return bend(p.segs, ends, i, widest, reach(p.box.size())) })
	}
	return moved
}

// 層の線分の端
type end struct {
	at    GridPoint
	layer int
	// 塗りを左に見て進む向き。尖った先では近くに向かいの辺もあるので、向きが逆のものには寄せない
	heading GridPoint
	reach   float64
	// 重ねる先。重ねなければ at
	to GridPoint
}

func (e end) compare(f end) int { return cmp.Or(e.compareLayer(f), cmp.Compare(e.reach, f.reach)) }

func (e end) compareLayer(f end) int {
	return cmp.Or(e.at.compare(f.at), cmp.Compare(e.layer, f.layer))
}

// relabel を通した線分の weight は 1 か -1
func (s segment) heading() GridPoint {
	d, w := s.to.sub(s.from), int64(s.weight)
	return GridPoint{X: d.X * w, Y: d.Y * w}
}

func endsOf(layers []layer, reach func(size GridPoint) float64) []end {
	// 小さいところから伸ばすと、残るごみで TinyGo のメモリが倍になる
	out := make([]end, 0, count(layers))
	for i, l := range layers {
		for _, p := range l.parts {
			r := reach(p.box.size())
			for _, s := range p.segs {
				h := s.heading()
				out = append(out,
					end{at: s.from, to: s.from, layer: i, heading: h, reach: r},
					end{at: s.to, to: s.to, layer: i, heading: h, reach: r})
			}
		}
	}
	slices.SortFunc(out, end.compare)
	return out
}

// 左右の位置が minX 以上 maxX 未満のもの
func between(ends []end, minX, maxX float64) []end {
	compare := func(e end, x float64) int { return cmp.Compare(float64(e.at.X), x) }
	first, _ := slices.BinarySearchFunc(ends, minX, compare)
	last, _ := slices.BinarySearchFunc(ends, maxX, compare)
	return ends[first:last]
}

// 下の層の頂点が寄せる近さにあれば、いちばん近いものに重ねる。重ねる先は、ほかへ重ねなかった頂点だけにする
func moveNear(ends []end, widest float64) {
	order := make([]int, len(ends))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int { return cmp.Compare(ends[i].layer, ends[j].layer) })
	for _, i := range order {
		e := &ends[i]
		best := widest
		for _, f := range between(ends, float64(e.at.X)-widest, float64(e.at.X)+widest) {
			if f.layer >= e.layer || f.to != f.at {
				continue
			}
			if d := f.at.sub(e.at).length(); d <= min(best, max(e.reach, f.reach)) {
				best, e.to = d, f.at
			}
		}
	}
}

func (p GridPoint) length() float64 { return math.Hypot(float64(p.X), float64(p.Y)) }

func move(segs []segment, ends []end, layer int, reach float64) []segment {
	to := func(p GridPoint) GridPoint {
		i, _ := slices.BinarySearchFunc(ends, end{at: p, layer: layer, reach: reach}, end.compare)
		return ends[i].to
	}
	out := make([]segment, 0, len(segs))
	for _, s := range segs {
		out = appendSegment(out, to(s.from), to(s.to), s.weight)
	}
	return out
}

// 別の層の頂点のうち、線分に寄せる近さにあるものを通す。ends は compare の順に並んでいること
func bend(segs []segment, ends []end, layer int, widest, reach float64) []segment {
	out := make([]segment, 0, len(segs))
	var on []GridPoint
	for _, s := range segs {
		on = on[:0]
		for _, e := range between(ends, float64(s.from.X)-widest, float64(s.to.X)+widest) {
			if !s.near(e.at, min(widest, max(reach, e.reach))) || s.heading().dot(e.heading) <= 0 {
				continue
			}
			if _, own := slices.BinarySearchFunc(ends, end{at: e.at, layer: layer}, end.compareLayer); !own {
				on = append(on, e.at)
			}
		}
		d := s.to.sub(s.from)
		slices.SortFunc(on, func(p, q GridPoint) int { return cmp.Or(cmp.Compare(p.dot(d), q.dot(d)), p.compare(q)) })
		from := s.from
		for _, p := range append(on, s.to) {
			out = appendSegment(out, from, p, s.weight)
			from = p
		}
	}
	return out
}

// 線分の途中から reach までの近さにあるか
func (s segment) near(p GridPoint, reach float64) bool {
	d, q := s.to.sub(s.from), p.sub(s.from)
	along := q.dot(d)
	return along > 0 && along < d.dot(d) && math.Abs(float64(d.cross(q))) <= reach*d.length()
}
