package trace_test

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

func white() rgb { return shadeOf(255) }

func navy() rgb { return rgb{24, 40, 64} }

func red() rgb { return rgb{232, 96, 72} }

func shadeOf(luma uint8) rgb { return rgb{luma, luma, luma} }

// 色の付いた四角。終わりの座標は含まない
type patch struct {
	x0, y0, x1, y1 int
	color          rgb
}

func scene(width, height int, back rgb, over ...patch) trace.Image {
	img := trace.Image{Width: width, Height: height}
	for i := range width * height {
		c := back
		for _, p := range over {
			if x, y := i%width, i/width; p.x0 <= x && x < p.x1 && p.y0 <= y && y < p.y1 {
				c = p.color
			}
		}
		img.Light = append(img.Light, min(c[0], c[1], c[2]))
		img.Colors = append(img.Colors, trace.NewColor(c[0], c[1], c[2]))
	}
	return img
}

// 四角の中の不透明度を変える
func fade(img trace.Image, x0, y0, x1, y1 int, alpha uint8) trace.Image {
	if img.Alpha == nil {
		img.Alpha = slices.Repeat([]uint8{255}, len(img.Light))
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			img.Alpha[y*img.Width+x] = alpha
		}
	}
	return img
}

type result struct {
	area          float64
	toned, specks bool
}

func resultOf(t *testing.T, by func(trace.Image, int) (trace.Shapes, error), img trace.Image) result {
	t.Helper()
	got, err := by(img, plenty)
	if err != nil {
		t.Fatal(err)
	}
	return result{area: area(got.Dark), toned: got.Toned, specks: got.Specks}
}

func (r result) near(want result, slack float64) bool {
	return math.Abs(r.area-want.area) <= slack && r.toned == want.toned && r.specks == want.specks
}

// 同じ絵の、3 つの見方での結果
func TestAreas(t *testing.T) {
	t.Parallel()
	const size, all = 100, 10000
	square := patch{30, 30, 70, 70, white()}
	framed := func(width int, over ...patch) trace.Image {
		inside := patch{width, width, size - width, size - width, white()}
		return scene(size, size, navy(), append([]patch{inside}, over...)...)
	}
	black := patch{30, 30, 70, 70, rgb{}}
	clearly := func(over ...patch) trace.Image {
		img := scene(size, size, white(), over...)
		for _, v := range img.Light {
			img.Alpha = append(img.Alpha, map[bool]uint8{false: 255}[v == 255])
		}
		return img
	}
	border := []patch{
		{0, 0, size, 4, rgb{}}, {0, size - 4, size, size, rgb{}},
		{0, 0, 4, size, rgb{}}, {size - 4, 0, size, size, rgb{}},
	}
	tests := []struct {
		name                  string
		in                    trace.Image
		auto, dark, different result
	}{
		{
			"white on navy", scene(size, size, navy(), square),
			result{area: 1600}, result{area: all - 1600}, result{area: 1600},
		},
		{
			"black on white", scene(size, size, white(), black),
			result{area: 1600}, result{area: 1600}, result{area: 1600},
		},
		{
			"two colors apart on navy", scene(size, size, navy(), patch{10, 10, 40, 40, red()}, patch{60, 60, 90, 90, white()}),
			result{area: 1800, toned: true}, result{area: all - 900, toned: true}, result{area: 1800, toned: true},
		},
		{
			"button with letters", scene(size, size, navy(), patch{10, 20, 90, 80, red()}, patch{30, 45, 70, 46, white()}),
			result{area: 4800, toned: true}, result{area: all - 40, toned: true}, result{area: 4800, toned: true},
		},
		{
			// 紺と白の中間の色は、ぼけた縁と同じ色になる
			"letters between navy and white",
			scene(size, size, navy(), patch{10, 20, 90, 80, white()}, patch{30, 45, 70, 50, rgb{136, 144, 160}}),
			result{area: 4800, toned: true}, result{area: all - 4800, toned: true}, result{area: 4800, toned: true},
		},
		{
			"frame of a pixel", framed(1, black),
			result{area: 2000}, result{area: 2000}, result{area: 8080, toned: true},
		},
		{
			"frame of three pixels", framed(3, black),
			result{area: 2760}, result{area: 2760}, result{area: 7310, toned: true},
		},
		{
			"frame with a heading", framed(2, patch{0, 0, size, 20, navy()}),
			result{area: 2510}, result{area: 2510}, result{area: 7490},
		},
		{
			"black frame on nothing", clearly(border...),
			result{area: 1540}, result{area: 1540}, result{specks: true},
		},
		{
			"black on nothing", clearly(black),
			result{area: 1600}, result{area: 1600}, result{area: 1600},
		},
		{
			"one color", scene(size, size, navy()),
			result{area: all}, result{area: all}, result{specks: true},
		},
		{
			"slightly different", scene(size, size, navy(), patch{30, 30, 70, 70, rgb{40, 48, 72}}),
			result{area: all, toned: true}, result{area: all}, result{specks: true},
		},
		{
			"only a grain", scene(1000, 1000, navy(), patch{300, 300, 304, 304, white()}),
			result{area: 1000 * 1000}, result{area: 1000 * 1000}, result{specks: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, way := range []struct {
				name string
				by   func(trace.Image, int) (trace.Shapes, error)
				want result
			}{{"auto", trace.Auto, tt.auto}, {"dark", trace.Trace, tt.dark}, {"different", trace.Different, tt.different}} {
				if got := resultOf(t, way.by, tt.in); !got.near(way.want, 30) {
					t.Errorf("%s = %+v, want %+v", way.name, got, way.want)
				}
			}
		})
	}
}

// ふちの色を背景とみなすかの境目。みなせば四角だけ、みなさなければ四角のほかが盛り上がる
func TestAutoRim(t *testing.T) {
	t.Parallel()
	const size = 20
	back := shadeOf(64)
	// 角を 2 度数えて、ふちは 80 画素
	with := func(over ...patch) trace.Image {
		return scene(size, size, back, append([]patch{{6, 6, 14, 14, white()}}, over...)...)
	}
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"one color", with(), true},
		{"a tenth in another color", with(patch{6, 0, 14, 1, white()}), true},
		{"more than a tenth in another color", with(patch{6, 0, 15, 1, white()}), false},
		{"slightly uneven", with(patch{0, 0, size, 1, shadeOf(72)}), true},
		{"uneven", with(patch{0, 0, size, 1, shadeOf(80)}), false},
		{"translucent", fade(with(), 10, 0, 11, 1, 128), true},
		{"hidden at the top", fade(with(), 10, 0, 11, 1, 127), false},
		{"hidden at the bottom", fade(with(), 10, 19, 11, 20, 127), false},
		{"hidden at the left", fade(with(), 0, 10, 1, 11, 127), false},
		{"hidden at the right", fade(with(), 19, 10, 20, 11, 127), false},
		{"hidden inside", fade(with(), 10, 10, 11, 11, 0), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := trace.Auto(tt.in, plenty)
			if err != nil {
				t.Fatal(err)
			}
			if a := area(got.Dark); (a < size*size/4) != tt.want {
				t.Errorf("area = %g, want only the square = %t", a, tt.want)
			}
		})
	}
}

// 白とみなす明るさの境目。白い背景では濃い所だけを見るので、もっと白い四角は出ない
func TestAutoWhite(t *testing.T) {
	t.Parallel()
	light := rgb{200, 255, 255}
	tests := []struct {
		name string
		back rgb
		want bool
	}{
		{"darkest white", rgb{240, 240, 240}, false},
		{"lightest color", rgb{239, 239, 239}, true},
		{"red is low", rgb{232, 255, 255}, true},
		{"green is low", rgb{255, 232, 255}, true},
		{"blue is low", rgb{255, 255, 232}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, ok := trace.Background(scene(20, 20, tt.back, patch{6, 6, 14, 14, light})); ok != tt.want {
				t.Errorf("background = %t, want %t", ok, tt.want)
			}
		})
	}
}

// 絵を囲む枠は、背景とみなさない
func TestAutoFrame(t *testing.T) {
	t.Parallel()
	framed := func(width, height, thick int) trace.Image {
		return scene(width, height, navy(), patch{thick, thick, width - thick, height - thick, white()})
	}
	// 1 画素の枠の絵で、枠が続く所を足す
	notched := func(over ...patch) trace.Image {
		return scene(100, 100, navy(), append([]patch{{1, 1, 99, 99, white()}}, over...)...)
	}
	top, bottom := patch{40, 0, 49, 9, navy()}, patch{40, 91, 49, 100, navy()}
	left, right := patch{0, 40, 9, 49, navy()}, patch{91, 40, 100, 49, navy()}
	short := patch{40, 0, 48, 9, navy()}
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"thinnest", framed(100, 100, 1), false},
		{"a twentieth", framed(100, 100, 5), false},
		{"more than a twentieth", framed(100, 100, 6), true},
		{"three pixels in a small picture", framed(40, 40, 3), false},
		{"four pixels in a small picture", framed(40, 40, 4), true},
		{"four pixels in a larger picture", framed(80, 80, 4), false},
		{"wide", framed(200, 40, 3), false},
		{"wide with a margin", framed(200, 40, 4), true},
		{"tall with a margin", framed(40, 200, 4), true},
		{"thin at the top", scene(100, 100, navy(), patch{6, 5, 94, 94, white()}), false},
		{"thin at the bottom", scene(100, 100, navy(), patch{6, 6, 94, 95, white()}), false},
		{"thin at the left", scene(100, 100, navy(), patch{5, 6, 94, 94, white()}), false},
		{"thin at the right", scene(100, 100, navy(), patch{6, 6, 95, 94, white()}), false},
		// 角を除いた 90 画素の 1/10 で、四辺とも内側へ続く
		{"open on every side", notched(top, bottom, left, right), true},
		{"closed at the top", notched(bottom, left, right), false},
		{"closed at the bottom", notched(top, left, right), false},
		{"closed at the left", notched(top, bottom, right), false},
		{"closed at the right", notched(top, bottom, left), false},
		{"open under a tenth", notched(short, bottom, left, right), false},
		{"heading on every side but the bottom", notched(patch{0, 0, 100, 20, navy()}), false},
		{"smallest", scene(7, 7, navy()), true},
		{"too small", scene(6, 6, navy()), false},
		{"one pixel", scene(1, 1, navy()), false},
		{"one row", scene(100, 1, navy()), false},
		{"one column", scene(1, 100, navy()), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, ok := trace.Background(tt.in); ok != tt.want {
				t.Errorf("background = %t, want %t", ok, tt.want)
			}
		})
	}
}

func TestColorDifference(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		a, b rgb
		want int
	}{
		{"same", navy(), navy(), 0},
		{"one step of red", rgb{72, 64, 64}, rgb{64, 64, 64}, 5},
		{"one step of gray", shadeOf(72), shadeOf(64), 8},
		{"black on navy", rgb{}, navy(), 46},
		{"three different channels", rgb{8, 32, 72}, rgb{32, 16, 64}, 17},
		{"white on black", white(), rgb{}, 248},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := trace.ColorDifference(tt.a, tt.b); got != tt.want {
				t.Errorf("distance = %d, want %d", got, tt.want)
			}
			if got := trace.ColorDifference(tt.b, tt.a); got != tt.want {
				t.Errorf("distance the other way = %d, want %d", got, tt.want)
			}
		})
	}
}

// 背景との差が小さい面を盛り上げるかの境目
func TestDifferentLimit(t *testing.T) {
	t.Parallel()
	// 20×20 の淡い面と濃い面
	pair := func(faint, strong uint8) trace.Image {
		return scene(80, 40, rgb{}, patch{10, 10, 30, 30, shadeOf(faint)}, patch{50, 10, 70, 30, shadeOf(strong)})
	}
	dirty := pair(16, 0)
	dirty.Colors[0], dirty.Light[0] = trace.NewColor(255, 255, 255), 255
	// 境目ちょうどの面は、縁が半画素ほど痩せる
	const side = 400
	tests := []struct {
		name string
		in   trace.Image
		want result
	}{
		{"as good as the background", pair(8, 0), result{specks: true}},
		{"faintest raised", pair(16, 0), result{area: side}},
		{"faint with dirt", dirty, result{area: side}},
		{"faintest next to a strong one", pair(16, 32), result{area: 2 * side}},
		{"half of the other", pair(32, 64), result{area: 2 * side, toned: true}},
		{"under half of the other", pair(32, 80), result{area: side, toned: true}},
		{"under the highest limit", pair(40, 248), result{area: side, toned: true}},
		{"at the highest limit", pair(48, 248), result{area: 2 * side, toned: true}},
		{"unseen next to a strong one", pair(8, 248), result{area: side}},
		{"lost next to a strong one", pair(16, 248), result{area: side, toned: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := resultOf(t, trace.Different, tt.in); !got.near(tt.want, side*.1) {
				t.Errorf("result = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDifferentToned(t *testing.T) {
	t.Parallel()
	const width, height = 120, 100
	button := func(over ...patch) trace.Image {
		return scene(width, height, navy(), append([]patch{{10, 10, 110, 90, red()}}, over...)...)
	}
	between := rgb{128, 64, 64}
	// 赤い面と、幅 columns の白い面
	apart := func(columns int) trace.Image {
		return scene(width, height, navy(), patch{10, 10, 50, 90, red()}, patch{60, 10, 60 + columns, 90, white()})
	}
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"one color", button(), false},
		{"similar", button(patch{60, 10, 110, 90, rgb{232, 144, 72}}), false},
		{"different", button(patch{60, 10, 110, 90, rgb{232, 152, 72}}), true},
		// 汚れとみなすのは 9 画素まで
		{"a speck", button(patch{40, 40, 43, 43, white()}), false},
		{"more than a speck", button(patch{40, 40, 45, 42, white()}), true},
		{"line along the edge", button(patch{11, 10, 12, 90, white()}), false},
		{"line away from the edge", button(patch{12, 10, 13, 90, white()}), true},
		{"line away from the right", button(patch{107, 10, 108, 90, white()}), true},
		{"line along the right", button(patch{108, 10, 109, 90, white()}), false},
		{"line away from the bottom", button(patch{10, 87, 110, 88, white()}), true},
		{"line along the bottom", button(patch{10, 88, 110, 89, white()}), false},
		{"apart", apart(50), true},
		{"narrowest that counts", apart(5), true},
		{"too narrow to count", apart(4), false},
		{"four rows from the top edge", button(patch{0, 0, width, 10, navy()}, patch{0, 1, 50, 5, white()}), false},
		{"four rows from the bottom edge", button(patch{0, 95, 50, 99, white()}), false},
		{"four columns from the left edge", button(patch{1, 0, 5, 50, white()}), false},
		{"four columns from the right edge", button(patch{115, 0, 119, 50, white()}), false},
		{"in the top left corner", button(patch{0, 0, 9, 9, between}), true},
		{"in the bottom right corner", button(patch{111, 91, 120, 100, between}), true},
		{"hidden", fade(button(patch{40, 40, 80, 80, white()}), 40, 40, 80, 80, 127), false},
		{"visible", fade(button(patch{40, 40, 80, 80, white()}), 40, 40, 80, 80, 128), true},
		{"on nothing", fade(scene(width, height, red()), 0, 0, 10, height, 0), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := resultOf(t, trace.Different, tt.in).toned; got != tt.want {
				t.Errorf("Toned = %t, want %t", got, tt.want)
			}
		})
	}
}

// 雑音が境目（48）をまたぐ面は、一部しか盛り上がらないので知らせる
func TestDifferentStraddles(t *testing.T) {
	t.Parallel()
	// 白い面と、low と high を互い違いに置いた幅 width の面
	face := func(width int, low, high uint8) trace.Image {
		img := scene(120, 60, rgb{}, patch{10, 10, 50, 50, white()})
		for y := 10; y < 50; y++ {
			for x := 60; x < 60+width; x++ {
				v := low
				if (x+y)%2 == 0 {
					v = high
				}
				img.Light[y*img.Width+x], img.Colors[y*img.Width+x] = v, trace.NewColor(v, v, v)
			}
		}
		return img
	}
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"just around the limit", face(50, 47, 48), true},
		{"widest noise", face(50, 32, 64), true},
		{"too low", face(50, 24, 64), false},
		{"too high", face(50, 32, 72), false},
		{"narrowest", face(9, 40, 48), true},
		{"too narrow", face(8, 40, 48), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := resultOf(t, trace.Different, tt.in).toned; got != tt.want {
				t.Errorf("Toned = %t, want %t", got, tt.want)
			}
		})
	}
}

// 背景に近い 1 色の図形は、縁が大きくぼけていても、境目をまたぐ面とみなさない
func TestDifferentBlurred(t *testing.T) {
	t.Parallel()
	const size = 100
	tests := []struct {
		name        string
		back, front rgb
	}{
		{"gray on black", rgb{}, shadeOf(40)},
		{"lighter gray on black", rgb{}, shadeOf(56)},
		{"navy on gray", shadeOf(40), rgb{27, 42, 65}},
	}
	for _, tt := range tests {
		for _, wide := range []float64{1, 4, 8, 14} {
			t.Run(fmt.Sprintf("%s over %g pixels", tt.name, wide), func(t *testing.T) {
				t.Parallel()
				img := scene(size, size, tt.back)
				for i := range img.Light {
					depth := 35 - math.Hypot(float64(i%size)+.5-size/2, float64(i/size)+.5-size/2)
					part := min(max(depth/wide+.5, 0), 1)
					var c rgb
					for k := range c {
						c[k] = uint8(math.Round(float64(tt.back[k])*(1-part) + float64(tt.front[k])*part))
					}
					img.Light[i], img.Colors[i] = min(c[0], c[1], c[2]), trace.NewColor(c[0], c[1], c[2])
				}
				if got := resultOf(t, trace.Different, img); got.toned || got.area == 0 {
					t.Errorf("result = %+v, want a shape without a warning", got)
				}
			})
		}
	}
}

// 背景にするのは、ふちでいちばん多い色。透明も 1 色と数える
func TestDifferentBackground(t *testing.T) {
	t.Parallel()
	const size = 40
	square := patch{15, 15, 25, 25, red()}
	split := func(columns int) trace.Image {
		return scene(size, size, navy(), patch{0, 0, columns, size, white()}, square)
	}
	cleared := func(columns int) trace.Image {
		return fade(scene(size, size, navy(), square), 0, 0, columns, size, 0)
	}
	soft := fade(scene(size, size, navy(), square), 0, 0, size, size, 0)
	soft = fade(fade(soft, 10, 10, 30, 30, 255), 29, 10, 30, 30, 128)
	tests := []struct {
		name string
		in   trace.Image
		want float64
	}{
		{"more navy", split(10), 400 + 100},
		{"more white", split(30), 400 + 100},
		{"more of the opaque", cleared(10), 100},
		{"more of the transparent", cleared(30), 400},
		{"soft edge on transparent", soft, 390},
		{"nothing visible", fade(scene(size, size, navy()), 0, 0, size, size, 0), 0},
		{"one pixel", scene(1, 1, navy()), 0},
		{"one row", scene(size, 1, navy(), patch{10, 0, 30, 1, white()}), 20},
		{"one column", scene(1, size, navy(), patch{0, 10, 1, 30, white()}), 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := trace.Different(tt.in, plenty)
			if err != nil {
				t.Fatal(err)
			}
			if a := area(got.Dark); math.Abs(a-tt.want) > 3 || got.Opaque != nil {
				t.Errorf("area = %g, opaque = %v, want %g and none", a, got.Opaque, tt.want)
			}
		})
	}
}

// 長い辺の 1/200 に満たない粒は落とす
func TestDifferentGrain(t *testing.T) {
	t.Parallel()
	grain := func(width, height, w, h int) trace.Image {
		return scene(width, height, navy(), patch{100, 100, 100 + w, 100 + h, red()}, patch{200, 200, 230, 230, red()})
	}
	tests := []struct {
		name  string
		in    trace.Image
		rings int
	}{
		{"largest grain", grain(1000, 300, 4, 4), 1},
		{"smallest shape", grain(1000, 300, 5, 5), 2},
		{"smallest wide shape", grain(1000, 300, 6, 2), 2},
		{"smallest tall shape", grain(1000, 300, 2, 6), 2},
		{"largest grain in a tall picture", grain(300, 1000, 4, 4), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := trace.Different(tt.in, plenty)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Dark) != tt.rings || got.Specks {
				t.Errorf("rings = %v, specks = %t, want %d and false", got.Dark, got.Specks, tt.rings)
			}
		})
	}
}

// 背景と違う色では複雑すぎる絵も、Auto なら濃い所で形にする
func TestTooComplexByBackground(t *testing.T) {
	t.Parallel()
	// 差は大きくても、どちらも濃い
	dots := shadeBy(100, 100, func(x, y int) int {
		if min(x, y) >= 10 && max(x, y) < 90 && max(x%4, y%4) < 2 {
			return 100
		}
		return 0
	})
	tests := []struct {
		name string
		by   func(trace.Image, int) (trace.Shapes, error)
		most int
		err  error
	}{
		{"different", trace.Different, 100, trace.ErrTooComplex},
		{"different with enough points", trace.Different, plenty, nil},
		{"auto", trace.Auto, 100, nil},
		{"auto without points for either", trace.Auto, 3, trace.ErrTooComplex},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := trace.Auto(dots, 100)
			if err != nil || area(got.Dark) < 9990 || !got.Toned {
				t.Errorf("auto = %g, Toned %t, %v, want all of it with a warning", area(got.Dark), got.Toned, err)
			}
			if _, err := tt.by(dots, tt.most); !errors.Is(err, tt.err) {
				t.Errorf("err = %v, want %v", err, tt.err)
			}
		})
	}
}

// 紺 1 色の絵は、弱い雑音があっても板 1 枚になる
func TestAutoNoise(t *testing.T) {
	t.Parallel()
	const size = 400
	for _, noise := range []int{0, 4, 8, 12} {
		t.Run(strconv.Itoa(noise), func(t *testing.T) {
			t.Parallel()
			state := uint32(1)
			jitter := func(v uint8) uint8 {
				state = state*1664525 + 1013904223
				return uint8((int(v) + int(state>>16)%(2*noise+1) - noise) & 0xff)
			}
			img := scene(size, size, navy())
			for i := range img.Light {
				c := rgb{jitter(navy()[0]), jitter(navy()[1]), jitter(navy()[2])}
				img.Light[i], img.Colors[i] = min(c[0], c[1], c[2]), trace.NewColor(c[0], c[1], c[2])
			}
			if got, want := resultOf(t, trace.Auto, img), (result{area: size * size}); !got.near(want, 1) {
				t.Errorf("result = %+v, want %+v", got, want)
			}
		})
	}
}
