package outline

import "slices"

// 続けて描いた、切り抜くかどうかが同じ塗り。その中では描く順によらず和になる
type layer struct {
	parts  []part
	cutout bool
}

// 1 つの図形の塗り
type part struct {
	segs []segment
	box  box
}

// 線分の数
func count(layers []layer) int {
	n := 0
	for _, l := range layers {
		for _, p := range l.parts {
			n += len(p.segs)
		}
	}
	return n
}

func (l layer) segs() []segment {
	out := make([]segment, 0, count([]layer{l}))
	for _, p := range l.parts {
		out = append(out, p.segs...)
	}
	return out
}

func (l layer) each(change func(part) []segment) layer {
	out := layer{parts: make([]part, len(l.parts)), cutout: l.cutout}
	for i, p := range l.parts {
		out.parts[i] = part{segs: change(p), box: p.box}
	}
	return out
}

func appendLayer(layers []layer, l layer) []layer {
	if last := len(layers) - 1; last >= 0 && layers[last].cutout == l.cutout {
		layers[last].parts = append(layers[last].parts, l.parts...)
		return layers
	}
	return append(layers, l)
}

// 重ねている途中の巻き数で、いちばん上の塗りを表す。何も描いていないところは 0
const (
	cut = iota + 1
	kept
	states
)

// layers を下から順に重ね、いちばん上が切り抜く塗りでないところを返す。limit は settle と同じ
func stack(layers []layer, on plate, limit float64) (Region, error) {
	// いちばん下の切り抜く塗りには、切り抜く相手がない
	if len(layers) > 1 && layers[0].cutout {
		layers = layers[1:]
	}
	switch len(layers) {
	case 0:
		return nil, nil
	case 1:
		return overlay(layers[0].segs(), NonZero.label)
	default:
	}
	// 直線だけの絵
	if limit == 0 {
		return pile(layers)
	}
	return settle(layers, on, limit)
}

func pile(layers []layer) (Region, error) {
	painted, err := paint(layers)
	if err != nil {
		return nil, err
	}
	region, err := overlay(cover(painted), func(winding int) int { return topmost(winding) / kept })
	if err != nil {
		return nil, err
	}
	return region.trim(), nil
}

const pair = 2

// layers を下から順に重ね、1 枚か 2 枚にまとめる
func paint(layers []layer) ([][]segment, error) {
	painted := make([][]segment, len(layers))
	for i, l := range layers {
		segs, err := l.mark()
		if err != nil {
			return nil, err
		}
		painted[i] = segs
	}
	// 1 枚ずつ足すと枚数だけ全体を重ね直すので、隣どうしを組にして半分ずつに減らす
	for len(painted) > pair {
		halved, err := halve(painted)
		if err != nil {
			return nil, err
		}
		painted = halved
	}
	return painted, nil
}

func (l layer) mark() ([]segment, error) {
	state := kept
	if l.cutout {
		state = cut
	}
	return relabel(l.segs(), func(winding int) int { return NonZero.label(winding) * state })
}

func halve(painted [][]segment) ([][]segment, error) {
	var halved [][]segment
	for layers := range slices.Chunk(painted, pair) {
		segs, err := relabel(cover(layers), topmost)
		if err != nil {
			return nil, err
		}
		halved = append(halved, segs)
	}
	return halved, nil
}

// 下から順に 1 枚か 2 枚。上の状態を states 倍して足し、1 つの巻き数から両方の状態が分かるようにする
func cover(painted [][]segment) []segment {
	var out []segment
	weight := 1
	for _, segs := range painted {
		for _, s := range segs {
			s.weight *= weight
			out = append(out, s)
		}
		weight *= states
	}
	return out
}

func topmost(winding int) int {
	if upper := winding / states; upper != 0 {
		return upper
	}
	return winding % states
}

// 切り抜く形と切り抜かれる形の辺が同じ線の上にあっても、格子に丸めるとずれて、間に細いかけらやトゲが残る。
// 残すと、その先まで収めるためにほかの形が縮むので、行って戻るだけの頂点を外す
func (r Region) trim() Region {
	var out Region
	for _, p := range r {
		outer := trimRing(p.Outer)
		if outer == nil {
			continue
		}
		var holes [][]GridPoint
		for _, h := range p.Holes {
			if h = trimRing(h); h != nil {
				holes = append(holes, h)
			}
		}
		out = append(out, Polygon{Outer: outer, Holes: holes})
	}
	return out
}

// 面積が残らなければ nil
func trimRing(ring []GridPoint) []GridPoint {
	const corners = 3
	var out []GridPoint
	for _, p := range ring {
		for len(out) > 1 && turnsBack(out[len(out)-2], out[len(out)-1], p) {
			out = out[:len(out)-1]
		}
		out = append(out, p)
	}
	// 輪の終わりと始まりのつなぎ目
	for len(out) >= corners {
		last := len(out) - 1
		switch {
		case turnsBack(out[last-1], out[last], out[0]):
			out = out[:last]
		case turnsBack(out[last], out[0], out[1]):
			out = out[1:]
		default:
			return out
		}
	}
	return nil
}

// from から at へ進み、ほとんど同じ線の上を to へ戻るか
func turnsBack(from, at, to GridPoint) bool {
	// 目盛り。丸めは重ねるたびに 1 目盛りほどずつずれるので、余裕を見る。元の座標の全体が 2^29 目盛りなので、刷れる太さには遠い
	const width = 4
	a, b := from.sub(at), to.sub(at)
	return a.dot(b) >= 0 && max(a.cross(b), b.cross(a)) <= width*max(a.reach(), b.reach())
}

func (p GridPoint) reach() int64 { return max(p.X, -p.X, p.Y, -p.Y) }
