package trace_test

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

// 点・1 マスの穴・斜めの段・角だけで接する所のある絵
func figure() []string {
	return []string{
		"........................",
		"..#..................#..",
		".#.#................#.#.",
		"..#........##........#..",
		"..........#..#..........",
		".........#.##.#.........",
		"..........#..#..........",
		"...####....##....####...",
		"..######...##...######..",
		"..##.####..##..####.##..",
		"..###.####.##.####.###..",
		"...###.###.##.###.###...",
		"....###.##.##.##.###....",
		".....#####.##.#####.....",
		"..........####..........",
		".#.........##.........#.",
		"#.#..##############..#.#",
		".#...##############...#.",
		"......#.#.#..#.#.#......",
		"......##.#.##.#.##......",
		"......#.#.#..#.#.#......",
		".......#.#.##.#.#.......",
		".......##########.......",
		"........########........",
	}
}

type paints map[rune]rgb

// 1 文字を、1 辺が cell 画素のマスにする。colors にない文字は透明
func enlarge(cell int, colors paints, rows ...string) trace.Image {
	img := trace.Image{Width: len(rows[0]) * cell, Height: len(rows) * cell}
	seeThrough := false
	for y := range img.Height {
		for _, r := range rows[y/cell] {
			c, ok := colors[r]
			alpha := uint8(255)
			if !ok {
				alpha, seeThrough = 0, true
			}
			for range cell {
				img.Light = append(img.Light, min(c[0], c[1], c[2]))
				img.Colors = append(img.Colors, trace.NewColor(c[0], c[1], c[2]))
				img.Alpha = append(img.Alpha, alpha)
			}
		}
	}
	if !seeThrough {
		img.Alpha = nil
	}
	return img
}

// 1 マスを 1 にする
func shrink(rings []outline.Ring, cell int) []outline.Ring {
	out := make([]outline.Ring, 0, len(rings))
	for _, r := range rings {
		small := make(outline.Ring, 0, len(r))
		for _, p := range r {
			small = append(small, outline.Point{X: p.X / float64(cell), Y: p.Y / float64(cell)})
		}
		out = append(out, small)
	}
	return out
}

// 真ん中の地だけを白（o）にし、残りの地を透明にした絵
func backed() []string {
	rows := figure()
	for i, r := range rows {
		rows[i] = r[:6] + strings.ReplaceAll(r[6:18], ".", "o") + r[18:]
	}
	return rows
}

// 図形がふちに触れすぎると、Auto は背景の色とみなさない
func framed() []string {
	rows := []string{strings.Repeat(".", 26)}
	for _, r := range figure() {
		rows = append(rows, "."+r+".")
	}
	return append(rows, rows[0])
}

// マスを大きく描いた絵と同じ輪郭になる
func TestPixelArt(t *testing.T) {
	t.Parallel()
	const large = 20
	text := strings.Join(backed(), "")
	visible := float64(strings.Count(text, "#") + strings.Count(text, "o"))
	black := rgb{}
	tests := []struct {
		name   string
		by     func(trace.Image, int) (trace.Shapes, error)
		rows   []string
		colors paints
		opaque float64
	}{
		{"dark", trace.Trace, figure(), paints{'#': black, '.': white()}, 24 * 24},
		{"different", trace.Different, figure(), paints{'#': black, '.': white()}, 0},
		{"auto", trace.Auto, figure(), paints{'#': black, '.': white()}, 24 * 24},
		{"navy", trace.Trace, figure(), paints{'#': navy(), '.': white()}, 24 * 24},
		{"different on navy", trace.Different, figure(), paints{'#': white(), '.': navy()}, 0},
		{"auto on navy", trace.Auto, framed(), paints{'#': white(), '.': navy()}, 0},
		{"on transparent", trace.Trace, backed(), paints{'#': black, 'o': white()}, visible},
		{"different on transparent", trace.Different, figure(), paints{'#': red()}, 0},
		{"auto on transparent", trace.Auto, backed(), paints{'#': black, 'o': white()}, visible},
	}
	for _, tt := range tests {
		draw := func(t *testing.T, cell int) trace.Shapes {
			t.Helper()
			got, err := tt.by(enlarge(cell, tt.colors, tt.rows...), plenty)
			if err != nil {
				t.Fatal(err)
			}
			return trace.Shapes{Dark: shrink(got.Dark, cell), Opaque: shrink(got.Opaque, cell)}
		}
		for _, cell := range []int{1, 2, 3, 4, large} {
			t.Run(fmt.Sprintf("%s/%d", tt.name, cell), func(t *testing.T) {
				t.Parallel()
				// 4 画素からのマスは画素の濃さから縁の位置を求めるので、紺では縁が 0.05 画素ほどずれる
				const slack = .03
				got, want := draw(t, cell), draw(t, large)
				checkRings(t, "Dark", got.Dark, want.Dark, slack)
				checkRings(t, "Opaque", got.Opaque, want.Opaque, slack)
				rough := 0.0
				if cell > 3 {
					rough = 196 * slack
				}
				if a := area(got.Dark); math.Abs(a-196) > rough+1e-9 {
					t.Errorf("area of Dark = %g, want 196", a)
				}
				if a := area(got.Opaque); math.Abs(a-tt.opaque) > rough+1e-9 {
					t.Errorf("area of Opaque = %g, want %g", a, tt.opaque)
				}
			})
		}
	}
}

// 点がすべて画素の角にあるか
func onGrid(rings []outline.Ring) bool {
	return !slices.ContainsFunc(slices.Concat(rings...), func(p outline.Point) bool {
		return p.X != math.Round(p.X) || p.Y != math.Round(p.Y)
	})
}

// 紺の縁は、滑らかにする処理では画素の境から 0.05 ずれ、画素どおりに取れば境に乗る
func TestPixelArtConditions(t *testing.T) {
	t.Parallel()
	// マスの数と 1 マスの画素の数で決めた、2×2 マスの四角の絵
	grid := func(columns, rows, cell int) trace.Image {
		return scene(columns*cell, rows*cell, white(), patch{cell, cell, 3 * cell, 3 * cell, navy()})
	}
	one := func(width, height, x0, y0, x1, y1 int) trace.Image {
		return scene(width, height, white(), patch{x0, y0, x1, y1, navy()})
	}
	with := func(over patch) trace.Image {
		return scene(12, 12, white(), patch{1, 1, 5, 5, navy()}, over)
	}
	// 紺の四角のまわりだけを、不透明度 alpha で見せる
	backless := func(img trace.Image, alpha uint8) trace.Image {
		size := img.Width
		return fade(fade(img, 0, 0, size, size, 0), 0, 0, 8, 8, alpha)
	}
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"7 cells", grid(7, 7, 1), false},
		{"8 cells", grid(8, 8, 1), true},
		{"48 cells", grid(48, 48, 1), true},
		{"49 cells", grid(49, 49, 1), false},
		{"7 cells of 3 pixels", grid(7, 7, 3), false},
		{"8 cells of 3 pixels", grid(8, 8, 3), true},
		{"48 cells of 3 pixels", grid(48, 48, 3), true},
		{"49 cells of 3 pixels", grid(49, 49, 3), false},
		{"12 cells of 2 pixels", grid(12, 12, 2), true},
		{"12 cells of 4 pixels", grid(12, 12, 4), false},
		{"8 cells wide", grid(8, 5, 1), true},
		{"8 cells high", grid(5, 8, 1), true},
		{"7 cells wide", grid(7, 5, 1), false},
		{"48 cells wide", grid(48, 5, 1), true},
		{"49 cells wide", grid(49, 5, 1), false},
		{"49 cells high", grid(5, 49, 1), false},
		{"all on 4 pixels", one(40, 40, 4, 4, 12, 12), false},
		{"left off 4 pixels", one(40, 40, 5, 4, 12, 12), true},
		{"top off 4 pixels", one(40, 40, 4, 5, 12, 12), true},
		{"width off 4 pixels", one(41, 40, 4, 4, 12, 12), true},
		{"height off 4 pixels", one(40, 41, 4, 4, 12, 12), true},
		{"first column on 4 pixels", one(40, 40, 0, 4, 4, 12), false},
		{"first column off 4 pixels", one(40, 40, 0, 4, 1, 12), true},
		{"first row off 4 pixels", one(40, 40, 4, 0, 12, 1), true},
		{"two values inside", with(patch{7, 7, 10, 10, shadeOf(0)}), false},
		{"two values outside", with(patch{7, 7, 10, 10, shadeOf(200)}), false},
		{"another color of the same darkness", with(patch{7, 7, 10, 10, rgb{24, 200, 24}}), true},
		{"transparent", backless(one(12, 12, 1, 1, 5, 5), 250), true},
		{"faintest visible", backless(one(12, 12, 1, 1, 5, 5), 128), true},
		{"two values inside alpha", fade(backless(one(12, 12, 1, 1, 5, 5), 250), 6, 6, 7, 7, 251), false},
		{"two values outside alpha", fade(backless(one(12, 12, 1, 1, 5, 5), 250), 9, 9, 10, 10, 1), false},
		{"two values inside dark only", backless(with(patch{6, 6, 7, 7, shadeOf(20)}), 250), false},
		{"two values outside dark only", backless(with(patch{6, 6, 7, 7, shadeOf(200)}), 250), false},
		{"another alpha inside", fade(backless(one(12, 12, 1, 1, 5, 5), 250), 1, 1, 5, 5, 240), false},
		{"alpha on 4 pixels", backless(one(40, 40, 4, 4, 8, 8), 250), false},
		{"only alpha off 4 pixels", fade(backless(one(40, 40, 4, 4, 8, 8), 250), 8, 0, 9, 8, 250), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, tt.in)
			if len(got.Dark) == 0 || onGrid(got.Dark) != tt.want {
				t.Errorf("Dark = %v, on the grid should be %t", got.Dark, tt.want)
			}
			if tt.in.Alpha != nil && (len(got.Opaque) == 0 || onGrid(got.Opaque) != tt.want) {
				t.Errorf("Opaque = %v, on the grid should be %t", got.Opaque, tt.want)
			}
		})
	}
}

// 縁の画素が、ちょうど半分だけ塗られる 45 度の四角
func diamond(inside, edge, outside rgb) trace.Image {
	const size = paintHeight
	return paint(size, func(x, y int) rgb {
		// 中心からの距離を、画素の真ん中どうしで測って 2 倍したもの
		d := max(2*x+1-size, size-2*x-1) + max(2*y+1-size, size-2*y-1)
		switch {
		case d < 12:
			return inside
		case d == 12:
			return edge
		default:
			return outside
		}
	})
}

// 画素の境のままなら、斜めの辺が 1 本もない
func slanted(ring outline.Ring) bool {
	for i, p := range ring {
		if q := ring[(i+1)%len(ring)]; p.X != q.X && p.Y != q.Y {
			return true
		}
	}
	return false
}

// 縁の階調や雑音が、引き伸ばしや色の丸めで消える絵を、ドット絵とみなさない
func TestPixelArtTones(t *testing.T) {
	t.Parallel()
	const size = paintHeight
	type by = func(trace.Image, int) (trace.Shapes, error)
	black, gray := rgb{}, shadeOf(128)
	hard := diamond(black, black, white())
	pale := diamond(shadeOf(200), shadeOf(200), white())
	// 黒い四角を、縁の不透明度だけを変えて透明な地に置く
	cut := func(edge uint8) trace.Image {
		img := diamond(black, black, black)
		img.Alpha = slices.Clone(diamond(white(), shadeOf(edge), black).Light)
		return img
	}
	see := func(img trace.Image, alpha uint8) trace.Image {
		return fade(img, 0, 0, size, size, alpha)
	}
	// 画素 1 つの Light だけを変える
	nudge := func(img trace.Image, x, y int, light uint8) trace.Image {
		img.Light[y*size+x] = light
		return img
	}
	red, blue := rgb{232, 0, 0}, rgb{0, 0, 232}
	tests := []struct {
		name string
		by   by
		in   trace.Image
		want bool
	}{
		{"hard/dark", trace.Trace, hard, true},
		{"hard/different", trace.Different, hard, true},
		{"soft/dark", trace.Trace, diamond(black, gray, white()), false},
		{"soft/different", trace.Different, diamond(black, gray, white()), false},
		{"soft on navy/auto", trace.Auto, diamond(white(), rgb{140, 148, 160}, navy()), false},
		{"hard on transparent/dark", trace.Trace, cut(255), true},
		{"hard on transparent/different", trace.Different, cut(255), true},
		{"uneven hidden color/dark", trace.Trace, nudge(cut(255), 0, 0, 9), true},
		{"uneven hidden color/different", trace.Different, nudge(cut(255), 0, 0, 9), true},
		{"soft on transparent/dark", trace.Trace, cut(128), false},
		{"soft on transparent/different", trace.Different, cut(128), false},
		{"hidden edge on transparent/dark", trace.Trace, cut(127), false},
		{"hidden edge on transparent/different", trace.Different, cut(127), false},
		{"hard and see-through/dark", trace.Trace, see(diamond(black, black, white()), 128), true},
		{"soft and see-through/dark", trace.Trace, see(diamond(black, shadeOf(100), white()), 128), false},
		// 差は 16 で、盛り上げる差の下限とちょうど同じ
		{"faintest difference/different", trace.Different, diamond(shadeOf(116), shadeOf(116), shadeOf(100)), true},
		{"red on blue/different", trace.Different, diamond(red, red, blue), true},
		{"red on blue with purple/different", trace.Different, diamond(red, rgb{116, 0, 116}, blue), false},
		{"inside lighter by 1/dark", trace.Trace, nudge(diamond(black, black, white()), 10, 10, 1), false},
		{"inside lighter by 1/different", trace.Different, nudge(diamond(black, black, white()), 10, 10, 1), false},
		{"outside darker by 1/dark", trace.Trace, nudge(diamond(black, black, white()), 0, 0, 254), false},
		{"outside darker by 1/different", trace.Different, nudge(diamond(black, black, white()), 0, 0, 254), false},
		{"dirt darker than a pale shape/dark", trace.Trace, nudge(pale, 10, 10, 190), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := tt.by(tt.in, plenty)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Dark) == 0 || slices.ContainsFunc(got.Dark, slanted) == tt.want {
				t.Errorf("Dark = %v, as pixel art should be %t", got.Dark, tt.want)
			}
		})
	}
}

// 1 画素の点は、ほかに形があるときだけ残す
func TestPixelArtDots(t *testing.T) {
	t.Parallel()
	const blank = "........"
	pair := outline.Ring{
		{X: 2, Y: 1}, {X: 3, Y: 1}, {X: 3, Y: 2}, {X: 4, Y: 2}, {X: 4, Y: 3}, {X: 3, Y: 3}, {X: 3, Y: 2}, {X: 2, Y: 2},
	}
	tests := []struct {
		name string
		cell int
		rows []string
		want []outline.Ring
	}{
		{"one", 1, []string{blank, "..#.....", blank}, nil},
		{"apart", 1, []string{"#.......", "..#..#..", blank, ".......#"}, nil},
		{"one cell of 2 pixels", 2, []string{blank, "..#.....", blank}, []outline.Ring{rect(4, 2, 6, 4)}},
		{"side by side", 1, []string{blank, "..##....", blank}, []outline.Ring{rect(2, 1, 4, 2)}},
		{"in a column", 1, []string{blank, "..#.....", "..#.....", blank}, []outline.Ring{rect(2, 1, 3, 3)}},
		{"diagonal", 1, []string{blank, "..#.....", "...#....", blank}, []outline.Ring{pair}},
		{
			"dot and two", 1,
			[]string{blank, ".#..##..", blank},
			[]outline.Ring{rect(1, 1, 2, 2), rect(4, 1, 6, 2)},
		},
		{
			"corners of the image", 1,
			[]string{"#......#", "...##...", "#......#"},
			[]outline.Ring{
				rect(0, 0, 1, 1), rect(7, 0, 8, 1), rect(3, 1, 5, 2), rect(0, 2, 1, 3), rect(7, 2, 8, 3),
			},
		},
		{
			"edges of the image", 1,
			[]string{"...#....", blank, "#..##..#", blank, "...#...."},
			[]outline.Ring{
				rect(3, 0, 4, 1), rect(0, 2, 1, 3), rect(3, 2, 5, 3), rect(7, 2, 8, 3), rect(3, 4, 4, 5),
			},
		},
		{
			"hole", 1,
			[]string{blank, ".######.", ".#.####.", ".######.", blank},
			[]outline.Ring{rect(1, 1, 7, 4), hole(rect(2, 2, 3, 3))},
		},
	}
	for _, tt := range tests {
		for name, by := range map[string]func(trace.Image, int) (trace.Shapes, error){
			"dark": trace.Trace, "different": trace.Different,
		} {
			t.Run(tt.name+"/"+name, func(t *testing.T) {
				t.Parallel()
				got, err := by(enlarge(tt.cell, paints{'#': rgb{}, '.': white()}, tt.rows...), plenty)
				if err != nil {
					t.Fatal(err)
				}
				checkRings(t, "Dark", got.Dark, tt.want, 0)
				if got.Specks != (tt.want == nil) {
					t.Errorf("Specks = %t, want %t", got.Specks, tt.want == nil)
				}
			})
		}
	}
}

// 透明な地の絵では、不透明な所に形があれば、濃い所が 1 画素の点だけでも残す
func TestPixelArtEyes(t *testing.T) {
	t.Parallel()
	const blank = "        "
	face := []string{blank, " oooooo ", " o#oo#o ", " oooooo ", blank}
	eyes := []outline.Ring{rect(2, 2, 3, 3), rect(5, 2, 6, 3)}
	head := []outline.Ring{rect(1, 1, 7, 4)}
	draw := func(rows ...string) trace.Image {
		return enlarge(1, paints{'#': rgb{}, 'o': white()}, rows...)
	}
	// 透明な地をなくし、不透明度の並びは残す
	filled := func(alpha uint8) trace.Image {
		img := enlarge(1, paints{'#': rgb{}, 'o': white(), ' ': white()}, face...)
		return fade(img, 0, 0, img.Width, img.Height, alpha)
	}
	// 見えない画素の中で、いちばん不透明な地
	faint := draw(face...)
	for i, v := range faint.Alpha {
		faint.Alpha[i] = max(v, 127)
	}
	flat := filled(255)
	flat.Alpha = nil
	whole := []outline.Ring{rect(0, 0, 8, 5)}
	tests := []struct {
		name         string
		in           trace.Image
		dark, opaque []outline.Ring
		specks       bool
	}{
		{"face", draw(face...), eyes, head, false},
		{"face on the most opaque hidden ground", faint, eyes, head, false},
		{"no alpha", flat, nil, whole, true},
		{"opaque alpha", filled(255), nil, whole, true},
		{"faintest visible alpha", filled(128), nil, whole, true},
		{"white and black dots apart", draw(blank, " o   #  ", blank), nil, nil, false},
		{"black dots", draw(blank, " #   #  ", blank), nil, nil, false},
		{
			"white and black dots side by side", draw(blank, " o#     ", blank),
			[]outline.Ring{rect(2, 1, 3, 2)}, []outline.Ring{rect(1, 1, 3, 2)}, false,
		},
		{
			"white dot and a black shape", draw(blank, " o  ##  ", blank),
			[]outline.Ring{rect(4, 1, 6, 2)}, []outline.Ring{rect(1, 1, 2, 2), rect(4, 1, 6, 2)}, false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, tt.in)
			checkRings(t, "Dark", got.Dark, tt.dark, 0)
			checkRings(t, "Opaque", got.Opaque, tt.opaque, 0)
			if got.Specks != tt.specks {
				t.Errorf("Specks = %t, want %t", got.Specks, tt.specks)
			}
		})
	}
}

func TestPixelArtLimits(t *testing.T) {
	t.Parallel()
	img := enlarge(1, paints{'#': rgb{}, '.': white()}, "........", ".#..##..", "........")
	tests := []struct {
		most int
		want error
	}{
		{7, trace.ErrTooComplex},
		{8, nil},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.most), func(t *testing.T) {
			t.Parallel()
			if _, err := trace.Trace(img, tt.most); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
