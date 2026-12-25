package trace_test

import (
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

// 灰色の四角。範囲は画素の番号で、終わりは含まない
type block struct{ x0, y0, x1, y1, luma int }

func blocks(width, height, back int, over ...block) trace.Image {
	return shadeBy(width, height, func(x, y int) int {
		luma := back
		for _, b := range over {
			if b.x0 <= x && x < b.x1 && b.y0 <= y && y < b.y1 {
				luma = b.luma
			}
		}
		return luma
	})
}

func fade(img trace.Image, i int, alpha uint8) trace.Image {
	img.Alpha = slices.Repeat([]uint8{255}, len(img.Light))
	img.Alpha[i] = alpha
	return img
}

// ふちがほぼ 1 色のときだけ、その色と違う所を盛り上げる
func TestTraceBackground(t *testing.T) {
	t.Parallel()
	const size, middle = 20, 10
	// 背景より明るいので、濃さで分けると背景のほうが盛り上がる
	light := block{6, 6, 14, 14, 200}
	plain := func() trace.Image { return blocks(size, size, 60, light) }
	// 図形の右端の 1 列が半透明
	soft := fade(plain(), 0, 255)
	for y := 6; y < 14; y++ {
		soft.Alpha[y*size+13] = 128
	}
	tests := []struct {
		name string
		in   trace.Image
		want float64
	}{
		{"one color", plain(), 64},
		// 角を 2 度数えて、ふちは 80 画素
		{"shape on a tenth of the rim", blocks(size, size, 60, block{6, 0, 14, 8, 200}), 64},
		{"shape on more than a tenth of the rim", blocks(size, size, 60, block{6, 0, 15, 8, 200}), 400 - 72},
		{"slightly uneven", blocks(size, size, 60, block{19, 0, 20, 20, 75}, light), 64},
		{"uneven", blocks(size, size, 60, block{19, 0, 20, 20, 76}, light), 400 - 64},
		{"two halves", blocks(size, size, 60, block{0, 0, 10, 20, 200}), 200},
		{"darkest white", blocks(size, size, 240, block{6, 6, 14, 14, 255}), 0},
		{"next to white", blocks(size, size, 239, block{6, 6, 14, 14, 255}), 64},
		{"black on gray", blocks(size, size, 200, block{6, 6, 14, 14, 0}), 64},
		{"faintest visible top", fade(plain(), middle, 128), 64},
		{"hidden top", fade(plain(), middle, 127), 400 - 64},
		{"hidden bottom", fade(plain(), size*size-middle, 127), 400 - 64},
		{"hidden left", fade(plain(), size*middle, 127), 400 - 64},
		{"hidden right", fade(plain(), size*middle+size-1, 127), 400 - 64},
		{"translucent side", soft, 60},
		{"hidden pixel in the shape", fade(plain(), size*middle+middle, 0), 64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := area(mustTrace(t, tt.in).Dark); math.Abs(got-tt.want) > 2 {
				t.Errorf("area = %g, want %g", got, tt.want)
			}
		})
	}
}

// 雑音で 1 目盛りずれた色が混じっても、成分ごとの真ん中の値で背景の色が決まる
func TestTraceNoisyBackground(t *testing.T) {
	t.Parallel()
	navy := []rgb{{24, 40, 64}, {32, 40, 64}, {24, 48, 64}, {24, 40, 72}}
	tests := []struct {
		name  string
		front rgb
	}{
		{"red", rgb{232, 93, 74}},
		{"green", rgb{24, 160, 64}},
		{"blue", rgb{24, 40, 184}},
		{"black", rgb{}},
		{"white", rgb{255, 255, 255}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, paint(20, func(x, y int) rgb {
				if min(x, y) >= 6 && max(x, y) < 14 {
					return tt.front
				}
				return navy[(x+y*3)%len(navy)]
			}))
			if a := area(got.Dark); math.Abs(a-64) > 2 || got.Toned {
				t.Errorf("area = %g, Toned = %t, want 64 and false", a, got.Toned)
			}
		})
	}
}

// 色の差は、成分ごとの差をまとめて見る
func TestTraceColorDistance(t *testing.T) {
	t.Parallel()
	const all, square = 400, 64
	tests := []struct {
		name  string
		front rgb
		want  float64
		toned bool
	}{
		{"red by one step", rgb{72, 64, 64}, all, false},
		{"red and green by one step", rgb{72, 72, 64}, all, true},
		{"green and blue by one step", rgb{64, 56, 72}, all, true},
		{"red by two steps", rgb{80, 64, 64}, square, false},
		{"green by two steps", rgb{64, 48, 64}, square, false},
		{"blue by two steps", rgb{64, 64, 80}, square, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, paint(20, func(x, y int) rgb {
				if min(x, y) >= 6 && max(x, y) < 14 {
					return tt.front
				}
				return rgb{64, 64, 64}
			}))
			if a := area(got.Dark); math.Abs(a-tt.want) > 2 || got.Toned != tt.toned {
				t.Errorf("area = %g, Toned = %t, want %g, %t", a, got.Toned, tt.want, tt.toned)
			}
		})
	}
}

// 背景との差が小さい面は、はっきり違う面があれば残して知らせる。何も残らなければ、濃さで分ける
func TestTraceFaint(t *testing.T) {
	t.Parallel()
	const back, side = 60, 20
	pair := func(faint, strong int) trace.Image {
		return blocks(80, 40, back, block{10, 10, 30, 30, back + faint}, block{50, 10, 70, 30, back + strong})
	}
	dirty := pair(16, 0)
	dirty.Light[0] = 255
	const all = 80 * 40
	tests := []struct {
		name  string
		in    trace.Image
		want  float64
		toned bool
	}{
		{"one color", pair(0, 0), all, false},
		{"too close to see", pair(5, 0), all, false},
		{"too close to raise", pair(6, 0), all, true},
		{"closest not raised", pair(8, 0), all, true},
		{"closest raised", pair(9, 0), side * side, false},
		{"close with dirt", dirty, side * side, false},
		{"darker", pair(-20, 0), side * side, false},
		{"under half of the other", pair(19, 40), side * side, true},
		{"half of the other", pair(20, 40), 2 * side * side, false},
		{"under half of an odd one", pair(20, 41), side * side, true},
		{"over half of an odd one", pair(21, 41), 2 * side * side, false},
		{"under the limit", pair(31, 190), side * side, true},
		{"at the limit", pair(32, 190), 2 * side * side, false},
		{"unseen next to a strong one", pair(8, 190), side * side, false},
		{"faintest next to a strong one", pair(9, 190), side * side, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, tt.in)
			if a := area(got.Dark); math.Abs(a-tt.want) > 5 || got.Toned != tt.toned {
				t.Errorf("area = %g, Toned = %t, want %g, %t", a, got.Toned, tt.want, tt.toned)
			}
		})
	}
}

// 盛り上がらない面は、縁の 2 画素を除いた広さが、背景と違う画素の 1/200 を超えたら知らせる
func TestTraceLosesFaint(t *testing.T) {
	t.Parallel()
	// 幅 strong×高さ 40 のはっきり違う面と、width×height の淡い面
	in := func(strong, width, height int) trace.Image {
		return blocks(100, 60, 60, block{5, 5, 5 + strong, 45, 250}, block{70, 10, 70 + width, 10 + height, 80})
	}
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		// 9 画素の面と、1,769 画素と 1,809 画素の 1/200
		{"over the share", in(43, 7, 7), true},
		{"at the share", in(44, 7, 7), false},
		{"thin row", in(5, 25, 4), false},
		{"wide enough row", in(5, 25, 5), true},
		{"thin column", in(5, 4, 25), false},
		{"wide enough column", in(5, 5, 25), true},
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

// 背景に近い色でも遠い色でも、縁はぼかしの中間に来る
func TestTraceEdgesOnColor(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name        string
		back, front int
	}{
		{"white on black", 0, 255},
		{"black on light gray", 230, 0},
		{"far", 60, 255},
		{"near", 60, 100},
		{"darker", 128, 60},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, s := range shapes() {
				// 画像の縁を切る形では、ふちが 1 色にならない
				if s.name == "thin slope" {
					continue
				}
				img := shade(s.width, s.height, s.inside)
				for i, v := range img.Light {
					img.Light[i] = uint8((tt.back*int(v) + tt.front*(255-int(v)) + 127) / 255 & 0xff)
				}
				checkShape(t, s, mustTrace(t, img).Dark, .3, .05)
			}
		})
	}
}

// 1 枚の中に近い色と遠い色があっても、どちらも太さが変わらない
func TestTraceMixedColors(t *testing.T) {
	t.Parallel()
	const back, r = 60, 10.3
	img := shade(60, 30, func(x, y float64) bool { return min(math.Hypot(x-15, y-15), math.Hypot(x-45, y-15)) < r })
	for i, v := range img.Light {
		front := 95
		if i%60 >= 30 {
			front = 255
		}
		img.Light[i] = uint8((back*int(v) + front*(255-int(v)) + 127) / 255 & 0xff)
	}
	got := mustTrace(t, img).Dark
	if len(got) != 2 {
		t.Fatalf("rings = %v, want two", got)
	}
	for _, ring := range got {
		if a, want := area([]outline.Ring{ring}), math.Pi*r*r; math.Abs(a-want) > want*.02 {
			t.Errorf("area = %g, want %g", a, want)
		}
	}
}

func TestTraceNextToEachOther(t *testing.T) {
	t.Parallel()
	const back, near, far = 60, 100, 250
	outlined := func(width int) trace.Image {
		return blocks(50, 50, back, block{15 - width, 15 - width, 35 + width, 35 + width, near}, block{15, 15, 35, 35, far})
	}
	// 境目がぼけた 2 色
	blurred := blocks(50, 50, back, block{10, 10, 25, 40, near}, block{25, 10, 26, 40, 175}, block{26, 10, 40, 40, far})
	tests := []struct {
		name string
		in   trace.Image
		want float64
	}{
		{"two colors", blocks(50, 50, back, block{10, 10, 25, 40, near}, block{25, 10, 40, 40, far}), 30 * 30},
		{"two colors with a blurred border", blurred, 30 * 30},
		// 縁の汚れとみなす
		{"thin outline", outlined(1), 20 * 20},
		{"thickest outline left out", outlined(2), 20 * 20},
		{"thinnest outline raised", outlined(3), 26 * 26},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, tt.in).Dark
			if a := area(got); len(got) != 1 || math.Abs(a-tt.want) > 12 {
				t.Errorf("area = %g, want %g in one ring: %v", a, tt.want, got)
			}
		})
	}
}

func TestEdge(t *testing.T) {
	t.Parallel()
	const width, center, limit = 7, 3*7 + 3, 20
	// 7×7 を own で埋め、中心からの位置が at の画素を other にする
	around := func(own, other uint8, at ...int) []uint8 {
		out := slices.Repeat([]uint8{own}, width*width)
		for _, d := range at {
			out[center+d] = other
		}
		return out
	}
	// 中心の右隣を next にし、2 つ右を背景にする
	beside := func(next uint8) []uint8 {
		out := around(48, next, 1)
		out[center+2] = 0
		return out
	}
	// 中心のすぐ隣を 35 にして、面でなくす
	rough := func(at, other int) []uint8 {
		out := around(50, 35, 1)
		out[center+at] = uint8(other & 0xff)
		return out
	}
	lit := func(at int) []uint8 {
		out := around(50, 0, 1)
		out[center+at] = 201
		return out
	}
	tests := []struct {
		name string
		in   []uint8
		i    int
		want int
	}{
		{"flat", around(50, 50), center, limit},
		{"an eighth lower", beside(42), center, limit},
		{"more than an eighth lower", beside(41), center, 24},
		{"an eighth higher", beside(54), center, limit},
		{"more than an eighth higher", beside(55), center, 28},
		{"lowest just under the limit", rough(-2, 19), center, 25},
		{"lowest at the limit", rough(-2, 20), center, limit},
		{"background above", rough(-2*width, 0), center, 25},
		{"background below", rough(2*width, 0), center, 25},
		{"background to the right", rough(2, 0), center, 25},
		{"background too far away", rough(3, 0), center, limit},
		{"shape to the left", lit(-2), center, 101},
		{"shape above", lit(-2 * width), center, 101},
		{"shape below", lit(2 * width), center, 101},
		{"shape in the corner", lit(2*width + 2), center, 101},
		{"shape too far to the left", lit(-3), center, 25},
		{"shape too far below", lit(3 * width), center, 25},
		{"highest at the limit", around(0, 20, 1), center, 10},
		{"highest under the limit", around(0, 19, 1), center, limit},
		{"first pixel", around(50, 0, 1-center), 0, 25},
		{"next to the first column", around(50, 0, -3), center - 2, 25},
		{"next to the last column", around(50, 0, 3), center + 2, 25},
		{"last pixel", around(50, 0, center-1), 2 * center, 25},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := trace.Edge(tt.in, width, tt.i, limit); got != tt.want {
				t.Errorf("edge = %d, want %d", got, tt.want)
			}
		})
	}
}

// 4 画素かけてぼけた縁でも、真ん中に置く
func TestTraceBlurredEdge(t *testing.T) {
	t.Parallel()
	ramp := []int{85, 135, 185, 235}
	got := area(mustTrace(t, shadeBy(40, 40, func(x, y int) int {
		d := min(x, y, 39-x, 39-y) - 8
		switch {
		case d < 0:
			return 60
		case d < len(ramp):
			return ramp[d]
		default:
			return 255
		}
	})).Dark)
	if want := 20.0 * 20; math.Abs(got-want) > 16 {
		t.Errorf("area = %g, want %g", got, want)
	}
}
