package outline

import (
	"cmp"
	"math"
	"slices"
	"sort"
)

// 同じ曲線でも、区切る位置が違うと折れ線どうしがずれ、間に細いかけらが残る。残すと、その先まで収めるために
// ほかの形が縮むので、近くにある別の層の頂点を通るように曲げて、同じ折れ線にする。
// 同じ層の中の細い形をつぶさないよう、同じ層の頂点には寄せない
func join(layers []layer) []layer {
	reach := 0.0
	for _, l := range layers {
		reach = max(reach, l.tolerance)
	}
	if reach == 0 {
		return layers
	}
	// 頂点は元の曲線の上にあるので、折れ線からは 1 倍までしか離れない。残りは、書き出しで座標の桁が落ちる分。
	// 広げるほど、重ねた塗りの間の細い線がつぶれる。SVG の曲線の細かさでは、長辺を 170 mm に置いて 0.05 mm
	const slack = 5
	reach *= slack
	ends := endsOf(layers)
	moveNear(ends, reach)
	moved := make([][]segment, len(layers))
	for i, l := range layers {
		moved[i] = move(l.segs, ends, i)
	}
	for i := range ends {
		ends[i].at = ends[i].to
	}
	slices.SortFunc(ends, end.compare)
	out := make([]layer, len(layers))
	for i, l := range layers {
		out[i] = layer{segs: bend(moved[i], ends, i, reach), cutout: l.cutout}
	}
	return out
}

// 層の線分の端
type end struct {
	at    GridPoint
	layer int
	// 塗りを左に見て進む向き。尖った先では近くに向かいの辺もあるので、向きが逆のものには寄せない
	heading GridPoint
	// 重ねる先。重ねなければ at
	to GridPoint
}

func (e end) compare(f end) int { return cmp.Or(e.at.compare(f.at), cmp.Compare(e.layer, f.layer)) }

func (s segment) heading() GridPoint {
	if s.weight < 0 {
		return s.from.sub(s.to)
	}
	return s.to.sub(s.from)
}

func endsOf(layers []layer) []end {
	var out []end
	for i, l := range layers {
		for _, s := range l.segs {
			h := s.heading()
			out = append(out, end{at: s.from, to: s.from, layer: i, heading: h}, end{at: s.to, to: s.to, layer: i, heading: h})
		}
	}
	slices.SortFunc(out, end.compare)
	return out
}

// 下の層の頂点が reach までの近さにあれば、いちばん近いものに重ねる。重ねる先は、ほかへ重ねなかった頂点だけにする
func moveNear(ends []end, reach float64) {
	order := make([]int, len(ends))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int { return cmp.Compare(ends[i].layer, ends[j].layer) })
	for _, i := range order {
		e := &ends[i]
		best := reach
		first := sort.Search(len(ends), func(k int) bool { return float64(e.at.X-ends[k].at.X) <= reach })
		for _, f := range ends[first:] {
			if float64(f.at.X-e.at.X) > reach {
				break
			}
			if f.layer >= e.layer || f.to != f.at {
				continue
			}
			if d := f.at.sub(e.at).length(); d <= best {
				best, e.to = d, f.at
			}
		}
	}
}

func (p GridPoint) length() float64 { return math.Hypot(float64(p.X), float64(p.Y)) }

func move(segs []segment, ends []end, layer int) []segment {
	to := func(p GridPoint) GridPoint {
		i, _ := slices.BinarySearchFunc(ends, end{at: p, layer: layer}, end.compare)
		return ends[i].to
	}
	out := make([]segment, 0, len(segs))
	for _, s := range segs {
		out = appendSegment(out, to(s.from), to(s.to), s.weight)
	}
	return out
}

// 別の層の頂点のうち、線分から reach までの近さにあるものを通す。ends は compare の順に並んでいること
func bend(segs []segment, ends []end, layer int, reach float64) []segment {
	var out []segment
	var on []GridPoint
	for _, s := range segs {
		on = on[:0]
		first := sort.Search(len(ends), func(i int) bool { return float64(s.from.X-ends[i].at.X) <= reach })
		for _, e := range ends[first:] {
			if float64(e.at.X-s.to.X) > reach {
				break
			}
			if !s.near(e.at, reach) || s.heading().dot(e.heading) <= 0 {
				continue
			}
			if _, own := slices.BinarySearchFunc(ends, end{at: e.at, layer: layer}, end.compare); !own {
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
	if float64(min(s.from.Y, s.to.Y)-p.Y) > reach || float64(p.Y-max(s.from.Y, s.to.Y)) > reach {
		return false
	}
	d, q := s.to.sub(s.from), p.sub(s.from)
	along := q.dot(d)
	return along > 0 && along < d.dot(d) && math.Abs(float64(d.cross(q))) <= reach*d.length()
}
