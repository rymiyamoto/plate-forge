package trace

import (
	"math"
	"slices"
)

// 背景の色との差（RGB の成分ごとの差の 2 乗平均の平方根。灰色どうしなら明るさの差）
const (
	// 5 ビットに丸めた色は、同じ色でも 1 目盛り（8）ずれうる
	faintest = colorUnit + 1
	// はっきり違う色のある絵で、背景に残す差の上限。JPEG の雑音を拾わないため
	noisy = 32
)

// 背景の色と違う所の輪郭と、それを取った tracer を返す。背景の色が決まらないか、違う所が雑音の粒しかなければ、tracer は nil
func (img Image) traceOnColor(maxPoints int) (Shapes, *tracer, error) {
	const (
		// 1 成分だけの 1 目盛りの差（8/√3）は、丸めのずれとみなす
		least = 6
		// 粒の大きさの上限。大きな絵ほど、たまたまつながった粒も大きい
		grain, share = 3, 200
	)
	back, ok := img.background()
	if !ok {
		return Shapes{}, nil, nil
	}
	f := img.differences(back.color)
	limit := f.raisedFrom(back.grain)
	t := tracer{width: img.Width, height: img.Height, points: maxPoints, level: f.contrast(limit)}
	img.fade(t.level)
	err := t.trace()
	if t.longest < float64(max(grain, max(img.Width, img.Height)/share)) {
		return Shapes{Toned: f.loses(least, math.MaxUint8)}, nil, nil
	}
	if err != nil {
		return Shapes{}, nil, err
	}
	return Shapes{Dark: t.rings, Toned: f.loses(faintest, limit) || img.blends(t.level, back.color)}, &t, nil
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

type background struct {
	color channels
	// ふちの画素の、color との差。図形が触れた分は除く
	grain int
}

// ふちの画素がすべて不透明で、ほぼ 1 色なら、その色。白か、細い枠だけの色なら偽
func (img Image) background() (background, bool) {
	// ふちに触れた図形や汚れを許す割合の逆数
	const others = 10
	rim := img.rim()
	var r, g, b [math.MaxUint8 + 1]int
	for _, i := range rim {
		if !img.visible(i) {
			return background{}, false
		}
		c := img.channels(i)
		r[c.r]++
		g[c.g]++
		b[c.b]++
	}
	// いちばん多い色では、雑音で 1 目盛りずれた画素が多いと決まらない
	color := channels{r: median(&r, len(rim)), g: median(&g, len(rim)), b: median(&b, len(rim))}
	if min(color.r, color.g, color.b) >= white {
		return background{}, false
	}
	for k, i := range rim {
		rim[k] = img.channels(i).distance(color)
	}
	slices.Sort(rim)
	out := background{color: color, grain: rim[len(rim)-1-len(rim)/others]}
	return out, out.grain < uneven && img.deep(color)
}

// 背景と同じ色とみなす差。JPEG の雑音の分
const uneven = 16

// 背景の色が、ふちから内側へ続いているか。続いていなければ、絵を囲む細い枠とみなす
func (img Image) deep(back channels) bool {
	const (
		// 枠とみなす太さは、短い辺の 1/20 まで。小さい絵でも 3 画素まで
		thin, least = 20, 3
		// 内側へ続くふちの割合の逆数。図形がふちの近くまで占める絵でも、角や図形の切れ目では続く
		share = 10
	)
	short := min(img.Width, img.Height)
	depth := max(short/thin, least) + 1
	// 角では、枠だけでも続いて見えるので省く
	if short <= depth+depth {
		return false
	}
	total, open := 0, 0
	count := func(first, step, inward, length int) {
		for k := depth; k < length-depth; k++ {
			total++
			n := 0
			for n < depth && img.channels(first+k*step+n*inward).distance(back) < uneven {
				n++
			}
			if n == depth {
				open++
			}
		}
	}
	w, h := img.Width, img.Height
	count(0, 1, w, w)
	count((h-1)*w, 1, -w, w)
	count(0, w, 1, h)
	count(w-1, w, -1, h)
	return open >= max(total/share, 1)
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
func (img Image) differences(back channels) field {
	out := field{width: img.Width, height: img.Height, diff: make([]uint8, len(img.Light))}
	for i := range out.diff {
		if img.visible(i) {
			out.diff[i] = uint8(img.channels(i).distance(back) & math.MaxUint8)
		}
	}
	return out
}

// 透明な縁では、Opaque と縁をそろえる
func (img Image) fade(level []uint8) {
	for i, a := range img.Alpha {
		level[i] = min(level[i], a)
	}
}
