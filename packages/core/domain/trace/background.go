package trace

import "math"

// 背景の色との差（RGB の成分ごとの差の 2 乗平均の平方根。灰色どうしなら明るさの差）
const (
	// 5 ビットに丸めた色は、同じ色でも 1 目盛り（8）ずれうる
	faintest = colorUnit + 1
	// はっきり違う色のある絵で、背景に残す差の上限。JPEG の雑音を拾わないため
	noisy = 32
)

// 背景の色と違う所の輪郭を取る。ふちがほぼ 1 色でないか、その色が白か、違う所が残らなければ偽
func (t *tracer) traceOnColor(img Image) (Shapes, bool, error) {
	back, ok := img.background()
	if !ok {
		return Shapes{}, false, nil
	}
	diff := img.differences(back)
	limit := raisedFrom(diff)
	t.level = img.contrast(diff, limit)
	if err := t.trace(); err != nil {
		return Shapes{}, false, err
	}
	if t.rings == nil {
		// 1 成分だけの 1 目盛りの差（8/√3）は、丸めのずれとみなす
		const least = 6
		return Shapes{Toned: img.loses(diff, least, math.MaxUint8)}, false, nil
	}
	return Shapes{Dark: t.rings, Toned: img.loses(diff, faintest, limit)}, true, nil
}

func (img Image) channels(i int) channels {
	if img.Colors == nil {
		v := int(img.Light[i])
		return channels{r: v, g: v, b: v}
	}
	c := img.Colors[i].channels()
	return channels{r: c.r * colorUnit, g: c.g * colorUnit, b: c.b * colorUnit}
}

func (c channels) distance(d channels) int {
	const count = 3
	r, g, b := c.r-d.r, c.g-d.g, c.b-d.b
	return int(math.Round(math.Sqrt(float64(r*r+g*g+b*b) / count)))
}

// 画像のふちの画素の番号。角は 2 度入る
func (img Image) rim() []int {
	const pair = 2
	out := make([]int, pair*(img.Width+img.Height))
	last := len(img.Light) - img.Width
	for x := range img.Width {
		out[pair*x], out[pair*x+1] = x, last+x
	}
	for y := range img.Height {
		i := pair * (img.Width + y)
		out[i], out[i+1] = y*img.Width, (y+1)*img.Width-1
	}
	return out
}

// ふちの画素がすべて不透明で、ほぼ 1 色なら、その色。白なら偽
func (img Image) background() (channels, bool) {
	const (
		// 同じ色とみなす差。JPEG の雑音の分
		uneven = 16
		// ふちに触れた図形や汚れを許す割合の逆数
		others = 10
	)
	rim := img.rim()
	var r, g, b [math.MaxUint8 + 1]int
	for _, i := range rim {
		if !img.visible(i) {
			return channels{}, false
		}
		c := img.channels(i)
		r[c.r]++
		g[c.g]++
		b[c.b]++
	}
	// いちばん多い色では、雑音で 1 目盛りずれた画素が多いと決まらない
	back := channels{r: median(&r, len(rim)), g: median(&g, len(rim)), b: median(&b, len(rim))}
	if min(back.r, back.g, back.b) >= white {
		return channels{}, false
	}
	left := len(rim) / others
	for _, i := range rim {
		if img.channels(i).distance(back) >= uneven {
			left--
		}
	}
	return back, left >= 0
}

func median(counts *[math.MaxUint8 + 1]int, total int) int {
	const half = 2
	left := total / half
	for v, n := range counts {
		if left -= n; left < 0 {
			return v
		}
	}
	return 0
}

// 画素ごとの背景との差。見えない画素は 0
func (img Image) differences(back channels) []uint8 {
	out := make([]uint8, len(img.Light))
	for i := range out {
		if img.visible(i) {
			out[i] = uint8(img.channels(i).distance(back) & math.MaxUint8)
		}
	}
	return out
}

// 盛り上げる差の下限。違いの小さい色しかない絵では、いちばん違う色の半分まで下げる
func raisedFrom(diff []uint8) int {
	const half = 2
	var counts [math.MaxUint8 + 1]int
	total := 0
	for _, v := range diff {
		if v >= faintest {
			counts[v]++
			total++
		}
	}
	return min(max((strongest(&counts, total)+1)/half, faintest), noisy)
}

// 差を、盛り上げる境目が threshold になるように引き伸ばす
func (img Image) contrast(diff []uint8, limit int) []uint8 {
	out := make([]uint8, len(diff))
	for i, v := range diff {
		if v == 0 {
			continue
		}
		out[i] = uint8(min(int(v)*threshold/img.edge(diff, i, limit), math.MaxUint8) & math.MaxUint8)
		if img.Alpha != nil {
			out[i] = min(out[i], img.Alpha[i])
		}
	}
	return out
}

// 画素 i を盛り上げる差の下限。図形と背景の間のぼけた縁では、すぐそばの図形の色の半分にする。
// 全体で 1 つの値にすると、背景から遠い色の図形ほど太る
func (img Image) edge(diff []uint8, i, limit int) int {
	const (
		half = 2
		// 8 倍に引き伸ばした絵の縁でも、隣との差は図形の色の 1/8 ある
		smooth = 8
	)
	own := int(diff[i])
	if s := img.extent(diff, i, 1); max(s.highest-own, own-s.lowest)*smooth <= own {
		return limit
	}
	s := img.extent(diff, i, nearby)
	// 背景から遠い色と近い色の図形が接する所は、縁ではない
	if s.lowest >= limit || s.highest < limit {
		return limit
	}
	return (s.highest + 1) / half
}

// ぼけた縁の幅とみなす画素の数
const nearby = 2

type extent struct{ lowest, highest int }

// 画素 i から reach までの差の範囲
func (img Image) extent(diff []uint8, i, reach int) extent {
	x, y := i%img.Width, i/img.Width
	out := extent{lowest: math.MaxUint8}
	for v := max(y-reach, 0); v <= min(y+reach, img.Height-1); v++ {
		for u := max(x-reach, 0); u <= min(x+reach, img.Width-1); u++ {
			d := int(diff[v*img.Width+u])
			out.lowest, out.highest = min(out.lowest, d), max(out.highest, d)
		}
	}
	return out
}

// 差が least 以上 limit 未満の、盛り上がらない面があるか。ぼけた縁は数えない
func (img Image) loses(diff []uint8, least, limit int) bool {
	const share = 200
	total, flat := 0, 0
	for i, v := range diff {
		if int(v) < least {
			continue
		}
		total++
		if s := img.extent(diff, i, nearby); s.lowest >= least && s.highest < limit {
			flat++
		}
	}
	return flat > total/share
}
