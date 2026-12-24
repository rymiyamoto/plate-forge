package trace

import "math"

// これ以上なら、白い塗り（adapter/svg の white）と同じく白とみなす
const white = 240

const (
	colorBits  = 5
	colorMost  = 1<<colorBits - 1
	colorUnit  = 8 // 1 目盛りにあたる 8 ビットの値
	colorCount = 1 << (colorBits + colorBits + colorBits)
)

// RGB を 5 ビットずつに丸めた色。画素ごとに持つので小さくする
type Color uint16

func NewColor(r, g, b uint8) Color {
	return Color(r/colorUnit)<<(colorBits+colorBits) | Color(g/colorUnit)<<colorBits | Color(b/colorUnit)
}

type channels struct{ r, g, b int }

func (c Color) channels() channels {
	return channels{r: int(c >> (colorBits + colorBits)), g: int(c >> colorBits & colorMost), b: int(c & colorMost)}
}

// 255 から、RGB の最小の成分を引いた値
func (c Color) depth() int {
	v := c.channels()
	return (colorMost - min(v.r, v.g, v.b)) * colorUnit
}

func (img Image) color(i int) Color {
	if img.Colors == nil {
		v := img.Light[i]
		return NewColor(v, v, v)
	}
	return img.Colors[i]
}

// 白でない画素の、色ごとの数
type census struct {
	// 縁のぼかしではなく、面で塗ったものだけ
	flat []int
	all  []int
	// all の合計
	total int
}

func (img Image) census(deepest int) census {
	// 縁のぼかしは、8 倍に引き伸ばした絵でも、隣の画素といちばん濃い所の 1/8 ほど違う
	const smooth = 8
	w := window{reach: 1, light: (deepest+smooth-1)/smooth - 1, color: colorMost}
	out := census{flat: make([]int, colorCount), all: make([]int, colorCount)}
	for y := range img.Height {
		for x := range img.Width {
			i := y*img.Width + x
			if !img.visible(i) || img.Light[i] >= white {
				continue
			}
			c := img.color(i)
			out.all[c]++
			out.total++
			if img.flat(x, y, w) {
				out.flat[c]++
			}
		}
	}
	return out
}

// 面で塗った画素とみなす、まわりの画素との差
type window struct {
	reach int
	// 差の上限。color は Color の成分ごとの目盛り
	light, color int
}

func (img Image) flat(x, y int, w window) bool {
	i := y*img.Width + x
	for v := max(y-w.reach, 0); v <= min(y+w.reach, img.Height-1); v++ {
		for u := max(x-w.reach, 0); u <= min(x+w.reach, img.Width-1); u++ {
			if j := v*img.Width + u; !img.visible(j) || !img.similar(i, j, w) {
				return false
			}
		}
	}
	return true
}

func (img Image) similar(i, j int, w window) bool {
	if d := int(img.Light[i]) - int(img.Light[j]); max(d, -d) > w.light {
		return false
	}
	a, b := img.color(i).channels(), img.color(j).channels()
	return max(a.r-b.r, b.r-a.r, a.g-b.g, b.g-a.g, a.b-b.b, b.b-a.b) <= w.color
}

// 白でないのに盛り上がらない淡い色が、面で塗られているか。total は白でない画素の数。
// 縁のぼかしと JPEG のにじみも淡い色になるので、広い面は少なくても、狭い面は多いときだけ数える
func (img Image) losesPale(deepest, total int) bool {
	const (
		half = 2
		// 広い面と狭い面の、見る範囲・差の上限・total に対する割合の逆数
		wide, wideLight, wideColor, wideShare         = 2, 8, 2, 200
		narrow, narrowLight, narrowColor, narrowShare = 1, 4, 1, 20
	)
	windows := [...]struct {
		window

		share int
	}{
		{window: window{reach: wide, light: wideLight, color: wideColor}, share: wideShare},
		{window: window{reach: narrow, light: narrowLight, color: narrowColor}, share: narrowShare},
	}
	raised := peak(deepest)
	for _, w := range windows {
		left := total / w.share
		for i, v := range img.Light {
			if v >= white || int(^v)*half >= raised || !img.visible(i) || !img.flat(i%img.Width, i/img.Width, w.window) {
				continue
			}
			if left--; left < 0 {
				return true
			}
		}
	}
	return false
}

// 盛り上げる色のうち、いちばん多いもの。なければ偽
func mainColor(counts []int, peak int) (Color, bool) {
	const half = 2
	out, most := Color(0), 0
	for i, n := range counts {
		if c := Color(i & math.MaxUint16); n > most && c.depth()*half >= peak {
			out, most = c, n
		}
	}
	return out, most > 0
}

// 白のほかに 2 色以上か濃淡があるか
func (img Image) toned(deepest int) bool {
	const (
		// 白でない画素に対する割合の逆数。1 色の絵の縁のぼかしと JPEG の雑音では、ほとんど超えない値
		tones     = 10
		half      = 2
		others    = 100
		allOthers = 20
	)
	seen := img.census(deepest)
	main, ok := mainColor(seen.flat, peak(deepest))
	if !ok {
		// 細い線だけの絵には、面がない
		main, _ = mainColor(seen.all, peak(deepest))
	}
	p := palette{main: newTint(main), deepest: deepest}
	flat, all := p.count(seen.flat), p.count(seen.all)
	// 画素数は 2^31 に遠いが、TinyGo の int は 32 ビットなので、掛けずに割る
	if flat.lighter+flat.darker > seen.total/tones || all.others > seen.total/allOthers {
		return true
	}
	// 面の少ない絵では、線の芯が、ぼけた縁より濃いだけのことがある
	if flat.total > seen.total/half {
		flat.others += flat.darker
	}
	return flat.others > seen.total/others || img.losesPale(deepest, seen.total)
}

// 明るさ（ITU-R BT.601）と、青と赤の成分からそれを引いた色み。JPEG は色みを明るさより粗く持つので、
// 1 色の絵でも、色みだけが薄まった画素が縁にできる
type tint struct{ luma, blue, red float64 }

func newTint(c Color) tint {
	const (
		red, green, blue = .299, .587, .114
		unit             = math.MaxUint8 / float64(colorMost)
	)
	v := c.channels()
	r, g, b := float64(v.r)*unit, float64(v.g)*unit, float64(v.b)*unit
	luma := red*r + green*g + blue*b
	return tint{luma: luma, blue: b - luma, red: r - luma}
}

// これより弱い色みは、雑音のある灰色とみなす
const gray = 12

func (t tint) strength() float64 { return math.Hypot(t.blue, t.red) }

// t を白で薄めた色から、other の色みがどれだけ外れているか。薄めても色みの向きは変わらない
func (t tint) hueOffset(other tint) float64 {
	strength := t.strength()
	if strength <= gray {
		return other.strength()
	}
	along := max((other.blue*t.blue+other.red*t.red)/strength, 0) / strength
	return math.Hypot(other.blue-along*t.blue, other.red-along*t.red)
}

type palette struct {
	main    tint
	deepest int
}

// main と比べた画素の数
type tally struct {
	total int
	// 同じ色みで、明るさが違う
	lighter, darker int
	others          int
}

func (p palette) count(counts []int) tally {
	const (
		// 明るさと色みの差の許容。淡い絵では差も小さいので、いちばん濃い所に合わせて狭める
		shade, hue = 64, 40
		// 5 ビットに丸めた分と、JPEG の雑音の分は残す
		leastShade, leastHue = 16, 24
		quarter              = 4
	)
	scale := float64(p.deepest) / math.MaxUint8
	darker, slack := max(shade*scale, leastShade), max(hue*scale, leastHue)
	lighter := max((math.MaxUint8-p.main.luma)/quarter, leastShade)
	var out tally
	for i, n := range counts {
		if n == 0 {
			continue
		}
		out.total += n
		c := Color(i & math.MaxUint16)
		t := newTint(c)
		deep, pale := p.main, t
		if t.luma < p.main.luma {
			deep, pale = t, p.main
		}
		switch {
		case c.depth()*quarter < p.deepest && t.strength() > gray:
			// 白に近い色は、JPEG では白い背景の、絵のまわりにも出る。面で塗ったものは losesPale で数える
		case deep.hueOffset(pale) > slack:
			out.others += n
		case t.luma < p.main.luma-darker:
			out.darker += n
		case t.luma >= p.main.luma+lighter:
			out.lighter += n
		default:
		}
	}
	return out
}
