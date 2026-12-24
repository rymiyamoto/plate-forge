package outline

import (
	"cmp"
	"slices"
	"sort"
)

// label が 0 の側と 1 の側の境をつないで、1 の側の領域にする。label は巻き数を 0 か 1 に置き換える
func overlay(segs []segment, label func(winding int) int) (Region, error) {
	segs, err := node(segs)
	if err != nil {
		return nil, err
	}
	return trace(sweep(segs, label)), nil
}

// どこでも巻き数が元の巻き数の label になる線分を返す
func relabel(segs []segment, label func(winding int) int) ([]segment, error) {
	segs, err := node(segs)
	if err != nil {
		return nil, err
	}
	out := make([]segment, 0, len(segs))
	for _, e := range sweep(segs, label) {
		if e.step != 0 {
			out = append(out, segment{from: e.from, to: e.to, weight: e.step})
		}
	}
	return out, nil
}

// 塗られるなら 1、塗られないなら 0
func (r FillRule) label(winding int) int {
	if winding == 0 || (r == EvenOdd && winding%2 == 0) {
		return 0
	}
	return 1
}

type edge struct {
	segment

	// すぐ上の巻き数
	above int
	// 上の label から下の label を引いたもの。0 でなければ境
	step int
	// from のすぐ下にある境の辺の番号。なければ -1
	under int
}

// 塗られる側を左に見て、塗られるのが上なら from から to へ、下なら逆へ進む
func (e edge) start() GridPoint {
	if e.step > 0 {
		return e.from
	}
	return e.to
}

func (e edge) end() GridPoint {
	if e.step > 0 {
		return e.to
	}
	return e.from
}

// 左から右へ頂点を見ていき、縦に並ぶ線分を下から順に持って巻き数を数える。segs は node を通したもの
func sweep(segs []segment, label func(winding int) int) []edge {
	edges := make([]edge, len(segs))
	points := make([]GridPoint, 0, len(segs)+len(segs))
	for i, s := range segs {
		edges[i] = edge{segment: s}
		points = append(points, s.from, s.to)
	}
	slices.SortFunc(points, GridPoint.compare)
	points = slices.Compact(points)
	slices.SortFunc(edges, func(e, f edge) int {
		return cmp.Or(e.from.compare(f.from), cmp.Compare(0, e.to.sub(e.from).cross(f.to.sub(f.from))))
	})

	var active, starts []int
	next := 0
	for _, p := range points {
		side := func(i int) int64 {
			e := edges[active[i]]
			return e.to.sub(e.from).cross(p.sub(e.from))
		}
		// ここで終わる線分は active の中で隣り合う
		lo := sort.Search(len(active), func(i int) bool { return side(i) <= 0 })
		hi := sort.Search(len(active), func(i int) bool { return side(i) < 0 })
		winding, under := 0, -1
		if lo > 0 {
			winding, under = edges[active[lo-1]].above, nearestBoundary(edges, active[:lo])
		}
		starts = starts[:0]
		for ; next < len(edges) && edges[next].from == p; next++ {
			e := &edges[next]
			e.above, e.under = winding+e.weight, under
			e.step = label(e.above) - label(winding)
			winding = e.above
			starts = append(starts, next)
		}
		active = slices.Replace(active, lo, hi, starts...)
	}
	return edges
}

func nearestBoundary(edges []edge, active []int) int {
	for _, i := range slices.Backward(active) {
		if edges[i].step != 0 {
			return i
		}
	}
	return -1
}

// edges は from の順に並んでいるので、輪は左端の点から、外側のものほど先に見つかる
func trace(edges []edge) Region {
	// 境の辺の番号を、出る点の順に並べたもの。map にすると、点が数万のとき TinyGo では GC に何秒もかかる
	leaving := make([]int, 0, len(edges))
	const unseen = -1
	polygonOf := make([]int, len(edges))
	for i, e := range edges {
		polygonOf[i] = unseen
		if e.step != 0 {
			leaving = append(leaving, i)
		}
	}
	slices.SortFunc(leaving, func(i, j int) int { return edges[i].start().compare(edges[j].start()) })
	var region Region
	for i, e := range edges {
		if polygonOf[i] != unseen || e.step == 0 {
			continue
		}
		members := loop(edges, leaving, i)
		ring := make([]GridPoint, len(members))
		for k, j := range members {
			ring[k] = edges[j].start()
		}
		polygon := len(region)
		if doubleArea(ring) > 0 {
			region = append(region, Polygon{Outer: ring})
		} else {
			// 穴の左端のすぐ下にある境は、同じ多角形の外周か、先に見つけた穴
			polygon = polygonOf[e.under]
			region[polygon].Holes = append(region[polygon].Holes, ring)
		}
		for _, j := range members {
			polygonOf[j] = polygon
		}
	}
	return region
}

func loop(edges []edge, leaving []int, first int) []int {
	members := []int{first}
	for {
		last := members[len(members)-1]
		next := follow(edges, last, leavingAt(edges, leaving, edges[last].end()))
		if next == first {
			return members
		}
		members = append(members, next)
	}
}

func leavingAt(edges []edge, leaving []int, p GridPoint) []int {
	first, _ := slices.BinarySearchFunc(leaving, p, func(i int, p GridPoint) int { return edges[i].start().compare(p) })
	last := first
	for last < len(leaving) && edges[leaving[last]].start() == p {
		last++
	}
	return leaving[first:last]
}

// 点で触れるところでは、内側がつながっているほうへ進む（来た向きから時計回りに見て最初の辺を選ぶ）
func follow(edges []edge, i int, candidates []int) int {
	at := edges[i].end()
	back := edges[i].start().sub(at)
	return slices.MinFunc(candidates, func(j, k int) int {
		p, q := edges[j].end().sub(at), edges[k].end().sub(at)
		return cmp.Or(
			cmp.Compare(sign(back.cross(p)), sign(back.cross(q))),
			cmp.Compare(p.cross(q), 0),
		)
	})
}

func sign(v int64) int { return cmp.Compare(v, 0) }
