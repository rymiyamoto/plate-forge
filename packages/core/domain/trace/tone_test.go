package trace_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

func TestTraceToned(t *testing.T) {
	t.Parallel()
	const size = 20
	// 左から columns 列を luma で塗り、残りは黒
	filled := func(luma, columns int) trace.Image {
		return shadeBy(size, size, func(x, _ int) int {
			if x < columns {
				return luma
			}
			return 0
		})
	}
	hidden := filled(150, size)
	hidden.Alpha = slices.Repeat([]uint8{127}, size*size)
	visible := filled(150, size)
	visible.Alpha = slices.Repeat([]uint8{128}, size*size)
	// 列を選んで透明にする
	partly := func(img trace.Image, hide func(x int) bool) trace.Image {
		for i := range img.Light {
			img.Alpha = append(img.Alpha, map[bool]uint8{false: 255}[hide(i%size)])
		}
		return img
	}
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"white", filled(255, size), false},
		{"only the lightest tone", filled(239, size), false},
		{"darkest white", filled(240, size), false},
		{"only the darkest tone", filled(64, size), false},
		{"lightest black", filled(63, size), false},
		// 端の 1 列は隣が黒いので、面には数えない
		{"a tenth", filled(100, 3), false},
		{"a tenth and one pixel", shadeBy(size, size, func(x, y int) int {
			if x < 3 || (x/3 == 3 && y/3 == 3) {
				return 100
			}
			return 0
		}), true},
		{"more than a tenth", filled(100, 4), true},
		{"tone to the right of white", shadeBy(size, size, func(x, _ int) int { return 255 - x/10*105 }), false},
		{"tone next to transparent black", partly(filled(150, 3), func(x int) bool { return x >= 3 }), false},
		{"two columns between transparent ones", partly(filled(150, size), func(x int) bool { return x%3 == 1 }), false},
		{"hidden", hidden, false},
		{"visible", visible, false},
		{"gentle gradient", shadeBy(size, size, func(x, _ int) int { return x * 12 }), true},
		{"steps below the limit", shadeBy(size, size, func(x, _ int) int { return 100 + x%2*31 }), false},
		{"steps at the limit", shadeBy(size, size, func(x, _ int) int { return 100 + x%2*32 }), false},
		{"steps down the rows", shadeBy(size, size, func(_, y int) int { return 100 + y%2*32 }), false},
		// 左右か上下の隣の片方だけが違う
		{"two flat columns", shadeBy(size, size, func(x, _ int) int { return 100 + max(x%3-1, 0)*50 }), false},
		{"three flat columns", shadeBy(size, size, func(x, _ int) int { return 100 + max(x%4-2, 0)*50 }), false},
		{"two flat rows", shadeBy(size, size, func(_, y int) int { return 100 + max(y%3-1, 0)*50 }), false},
		{"three flat rows", shadeBy(size, size, func(_, y int) int { return 100 + max(y%4-2, 0)*50 }), false},
		{"two different columns", shadeBy(2, size, func(x, _ int) int { return 100 + x*50 }), false},
		{"two different rows", shadeBy(size, 2, func(_, y int) int { return 100 + y*50 }), false},
		{"small tone on white", shadeBy(size, size, func(x, y int) int {
			if x < 5 && y < 5 {
				return 150
			}
			return 255
		}), false},
		{"blurred line", shade(40, 40, func(x, y float64) bool { return math.Abs(x-y) < 2 }), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := mustTrace(t, tt.in).Toned; got != tt.want {
				t.Errorf("Toned = %t, want %t", got, tt.want)
			}
		})
	}
}

const paintHeight = 20

func paint(width int, color func(x, y int) rgb) trace.Image {
	const height = paintHeight
	img := trace.Image{Width: width, Height: height}
	for i := range width * height {
		c := color(i%width, i/width)
		img.Light = append(img.Light, min(c[0], c[1], c[2]))
		img.Colors = append(img.Colors, trace.NewColor(c[0], c[1], c[2]))
	}
	return img
}

// 幅 10 で塗ると、白でない 199 画素のうち黒の面は 2 画素になる
func twoFlatPixels(x, y int) rgb {
	switch {
	case x >= 7 && y >= paintHeight-2:
		return rgb{}
	case x+y == 0:
		return rgb{255, 255, 255}
	default:
		return rgb{255, 220, 0}
	}
}

func TestTraceTonedColors(t *testing.T) {
	t.Parallel()
	const size = paintHeight
	var (
		white, black = rgb{255, 255, 255}, rgb{}
		yellow       = rgb{255, 220, 0}
		red          = rgb{231, 76, 60}
		pure         = rgb{255, 0, 0}
		gray         = rgb{100, 100, 100}
		dim          = rgb{72, 72, 72}
	)
	// 左から columns 列だけ別の色にする
	split := func(left, right rgb, columns int) trace.Image {
		return paint(size, func(x, _ int) rgb {
			if x < columns {
				return left
			}
			return right
		})
	}
	// 右下の角に w×h の四角を置く
	corner := func(back, front rgb, w, h int) trace.Image {
		return paint(size, func(x, y int) rgb {
			if x >= size-w && y >= size-h {
				return front
			}
			return back
		})
	}
	// 離れた 1 画素を count 個置く
	scattered := func(back, front rgb, count int) trace.Image {
		return paint(size, func(x, y int) rgb {
			if x%3 == 1 && y%3 == 1 && x/3+y/3*7 < count {
				return front
			}
			return back
		})
	}
	bars := func(colors ...rgb) trace.Image {
		return paint(len(colors), func(x, _ int) rgb { return colors[x] })
	}
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"yellow", split(yellow, yellow, 0), false},
		{"yellow on white", split(yellow, white, 9), false},
		{"yellow and black", split(yellow, black, 10), true},
		{"a hundredth in black on yellow", corner(yellow, black, 2, 2), false},
		{"more than a hundredth in black on yellow", corner(yellow, black, 5, 1), true},
		{"red and orange", split(red, rgb{230, 126, 34}, 10), true},
		{"blue and green", split(rgb{52, 152, 219}, rgb{46, 204, 113}, 10), true},
		{"black and navy", split(black, rgb{0, 0, 96}, 10), true},
		{"similar blues", split(rgb{52, 152, 219}, rgb{60, 140, 210}, 10), false},
		{"black and nearly black", split(black, rgb{20, 30, 40}, 10), false},
		{"two pastels", split(rgb{255, 209, 220}, rgb{200, 240, 220}, 10), true},
		{"similar pastels", split(rgb{255, 209, 220}, rgb{250, 212, 226}, 10), false},
		{"pastel and a paler one", split(rgb{209, 209, 209}, rgb{232, 232, 232}, 10), true},

		// 色みだけが薄まった画素
		{"weaker red", split(red, rgb{181, 104, 96}, 10), false},
		{"red and gray as light", split(red, rgb{121, 121, 121}, 10), false},
		{"red and lighter gray", split(red, rgb{200, 200, 200}, 10), true},
		{"red and lighter red", split(pure, rgb{255, 128, 128}, 10), true},
		{"a tenth in lighter red", split(rgb{255, 120, 120}, pure, 3), false},

		{"scattered twentieth", scattered(yellow, rgb{60, 60, 255}, 20), false},
		{"more than a scattered twentieth", scattered(yellow, rgb{60, 60, 255}, 21), true},

		{"a hundredth in black on gray", corner(gray, black, 3, 3), false},
		{"more than a hundredth in black on gray", corner(gray, black, 4, 3), true},
		// 面が半分に満たなければ、濃い所はぼけた線の芯とみなす
		{"dark core of a blurred line", bars(gray, gray, gray, gray, black, black, black, rgb{200, 200, 200}, gray,
			rgb{200, 200, 200}, gray, rgb{200, 200, 200}, gray, rgb{200, 200, 200}, gray), false},

		// 白い背景につく、JPEG の雑音の色。散らばっていれば数えない
		{"scattered nearly white tint", scattered(pure, rgb{255, 255, 192}, 40), false},
		{"scattered tint", scattered(pure, rgb{255, 255, 191}, 40), true},
		{"flat nearly white tint", split(pure, rgb{255, 255, 192}, 10), true},
		{"nearly white gray", split(pure, rgb{230, 230, 230}, 10), true},

		// 灰色の 5 列・明るい灰色の 4 列・黒の 4 列の面と、同じ灰色の細い線
		{"a little lighter and a little darker", bars(slices.Concat(
			slices.Repeat([]rgb{dim}, 5), slices.Repeat([]rgb{{120, 120, 120}}, 4), slices.Repeat([]rgb{black}, 4),
			slices.Repeat([]rgb{white, dim}, 17),
		)...), true},
		// 白でない 20 列のうち、面はちょうど半分の 10 列
		{"dark core where half is flat", bars(slices.Concat(
			slices.Repeat([]rgb{dim}, 10), slices.Repeat([]rgb{black}, 3), slices.Repeat([]rgb{white, dim}, 7),
		)...), false},
		{"just over a hundredth in black", paint(10, twoFlatPixels), true},

		{"only thin lines in one color", paint(size, func(x, _ int) rgb { return []rgb{red, white}[x%2] }), false},
		{"only thin lines in two colors", paint(size, func(x, _ int) rgb {
			return []rgb{red, white, {52, 152, 219}, white}[x%4]
		}), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := mustTrace(t, tt.in).Toned; got != tt.want {
				t.Errorf("Toned = %t, want %t", got, tt.want)
			}
		})
	}
}

// 隣との差がいちばん濃い所の 1/8 に届かなければ面とみなす
func TestCountFlat(t *testing.T) {
	t.Parallel()
	tests := []struct {
		deepest, step, want int
	}{
		{1, 0, 2}, {1, 1, 0},
		{8, 0, 2}, {8, 1, 0},
		{9, 1, 2}, {9, 2, 0},
		{248, 30, 2}, {248, 31, 0},
		{249, 31, 2}, {249, 32, 0},
		{255, 31, 2}, {255, 32, 0},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d by %d", tt.deepest, tt.step), func(t *testing.T) {
			t.Parallel()
			img := shadeBy(2, 1, func(x, _ int) int { return x * tt.step })
			if got := trace.CountFlat(img, tt.deepest); got != tt.want {
				t.Errorf("flat = %d, want %d", got, tt.want)
			}
		})
	}
}

// 7×7 の中の 1 画素だけ色が違う
func TestIsFlat(t *testing.T) {
	t.Parallel()
	const last = 6
	tests := []struct {
		name                string
		x, y, reach, ox, oy int
		want                bool
	}{
		{"first row", 3, 1, 1, 3, 0, false},
		{"first column", 1, 3, 1, 0, 3, false},
		{"last row", 3, last - 1, 1, 3, last, false},
		{"last column", last - 1, 3, 1, last, 3, false},
		{"last row from itself", 3, last, 1, 2, last, false},
		{"last column from itself", last, 3, 1, last, 2, false},
		{"corner of the reach", 3, 3, 2, 5, 5, false},
		{"other corner of the reach", 3, 3, 2, 1, 1, false},
		{"right of the reach", 3, 3, 2, last, 3, true},
		{"left of the reach", 3, 3, 2, 0, 3, true},
		{"below the reach", 3, 3, 2, 3, last, true},
		{"above the reach", 3, 3, 2, 3, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			img := shadeBy(last+1, last+1, func(x, y int) int {
				if x == tt.ox && y == tt.oy {
					return 101
				}
				return 100
			})
			if got := trace.IsFlat(img, tt.x, tt.y, tt.reach); got != tt.want {
				t.Errorf("flat = %t, want %t", got, tt.want)
			}
		})
	}
}

// 黒で囲んだ淡い四角の、左上の 1 画素だけを少し変える
func TestLosesPale(t *testing.T) {
	t.Parallel()
	const (
		// 広い見方では真ん中の 1 画素だけが、狭い見方では 9 画素が面になる 1 辺
		wide = 5
		// 狭い見方で真ん中の 1 画素だけが面になる 1 辺
		narrow = 3
	)
	pale := func(side, light, lightStep, colorStep int) trace.Image {
		img := trace.Image{Width: side + 2, Height: side + 2}
		for i := range img.Width * img.Height {
			x, y := i%img.Width, i/img.Width
			l, c := 0, 0
			if min(x, y) > 0 && max(x, y) <= side {
				l, c = light, 160
			}
			if x == 1 && y == 1 {
				l, c = l+lightStep, c+colorStep*8
			}
			img.Light = append(img.Light, uint8(l&0xff))
			img.Colors = append(img.Colors, trace.NewColor(uint8(c&0xff), 160, 160))
		}
		return img
	}
	tests := []struct {
		name           string
		in             trace.Image
		deepest, total int
		want           bool
	}{
		{"wide under the share", pale(wide, 200, 0, 0), 255, 199, true},
		{"wide at the share", pale(wide, 200, 0, 0), 255, 200, false},
		{"wide at the light limit", pale(wide, 200, 8, 0), 255, 199, true},
		{"wide over the light limit", pale(wide, 200, 9, 0), 255, 199, false},
		{"wide at the color limit", pale(wide, 200, 0, 2), 255, 199, true},
		{"wide over the color limit", pale(wide, 200, 0, 3), 255, 199, false},
		{"narrow under the share", pale(narrow, 200, 0, 0), 255, 19, true},
		{"narrow at the share", pale(narrow, 200, 0, 0), 255, 20, false},
		{"narrow at the light limit", pale(narrow, 200, 4, 0), 255, 19, true},
		{"narrow over the light limit", pale(narrow, 200, 5, 0), 255, 19, false},
		{"narrow at the color limit", pale(narrow, 200, 0, 1), 255, 19, true},
		{"narrow over the color limit", pale(narrow, 200, 0, 2), 255, 19, false},
		{"darkest that is lost", pale(wide, 128, 0, 0), 255, 100, true},
		{"lightest that is raised", pale(wide, 127, 0, 0), 255, 100, false},
		{"half of a pale peak", pale(wide, 205, 0, 0), 100, 100, false},
		{"under half of a pale peak", pale(wide, 206, 0, 0), 100, 100, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := trace.LosesPale(tt.in, tt.deepest, tt.total); got != tt.want {
				t.Errorf("loses = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestMainColor(t *testing.T) {
	t.Parallel()
	level := func(v uint8) trace.Color { return trace.NewColor(v, v, v) }
	// 濃さは 248・128・120・88
	black, middle, light, pale := level(0), level(120), level(128), level(160)
	tests := []struct {
		name   string
		colors []trace.Color
		peak   int
		want   trace.Color
		ok     bool
	}{
		{"no pixels", nil, 255, 0, false},
		{"one pixel", []trace.Color{middle}, 255, middle, true},
		{"most", []trace.Color{black, middle, middle}, 255, middle, true},
		{"first of as many", []trace.Color{middle, black}, 255, black, true},
		{"half the peak", []trace.Color{middle}, 256, middle, true},
		{"under half the peak", []trace.Color{middle}, 257, 0, false},
		{"pale ones are more", []trace.Color{black, light, light, pale, pale, pale}, 255, black, true},
		{"only pale", []trace.Color{pale}, 255, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, ok := trace.MostRaised(tt.colors, tt.peak); got != tt.want || ok != tt.ok {
				t.Errorf("main = %#x, %t, want %#x, %t", got, ok, tt.want, tt.ok)
			}
		})
	}
}

// 許容のすぐ内と外の色。FMA で値がわずかに変わっても結果が変わらない組を選んである
func TestCountTones(t *testing.T) {
	t.Parallel()
	same, lighter := trace.Tally{Total: 1}, trace.Tally{Total: 1, Lighter: 1}
	darker, others := trace.Tally{Total: 1, Darker: 1}, trace.Tally{Total: 1, Others: 1}
	level := func(v uint8) rgb { return rgb{v, v, v} }
	tests := []struct {
		name    string
		most    rgb
		deepest int
		colors  []rgb
		want    trace.Tally
	}{
		{"as dark as allowed", level(120), 255, []rgb{{144, 8, 96}}, same},
		{"too dark", level(128), 255, []rgb{{128, 8, 192}}, darker},
		{"too dark for a light main", level(168), 255, []rgb{{0, 88, 248}}, darker},
		{"a little darker in a paler picture", level(120), 188, []rgb{level(104)}, same},
		{"as dark as allowed in a paler picture", level(120), 188, []rgb{level(80)}, same},
		{"too dark in a paler picture", level(120), 188, []rgb{level(72)}, darker},
		{"as light as allowed", rgb{224, 224, 96}, 255, []rgb{level(224)}, same},
		{"too light", level(200), 186, []rgb{level(216)}, lighter},

		{"hue as far as allowed", rgb{40, 40, 224}, 244, []rgb{{40, 96, 232}}, same},
		{"hue too far", rgb{136, 112, 192}, 255, []rgb{{24, 8, 24}}, others},
		{"hue as far as allowed in a pale picture", rgb{120, 112, 160}, 141, []rgb{{120, 136, 232}}, same},
		{"hue too far in a pale picture", rgb{136, 120, 152}, 149, []rgb{{208, 160, 192}}, others},
		{"hue too far in a paler picture", level(136), 166, []rgb{{160, 152, 120}}, others},
		{"opposite hue", rgb{168, 128, 176}, 252, []rgb{{152, 120, 16}}, same},
		{"hue off in red", rgb{0, 136, 8}, 255, []rgb{{48, 128, 120}}, others},

		{"nearly white gray", level(64), 196, []rgb{{216, 224, 232}}, lighter},
		{"white gray", level(112), 255, []rgb{level(240)}, lighter},
		{"nearly white tint", rgb{96, 32, 88}, 253, []rgb{{200, 216, 216}}, same},
		{"quarter as deep", rgb{56, 24, 48}, 224, []rgb{{232, 192, 216}}, lighter},
		{"faintest hue that counts", rgb{168, 120, 112}, 255, []rgb{{64, 48, 48}}, darker},

		// 違う色も、同じ組なら足す
		{"several of each", level(128), 255, []rgb{
			level(128), level(200), level(208), level(208), level(0), level(8), {0, 255, 0}, {0, 255, 255}, {255, 255, 0},
		}, trace.Tally{Total: 9, Lighter: 3, Darker: 2, Others: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var colors []trace.Color
			for _, c := range tt.colors {
				colors = append(colors, trace.NewColor(c[0], c[1], c[2]))
			}
			got := trace.CountTones(trace.NewColor(tt.most[0], tt.most[1], tt.most[2]), tt.deepest, colors)
			if got != tt.want {
				t.Errorf("tally = %+v, want %+v", got, tt.want)
			}
		})
	}
}

const drawWidth, drawHeight = 200, 100

// 左上が (x0, 10) で 1 辺が side の四角
type square struct {
	x0, side int
	color    rgb
}

func (s square) contains(x, y int) bool {
	return x >= s.x0 && x < s.x0+s.side && y >= 10 && y < 10+s.side
}

// 白地に四角を並べる
func draw(squares ...square) trace.Image {
	img := trace.Image{Width: drawWidth, Height: drawHeight}
	for i := range drawWidth * drawHeight {
		c := rgb{255, 255, 255}
		for _, s := range squares {
			if s.contains(i%drawWidth, i/drawWidth) {
				c = s.color
			}
		}
		img.Light = append(img.Light, min(c[0], c[1], c[2]))
		img.Colors = append(img.Colors, trace.NewColor(c[0], c[1], c[2]))
	}
	return img
}

// 濃い色に合わせて盛り上がらなくなった淡い色は、面で塗ってあれば警告する
func TestTraceLosesPale(t *testing.T) {
	t.Parallel()
	black := rgb{}
	// 淡い色の 80×80 と、黒の 40×40
	pair := func(pale rgb) trace.Image { return draw(square{10, 80, pale}, square{120, 40, black}) }
	pink := rgb{255, 209, 220}
	// 黒の 80×80 と、淡い色の四角。周りの 2 画素を除いた分を面に数える
	small := func(side int) trace.Image { return draw(square{10, 80, black}, square{120, side, pink}) }
	// 黒の 40×40 の右に、淡い色と白の列を交互に置く
	stripes := func(pale, step int) trace.Image {
		img := draw(square{10, 40, black})
		for i := range img.Light {
			if x := i % drawWidth; x >= 100 && x%step < pale {
				img.Light[i], img.Colors[i] = pink[1], trace.NewColor(pink[0], pink[1], pink[2])
			}
		}
		return img
	}
	hidden := pair(pink)
	// 淡い色のある左半分だけを見えなくする
	hidden.Alpha = slices.Repeat(slices.Concat(
		slices.Repeat([]uint8{127}, drawWidth/2), slices.Repeat([]uint8{255}, drawWidth/2),
	), drawHeight)
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"pink", pair(pink), true},
		{"cream", pair(rgb{255, 245, 225}), true},
		{"mint", pair(rgb{200, 245, 210}), true},
		{"lavender", pair(rgb{220, 208, 255}), true},
		{"darkest lost", pair(rgb{255, 128, 255}), true},
		{"lightest that is not white", pair(rgb{255, 255, 239}), true},
		{"darkest white", pair(rgb{255, 255, 240}), false},
		{"hidden", hidden, false},
		{"only pale", draw(square{10, 80, pink}), false},
		{"pale with dirt", draw(square{10, 80, pink}, square{120, 3, black}), false},
		{"pale with a dark mark", draw(square{10, 80, pink}, square{120, 4, black}), true},
		// (9-4)² は 6,481 画素の 1/200 に届かず、(10-4)² は 6,500 画素の 1/200 を超える
		{"small mark", small(9), false},
		{"larger mark", small(10), true},
		{"lines of three pixels", stripes(3, 6), true},
		{"lines of two pixels", stripes(2, 6), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := mustTrace(t, tt.in).Toned; got != tt.want {
				t.Errorf("Toned = %t, want %t", got, tt.want)
			}
		})
	}
}
