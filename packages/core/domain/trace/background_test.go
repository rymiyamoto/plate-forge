package trace_test

import (
	"errors"
	"fmt"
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
			// 背景の色が内側へ続くだけの余白
			const margin = 10
			for _, s := range shapes() {
				img := shade(s.width+2*margin, s.height+2*margin, func(x, y float64) bool {
					return s.inside(x-margin, y-margin)
				})
				got := mustTrace(t, recolor(img, tt.back, tt.front)).Dark
				for _, r := range got {
					for i := range r {
						r[i].X -= margin
						r[i].Y -= margin
					}
				}
				checkShape(t, s, got, .3, .05)
			}
		})
	}
}

// 黒を front に、白を back にする
func recolor(img trace.Image, back, front int) trace.Image {
	for i, v := range img.Light {
		img.Light[i] = uint8((back*int(v) + front*(255-int(v)) + 127) / 255 & 0xff)
	}
	return img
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
	lined := func(gap, width int) trace.Image {
		return blocks(60, 50, back, block{10, 10, 30, 40, far}, block{30 + gap, 10, 30 + gap + width, 40, 120})
	}
	tests := []struct {
		name  string
		in    trace.Image
		want  float64
		rings int
	}{
		{"two colors", blocks(50, 50, back, block{10, 10, 25, 40, near}, block{25, 10, 40, 40, far}), 30 * 30, 1},
		{
			"two colors with a blurred border",
			blocks(50, 50, back, block{10, 10, 25, 40, near}, block{25, 10, 26, 40, 175}, block{26, 10, 40, 40, far}),
			30 * 30, 1,
		},
		// 縁の汚れとみなす
		{"thin outline", outlined(1), 20 * 20, 1},
		{"thickest outline left out", outlined(2), 20 * 20, 1},
		{"thinnest outline raised", outlined(3), 26 * 26, 1},
		// 背景をはさめば、近くても別の図形
		{"thinnest line one pixel away", lined(1, 1), 21 * 30, 2},
		{"thin line one pixel away", lined(1, 2), 22 * 30, 2},
		{"line one pixel away", lined(1, 3), 23 * 30, 2},
		{"thin line two pixels away", lined(2, 1), 21 * 30, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, tt.in).Dark
			if a := area(got); len(got) != tt.rings || math.Abs(a-tt.want) > 12 {
				t.Errorf("area = %g, want %g in %d rings: %v", a, tt.want, tt.rings, got)
			}
		})
	}
}

// 小さい絵を引き伸ばしてぼけた縁でも、真ん中に置く
func TestTraceBlurred(t *testing.T) {
	t.Parallel()
	const side = 40
	for _, front := range []int{255, 0} {
		for _, wide := range []float64{1, 2, 4, 6, 8, 12, 16} {
			t.Run(fmt.Sprintf("%d over %g pixels", front, wide), func(t *testing.T) {
				t.Parallel()
				got := mustTrace(t, shadeBy(100, 100, func(x, y int) int {
					depth := float64(min(x, y, 99-x, 99-y)) + .5 - (100-side)/2
					const back = 100
					return back + int(math.Round(float64(front-back)*min(max(depth/wide+.5, 0), 1)))
				}))
				if a := area(got.Dark); math.Abs(a-side*side) > side*side*.06 || got.Toned {
					t.Errorf("area = %g, Toned = %t, want %d and false", a, got.Toned, side*side)
				}
			})
		}
	}
}

func TestEdge(t *testing.T) {
	t.Parallel()
	const size, limit = 21, 20
	// 1 行の差を、縦か横に並べる。端の値は、そのまま延ばす
	bands := func(upright bool, row ...uint8) []uint8 {
		out := make([]uint8, size*size)
		for i := range out {
			k := i % size
			if upright {
				k = i / size
			}
			out[i] = row[min(k, len(row)-1)]
		}
		return out
	}
	tests := []struct {
		name string
		row  []uint8
		at   int
		want int
	}{
		{"flat", []uint8{50}, 5, limit},
		{"an eighth lower", []uint8{0, 42, 48, 48, 99}, 2, limit},
		{"more than an eighth lower", []uint8{0, 41, 48, 48, 99}, 2, 50},
		{"an eighth higher", []uint8{0, 48, 48, 54, 99}, 2, limit},
		{"more than an eighth higher", []uint8{0, 48, 48, 55, 99}, 2, 50},
		{"background two pixels away", []uint8{0, 60, 40, 40, 201}, 2, 101},
		{"darkest of the background", []uint8{19, 60, 40, 40, 201}, 2, 101},
		{"no background", []uint8{20, 60, 40, 40, 201}, 2, limit},
		{"background behind twice as different", []uint8{0, 80, 40, 40, 201}, 2, 101},
		{"background behind more than twice as different", []uint8{0, 81, 40, 40, 201}, 2, limit},
		{"shape behind half as different", []uint8{0, 40, 20, 201}, 1, 101},
		{"shape behind less than half as different", []uint8{0, 40, 19, 201}, 1, 20},
		{"shape three pixels away", []uint8{0, 40, 40, 40, 201}, 1, 20},
		{"longest climb", []uint8{0, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120}, 1, 50},
		{"up by an eighth", []uint8{0, 48, 50, 54}, 1, 24},
		{"up by more than an eighth", []uint8{0, 48, 50, 55}, 1, 28},
		{"down by an eighth", []uint8{0, 0, 42, 42, 48, 201}, 4, limit},
		{"down by more than an eighth", []uint8{0, 0, 41, 41, 48, 201}, 4, 101},
		{"more than half without a background", []uint8{20, 60, 60, 100}, 2, 50},
		{"less than half without a background", []uint8{20, 60, 60, 121}, 2, limit},
		{"longest descent", []uint8{0, 12, 24, 36, 48, 60, 72, 84, 96, 250}, 8, 125},
		{"too long descent", []uint8{0, 0, 0, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120, 250}, 12, limit},
		{"half of the shape", []uint8{0, 50, 100}, 1, 50},
		{"highest at the limit", []uint8{0, 10, 20}, 1, 10},
		{"highest under the limit", []uint8{0, 10, 19}, 1, limit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			back := slices.Clone(tt.row)
			slices.Reverse(back)
			// 向きを変えても、画像の角でも同じ
			for _, line := range []int{0, 1, size / 2, size - 1} {
				for _, upright := range []bool{false, true} {
					from := bands(upright, tt.row...)
					near, far := line*size+tt.at, line*size+size-1-tt.at
					if upright {
						near, far = tt.at*size+line, (size-1-tt.at)*size+line
					}
					flipped := slices.Clone(from)
					slices.Reverse(flipped)
					if got := trace.Edge(from, size, near, limit); got != tt.want {
						t.Errorf("edge at %d (upright %t) = %d, want %d", near, upright, got, tt.want)
					}
					if got := trace.Edge(flipped, size, far, limit); got != tt.want {
						t.Errorf("flipped edge at %d (upright %t) = %d, want %d", far, upright, got, tt.want)
					}
				}
			}
		})
	}
}

// 絵を囲む細い枠は、背景とみなさない
func TestBackgroundFrame(t *testing.T) {
	t.Parallel()
	framed := func(size, width int) trace.Image {
		return blocks(size, size, 60, block{width, width, size - width, size - width, 255})
	}
	// 1 画素の枠の内側をほぼ埋め、上の枠から width 画素の幅だけ切れ込む
	notched := func(width int) trace.Image {
		return blocks(100, 100, 60, block{1, 1, 99, 99, 255}, block{20, 0, 20 + width, 20, 60})
	}
	circle := shade(100, 100, func(x, y float64) bool { return math.Hypot(x-50, y-50) < 49 })
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"thinnest", framed(100, 1), false},
		{"three pixels", framed(100, 3), false},
		{"a twentieth", framed(100, 5), false},
		{"more than a twentieth", framed(100, 6), true},
		{"three pixels in a small picture", framed(40, 3), false},
		{"four pixels in a small picture", framed(40, 4), true},
		{"four pixels in the largest small picture", framed(79, 4), true},
		{"four pixels in a larger picture", framed(80, 4), false},
		{"wide", blocks(200, 40, 60, block{3, 3, 197, 37, 255}), false},
		{"wide with a margin", blocks(200, 40, 60, block{4, 4, 196, 36, 255}), true},
		{"tall", blocks(40, 200, 60, block{3, 3, 37, 197, 255}), false},
		{"open at the top", blocks(100, 100, 60, block{1, 6, 99, 99, 255}), true},
		{"open at the bottom", blocks(100, 100, 60, block{1, 1, 99, 94, 255}), true},
		{"open at the left", blocks(100, 100, 60, block{6, 1, 99, 99, 255}), true},
		{"open at the right", blocks(100, 100, 60, block{1, 1, 94, 99, 255}), true},
		{"uneven inside", blocks(100, 100, 60, block{1, 1, 99, 99, 75}), true},
		{"too uneven inside", blocks(100, 100, 60, block{1, 1, 99, 99, 76}), false},
		// 角を除いたふちは 88 画素ずつで、合わせて 352 画素
		{"notch under a tenth", notched(34), false},
		{"notch of a tenth", notched(35), true},
		{"smallest", blocks(9, 9, 60, block{4, 4, 6, 6, 255}), true},
		{"too small", blocks(8, 8, 60, block{4, 4, 6, 6, 255}), false},
		{"small and filled", framed(9, 1), false},
		{"large circle", recolor(circle, 60, 255), true},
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

func TestBackgroundColor(t *testing.T) {
	t.Parallel()
	// 角を 2 度数えて、ふちは 90 画素。そのうち上の辺の count 画素を other にする
	mixed := func(count, other int) trace.Image {
		return blocks(25, 20, 60, block{4, 0, 4 + count, 1, other})
	}
	// 5 画素のうち count 画素を other にする
	noisy := func(count, other int) trace.Image {
		return shadeBy(50, 50, func(x, y int) int {
			if (x+y)%5 < count {
				return other
			}
			return 60
		})
	}
	halves := shadeBy(50, 50, func(x, y int) int { return 60 - (x+y)%2*8 })
	tests := []struct {
		name string
		in   trace.Image
		want int
		ok   bool
	}{
		{"a tenth in another color", mixed(9, 200), 60, true},
		{"more than a tenth in another color", mixed(10, 200), 0, false},
		{"two fifths darker", noisy(2, 52), 60, true},
		{"half darker", halves, 60, true},
		{"three fifths darker", noisy(3, 52), 52, true},
		{"two fifths lighter", noisy(2, 68), 60, true},
		{"uneven", noisy(1, 75), 60, true},
		{"too uneven", noisy(1, 76), 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, ok := trace.Background(tt.in); ok != tt.ok || (ok && got != tt.want) {
				t.Errorf("background = %d, %t, want %d, %t", got, ok, tt.want, tt.ok)
			}
		})
	}
}

// 背景の上に、1 辺が side の四角を 20 画素おきに並べる
func grains(size, side int) trace.Image {
	return shadeBy(size, size, func(x, y int) int {
		if min(x, y) >= 10 && max(x, y) < size-10 && max(x%20, y%20) < side {
			return 100
		}
		return 60
	})
}

// 1 画素の点を並べ、輪郭をたどる長さの上限を超えさせる。左上に、1 辺が side の四角を置く
func dots(side int) trace.Image {
	return shadeBy(2049, 1027, func(x, y int) int {
		x, y = x-10, y-10
		if (min(x, y) >= 0 && max(x, y) < side) || x&y&1 == 1 {
			return 100
		}
		return 60
	})
}

// 四角の背景との差を front にし、ふちの 4 画素に 1 つを 10 だけ明るくする
func unevenRim(front int) trace.Image {
	img := blocks(41, 41, 60, block{10, 10, 30, 30, 60 + front})
	for i := 0; i < 41; i += 4 {
		for _, k := range []int{i, 41*40 + i, 41 * i, 41*i + 40} {
			img.Light[k] = 70
		}
	}
	return img
}

// 背景しかない絵の雑音は、図形とみなさない
func TestTraceGrain(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   trace.Image
		all  bool
		err  error
	}{
		{"largest grain", grains(100, 2), true, nil},
		{"smallest shape", grains(100, 3), false, nil},
		{"largest grain in a large picture", grains(1000, 4), true, nil},
		{"smallest shape in a large picture", grains(1000, 5), false, nil},
		{"under four times the rim", unevenRim(39), true, nil},
		{"four times the rim", unevenRim(40), false, nil},
		{"too many grains", dots(0), true, nil},
		{"too many grains and a shape", dots(30), false, trace.ErrTooComplex},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := trace.Trace(tt.in, plenty)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if all := area(got.Dark) > float64(len(tt.in.Light))*.9; all != tt.all {
				t.Errorf("area = %g of %d, want all of it = %t", area(got.Dark), len(tt.in.Light), tt.all)
			}
		})
	}
}

// 見えない画素の色は、差の大きさに数えない
func TestTraceHiddenColor(t *testing.T) {
	t.Parallel()
	img := blocks(60, 40, 60, block{10, 10, 30, 30, 80}, block{40, 10, 50, 30, 255})
	for i := range img.Light {
		img.Alpha = append(img.Alpha, map[bool]uint8{false: 255}[img.Light[i] == 255])
	}
	if a := area(mustTrace(t, img).Dark); math.Abs(a-400) > 5 {
		t.Errorf("area = %g, want 400", a)
	}
}

// 接した灰色どうしを違う色とみなす差
func TestTraceBlendsAtLimits(t *testing.T) {
	t.Parallel()
	// 地の灰色の面の右半分に、low と high を互い違いに置く
	halves := func(low, high int) trace.Image {
		return shadeBy(100, 60, func(x, y int) int {
			switch {
			case min(x, y) < 10 || x >= 90 || y >= 50:
				return 40
			case x < 50:
				return 220
			case (x+y)%2 == 0:
				return low
			default:
				return high
			}
		})
	}
	for _, tt := range []struct {
		name      string
		low, high int
		want      bool
	}{
		{"similar", 189, 189, false},
		{"different", 188, 188, true},
		{"even", 140, 151, true},
		{"uneven", 140, 152, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := mustTrace(t, halves(tt.low, tt.high)).Toned; got != tt.want {
				t.Errorf("Toned = %t, want %t", got, tt.want)
			}
		})
	}
}

// 1 つの面に違う色が混じると、境目が消えるので知らせる。離れていれば知らせない
func TestTraceBlends(t *testing.T) {
	t.Parallel()
	navy, red, white := rgb{24, 40, 64}, rgb{232, 96, 72}, rgb{255, 255, 255}
	type patch struct {
		x0, y0, x1, y1 int
		color          rgb
	}
	draw := func(patches ...patch) trace.Image {
		img := trace.Image{Width: 120, Height: 100}
		for i := range img.Width * img.Height {
			c := navy
			for _, p := range patches {
				if x, y := i%img.Width, i/img.Width; p.x0 <= x && x < p.x1 && p.y0 <= y && y < p.y1 {
					c = p.color
				}
			}
			img.Light = append(img.Light, min(c[0], c[1], c[2]))
			img.Colors = append(img.Colors, trace.NewColor(c[0], c[1], c[2]))
		}
		return img
	}
	button := patch{10, 10, 110, 90, red}
	// 紺と赤の中間
	between := rgb{152, 72, 72}
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"one color", draw(button), false},
		{"apart", draw(patch{10, 10, 50, 90, red}, patch{60, 10, 110, 90, white}), false},
		{"above each other", draw(patch{10, 10, 110, 45, red}, patch{10, 55, 110, 90, white}), false},
		{"side by side", draw(button, patch{60, 10, 110, 90, white}), true},
		{"stacked", draw(button, patch{10, 50, 110, 90, white}), true},
		{"similar", draw(button, patch{60, 10, 110, 90, rgb{232, 144, 72}}), false},
		{"in the top left corner", draw(patch{0, 0, 20, 20, red}, patch{0, 0, 10, 10, white}), true},
		{"in the bottom right corner", draw(patch{100, 80, 120, 100, red}, patch{110, 90, 120, 100, white}), true},
		{"faint in the top left corner", draw(button, patch{0, 0, 9, 9, rgb{48, 64, 88}}), true},
		{"faint in the bottom right corner", draw(button, patch{111, 91, 120, 100, rgb{48, 64, 88}}), true},
		{"thin letter", draw(button, patch{40, 30, 41, 60, white}), true},
		// 横と縦で 16 回数え、どちらも 8,000 画素の 1/1000 と等しい
		{"specks at the share", draw(button, patch{40, 30, 44, 32, white}), false},
		{"specks over the share", draw(button, patch{40, 30, 43, 33, white}), true},
		{"line along the edge", draw(button, patch{108, 10, 109, 90, white}), false},
		{"line away from the edge", draw(button, patch{107, 10, 108, 90, white}), true},
		{"line along the bottom", draw(button, patch{10, 88, 110, 89, white}), false},
		{"line away from the bottom", draw(button, patch{10, 87, 110, 88, white}), true},
		{"low face in a mixed color", draw(button, patch{30, 40, 90, 46, between}), false},
		{"lowest face in a mixed color", draw(button, patch{30, 40, 90, 47, between}), true},
		{"thin face in a mixed color", draw(button, patch{40, 30, 46, 80, between}), false},
		{"thinnest face in a mixed color", draw(button, patch{40, 30, 47, 80, between}), true},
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
