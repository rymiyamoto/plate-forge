package outline

import "slices"

// 続けて描いた、切り抜くかどうかが同じ塗り。その中では描く順によらず和になる
type layer struct {
	segs   []segment
	cutout bool
}

func appendLayer(layers []layer, l layer) []layer {
	// 面積のない塗りは、切り抜く相手にも数えない
	if len(l.segs) == 0 {
		return layers
	}
	if last := len(layers) - 1; last >= 0 && layers[last].cutout == l.cutout {
		layers[last].segs = append(layers[last].segs, l.segs...)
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

// layers を下から順に重ね、いちばん上が切り抜く塗りでないところを返す
func stack(layers []layer) (Region, error) {
	// いちばん下の切り抜く塗りには、切り抜く相手がない
	if len(layers) > 1 && layers[0].cutout {
		layers = layers[1:]
	}
	switch len(layers) {
	case 0:
		return nil, nil
	case 1:
		return overlay(layers[0].segs, NonZero.label)
	default:
	}
	painted, err := paint(layers)
	if err != nil {
		return nil, err
	}
	region, err := overlay(cover(painted), func(winding int) int { return topmost(winding) / kept })
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(region, Polygon.sliver), nil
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
	return relabel(l.segs, func(winding int) int { return NonZero.label(winding) * state })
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

// 切り抜く形と切り抜かれる形の辺が同じ線の上にあっても、格子に丸めるとずれて、間に細いかけらが残る。
// 残すと、離れたかけらまで収めるためにほかの形が縮み、かけらしかなければ全体に広がる
func (p Polygon) sliver() bool {
	const width = 2 // 目盛り。両側の辺が 1 目盛りずつずれる分
	var length int64
	for ring := range (Region{p}).rings() {
		for i, q := range ring {
			d := ring[(i+1)%len(ring)].sub(q)
			length += max(d.X, -d.X) + max(d.Y, -d.Y)
		}
	}
	// 細長い形では、面積の 2 倍が周の長さと幅の積になる
	return p.DoubleArea() <= length*width
}
