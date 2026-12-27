package trace

import (
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// ふちの画素がすべて不透明で、ほぼ 1 色の、白くも枠でもない絵なら Different、ほかは Trace と同じ。
// Different で形が取れない絵も Trace と同じにする
func Auto(img Image, maxPoints int) (Shapes, error) {
	back, ok := img.background()
	if !ok {
		return Trace(img, maxPoints)
	}
	out, err := img.raiseOn(back, maxPoints)
	if err == nil && !out.Specks {
		return out, nil
	}
	dark, darkErr := Trace(img, maxPoints)
	// 背景と違う面があっても、背景ごと盛り上がって消えうる
	dark.Toned = dark.Toned || out.Toned || err != nil
	return dark, darkErr
}

// 背景と違う色をすべて盛り上げる。背景は、ふちでいちばん多い色。透明も 1 色と数えるので、
// 透明な地の絵では、不透明な所をすべて盛り上げる
func Different(img Image, maxPoints int) (Shapes, error) {
	out, err := img.raiseOn(img.mostOf(img.rim()), maxPoints)
	out.Toned = out.Toned && !out.Specks
	return out, err
}

const (
	// 透明な所の色。どの Color とも重ならない
	unseen Color = colorCount
	// 5 ビットに丸めた色は、同じ色でも 1 目盛りずれうるので、ここまでの差は同じ色とみなす
	same = colorUnit
)

func (img Image) raiseOn(back Color, maxPoints int) (Shapes, error) {
	diff := img.differences(back)
	limit := raisedFrom(diff)
	out := Shapes{Toned: img.mixes(diff, limit)}
	pixelArt := img.pixelArt(func(i int) bool { return int(diff[i]) >= limit }, diff)
	for i, v := range diff {
		// 境目が threshold になるように引き伸ばす
		diff[i] = uint8(min(int(v)*threshold/limit, math.MaxUint8) & math.MaxUint8)
		if img.Alpha != nil {
			diff[i] = min(diff[i], img.Alpha[i])
		}
	}
	t := tracer{
		width: img.Width, height: img.Height, points: maxPoints,
		level: diff, pixelArt: pixelArt,
	}
	if err := t.trace(); err != nil {
		return Shapes{}, err
	}
	if pixelArt {
		t.rings = withoutDots(t.rings)
	}
	out.Dark = slices.DeleteFunc(t.rings, img.isGrain)
	out.Specks = len(out.Dark) == 0
	return out, nil
}

// RGB の成分ごとの差の 2 乗平均の平方根。灰色どうしなら明るさの差になる
func (c Color) differsBy(d Color) int {
	const count = 3
	a, b := c.channels(), d.channels()
	red, green, blue := a.r-b.r, a.g-b.g, a.b-b.b
	return int(math.Round(colorUnit * math.Sqrt(float64(red*red+green*green+blue*blue)/count)))
}

// 画素ごとの背景との差。見えない画素は盛り上げないので 0
func (img Image) differences(back Color) []uint8 {
	out := make([]uint8, len(img.Light))
	for i := range out {
		switch {
		case !img.visible(i):
		case back == unseen:
			out[i] = math.MaxUint8
		default:
			out[i] = uint8(img.color(i).differsBy(back) & math.MaxUint8)
		}
	}
	return out
}

// 盛り上げる差の下限の、いちばん小さい値。JPEG の雑音を拾わない
const faintest = 16

// 盛り上げる差の下限。違いの小さい色しかない絵では、いちばん違う色の半分まで下げる
func raisedFrom(diff []uint8) int {
	const (
		half = 2
		// 紺の地のロゴのまわりに残った、細い黒い縁（紺との差は 46 ほど）を拾わない
		most = 48
	)
	var counts [math.MaxUint8 + 1]int
	total := 0
	for _, v := range diff {
		if v > same {
			counts[v]++
			total++
		}
	}
	return min(max(strongest(&counts, total)/half, faintest), most)
}

// 違う色どうしが 1 色になるか、背景と違うのに盛り上がらない面があるか。
// ぼけた縁を除くので、幅が 5 画素に満たない図形の色は見落とす
func (img Image) mixes(diff []uint8, limit int) bool {
	const (
		// JPEG の雑音では超えない差
		apart = 32
		// 縁のぼかしを面と数えないための、まわりを見る範囲
		reach = 2
		// 雑音で境目をまたぎ、一部だけ盛り上がる面を見る範囲
		wide = 4
		half = 2
	)
	// 16 画素に広がった 1 色の縁では、wide の範囲がこの幅に収まらない
	sway := (limit - faintest) / half
	raised := make([]int, colorCount)
	total, others := 0, 0
	for i := range diff {
		switch {
		case img.within(diff, i, reach, limit, math.MaxUint8):
			raised[img.color(i)]++
			total++
		case img.within(diff, i, reach, same+1, limit-1), img.within(diff, i, wide, limit-sway, limit+sway):
			others++
			total++
		default:
		}
	}
	main := most(raised)
	for i, n := range raised {
		if Color(i&math.MaxUint16).differsBy(main) >= apart {
			others += n
		}
	}
	return others > dirt(total)
}

// 画素 i から reach までの差が、すべて low〜high か
func (img Image) within(diff []uint8, i, reach, low, high int) bool {
	x, y := i%img.Width, i/img.Width
	for v := max(y-reach, 0); v <= min(y+reach, img.Height-1); v++ {
		for u := max(x-reach, 0); u <= min(x+reach, img.Width-1); u++ {
			if d := int(diff[v*img.Width+u]); d < low || d > high {
				return false
			}
		}
	}
	return true
}

// 雑音や汚れの粒か。長い辺の 1/200 は、100 mm のプレートでノズルの太さ（0.4 mm）ほど
func (img Image) isGrain(ring outline.Ring) bool {
	const share = 200
	r := outline.BoundsOf([]outline.Ring{ring})
	return max(r.MaxX-r.MinX, r.MaxY-r.MinY)*share < float64(max(img.Width, img.Height))
}

// ふちの画素の番号。角は 2 度入る
func (img Image) rim() []int {
	const pair = 2
	out := make([]int, 0, pair*(img.Width+img.Height))
	for x := range img.Width {
		out = append(out, x, len(img.Light)-1-x)
	}
	for y := range img.Height {
		out = append(out, y*img.Width, (y+1)*img.Width-1)
	}
	return out
}

func (img Image) mostOf(pixels []int) Color {
	counts := make([]int, unseen+1)
	for _, i := range pixels {
		if img.visible(i) {
			counts[img.color(i)]++
		} else {
			counts[unseen]++
		}
	}
	return most(counts)
}

func most(counts []int) Color {
	return Color(slices.Index(counts, slices.Max(counts)) & math.MaxUint16)
}

// 背景と同じ色とみなす差の上限（含まない）。JPEG の雑音の分
const uneven = 16

// Auto で背景とみなす色。なければ偽
func (img Image) background() (Color, bool) {
	// ふちに触れた図形や汚れを許す割合の逆数
	const share = 10
	rim := img.rim()
	back := img.mostOf(rim)
	others := 0
	for _, i := range rim {
		if !img.visible(i) {
			return 0, false
		}
		if img.color(i).differsBy(back) >= uneven {
			others++
		}
	}
	c := back.channels()
	if min(c.r, c.g, c.b)*colorUnit >= white {
		return 0, false
	}
	return back, others <= len(rim)/share && img.spreads(back)
}

// 枠の太さより内側の線の上にも、四辺のどれでも背景の色があるか。ない辺があれば、絵を囲む枠の色とみなす
func (img Image) spreads(back Color) bool {
	const (
		// 枠とみなす太さは、短い辺の 1/20 まで。小さい絵でも 3 画素まで
		thin, least = 20, 3
		// 線の上で、背景の色が占める割合の逆数
		share = 10
	)
	w, h := img.Width, img.Height
	depth := max(min(w, h)/thin, least)
	if min(w, h) <= depth+depth {
		return false
	}
	for _, line := range [...]struct{ first, step, length int }{
		{first: depth * w, step: 1, length: w},
		{first: (h - 1 - depth) * w, step: 1, length: w},
		{first: depth, step: w, length: h},
		{first: w - 1 - depth, step: w, length: h},
	} {
		open := 0
		// 端は、直交する辺の枠
		for k := depth; k < line.length-depth; k++ {
			if img.color(line.first+k*line.step).differsBy(back) < uneven {
				open++
			}
		}
		if open < max((line.length-depth-depth)/share, 1) {
			return false
		}
	}
	return true
}
