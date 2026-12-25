package trace_test

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

const plenty = 1 << 20

// 1 文字を 1 画素とする。# は黒、. は白、空白は透明
func picture(rows ...string) trace.Image {
	img := trace.Image{Width: len(rows[0]), Height: len(rows)}
	text := strings.Join(rows, "")
	for _, c := range []byte(text) {
		img.Light = append(img.Light, map[byte]uint8{'#': 0, '.': 255, ' ': 0}[c])
		img.Alpha = append(img.Alpha, map[byte]uint8{'#': 255, '.': 255, ' ': 0}[c])
	}
	if !strings.Contains(text, " ") {
		img.Alpha = nil
	}
	return img
}

// 画素の中で黒が占める割合を濃さにする
func shade(width, height int, inside func(x, y float64) bool) trace.Image {
	const fine = 16
	img := trace.Image{Width: width, Height: height, Light: make([]uint8, width*height)}
	for i := range img.Light {
		count := 0
		for k := range fine * fine {
			x := float64(i%width) + (float64(k%fine)+.5)/fine
			y := float64(i/width) + (float64(k/fine)+.5)/fine
			if inside(x, y) {
				count++
			}
		}
		img.Light[i] = uint8(255 - math.Round(255*float64(count)/(fine*fine)))
	}
	return img
}

// 階調をなくし、画素の真ん中だけで決める
func harden(img trace.Image) trace.Image {
	for i, v := range img.Light {
		img.Light[i] = 0
		if v >= 128 {
			img.Light[i] = 255
		}
	}
	return img
}

func mustTrace(t *testing.T, img trace.Image) trace.Shapes {
	t.Helper()
	got, err := trace.Trace(img, plenty)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func area(rings []outline.Ring) float64 {
	sum := 0.0
	for _, r := range rings {
		for i, p := range r {
			q := r[(i+1)%len(r)]
			sum += (p.X*q.Y - p.Y*q.X) / 2
		}
	}
	return sum
}

func rect(x0, y0, x1, y1 float64) outline.Ring {
	return outline.Ring{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
}

// どの角から始まっても同じとみなす
func checkRings(t *testing.T, name string, got, want []outline.Ring, slack float64) {
	t.Helper()
	near := func(p, q outline.Point) bool { return math.Hypot(p.X-q.X, p.Y-q.Y) <= slack }
	same := func(a, b outline.Ring) bool {
		if len(a) != len(b) {
			return false
		}
		return slices.ContainsFunc(make([]int, len(a)), func(int) bool {
			a = slices.Concat(a[1:], a[:1])
			return slices.EqualFunc(a, b, near)
		})
	}
	if !slices.EqualFunc(got, want, same) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func hole(r outline.Ring) outline.Ring {
	r = slices.Clone(r)
	slices.Reverse(r)
	return r
}

func TestTracePixels(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		in     trace.Image
		dark   []outline.Ring
		opaque []outline.Ring
	}{
		{"white", picture("..", ".."), nil, []outline.Ring{rect(0, 0, 2, 2)}},
		{"black", picture("###", "###"), []outline.Ring{rect(0, 0, 3, 2)}, nil},
		{"transparent", picture("   ", "   "), nil, nil},
		{"one pixel wide", picture("##"), []outline.Ring{rect(0, 0, 2, 1)}, nil},
		{
			"square", picture("......", ".####.", ".####.", ".####.", ".####.", "......"),
			[]outline.Ring{rect(1, 1, 5, 5)}, []outline.Ring{rect(0, 0, 6, 6)},
		},
		{
			"touching two sides", picture("####..", "####..", "####..", "####..", "......"),
			[]outline.Ring{rect(0, 0, 4, 4)}, []outline.Ring{rect(0, 0, 6, 5)},
		},
		{
			"hole",
			picture(
				"..........", ".########.", ".########.", ".##....##.", ".##....##.", ".##....##.", ".##....##.",
				".########.", ".########.", "..........",
			),
			[]outline.Ring{rect(1, 1, 9, 9), hole(rect(3, 3, 7, 7))}, []outline.Ring{rect(0, 0, 10, 10)},
		},
		{
			"white on black", picture("######", "#....#", "#....#", "#....#", "#....#", "######"),
			[]outline.Ring{rect(1, 1, 5, 5)}, []outline.Ring{rect(0, 0, 6, 6)},
		},
		{"speck", picture("...", ".#.", "..."), nil, []outline.Ring{rect(0, 0, 3, 3)}},
		{
			"transparent background", picture("      ", " #### ", " #### ", " #### ", " #### ", "      "),
			[]outline.Ring{rect(1, 1, 5, 5)}, nil,
		},
		{
			"white on a transparent background", picture("      ", " .... ", " .... ", " .... ", " .... ", "      "),
			nil, []outline.Ring{rect(1, 1, 5, 5)},
		},
		{
			"black next to white and transparent", picture("####....    ", "####....    ", "####....    ", "####....    "),
			[]outline.Ring{rect(0, 0, 4, 4)}, []outline.Ring{rect(0, 0, 8, 4)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, tt.in)
			checkRings(t, "Dark", got.Dark, tt.dark, 1e-9)
			checkRings(t, "Opaque", got.Opaque, tt.opaque, 1e-9)
		})
	}
}

// 1 画素のごみは落とし、2 画素からは残す
func TestTraceSpecks(t *testing.T) {
	t.Parallel()
	// 傾き rise/run の線。整数を渡せば誤差が出ず、x*y+z を 1 度に丸める CPU（arm64）でも同じ絵になる
	line := func(rise, run, half float64) trace.Image {
		return shade(80, 60, func(x, y float64) bool {
			return x > 10 && x < 70 && math.Abs(run*(y-5)-rise*x) < half
		})
	}
	tests := []struct {
		name string
		in   trace.Image
		want float64
	}{
		{"one", picture("....", ".#..", "...."), 0},
		{"one white", picture("#####", "##.##", "#####"), 15},
		{"two", picture("....", ".##.", "...."), 1.5},
		{"two in a column", picture("...", ".#.", ".#.", "..."), 1.5},
		{"one pixel wide line", line(3, 5, 3), 72},
		{"one pixel wide hard line", harden(line(3, 5, 3)), 80}, // 斜めにつなぐ分だけ太る
		{"hard line too thin to smooth", harden(line(1, 2, 1)), 60},
		{"two corners", picture("....", ".#..", "..#.", "...."), 1.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := area(mustTrace(t, tt.in).Dark); math.Abs(got-tt.want) > .5+tt.want*.1 || (got == 0) != (tt.want == 0) {
				t.Errorf("area = %g, want %g", got, tt.want)
			}
		})
	}
}

// 暗い所がすべてごみとして落ちたかは、透明な所のない絵でだけ見る
func TestTraceOnlySpecks(t *testing.T) {
	t.Parallel()
	center := func(luma uint8) trace.Image {
		img := picture("...", "...", "...")
		img.Light[4] = luma
		return img
	}
	// アルファの付いた形式で、左上の 1 画素だけの不透明度を変えたもの
	corner := func(alpha uint8) trace.Image {
		img := center(0)
		img.Alpha = slices.Repeat([]uint8{255}, 9)
		img.Alpha[0] = alpha
		return img
	}
	tests := []struct {
		name string
		in   trace.Image
		want bool
	}{
		{"white", picture("...", "...", "..."), false},
		{"speck", center(0), true},
		{"lightest dark speck", center(127), true},
		// 濃い所のない絵では、淡い点が盛り上げる所になる
		{"pale speck", center(239), true},
		{"white speck", center(240), false},
		{"specks", picture(".......", ".#...#.", ".......", "...#..."), true},
		{"speck in the last corner", picture("...", "...", "..#"), true},
		{"two pixels", picture("....", ".##.", "...."), false},
		{"speck next to a square", picture(".....", ".##..", ".##..", "....#"), false},
		{"black", picture("##", "##"), false},
		{"opaque alpha", corner(255), true},
		{"faintest visible corner", corner(128), true},
		{"hidden corner", corner(127), false},
		{"transparent", picture("  ", "  "), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := mustTrace(t, tt.in).Specks; got != tt.want {
				t.Errorf("Specks = %t, want %t", got, tt.want)
			}
		})
	}
}

// 斜めにだけ触れる 2 つは、間の濃さでつながるかが決まる
func TestTraceDiagonal(t *testing.T) {
	t.Parallel()
	diagonal := func(between uint8) trace.Image {
		img := picture("......", ".##...", ".##...", "...##.", "...##.", "......")
		for _, i := range []int{2*6 + 3, 3*6 + 2} {
			img.Light[i] = between
		}
		return img
	}
	// 触れる角の画素を明るくする。白 2 つとの平均が中間を下回れば離れる
	grayer := func(luma uint8) trace.Image {
		img := diagonal(255)
		img.Light[2*6+2] = luma
		return img
	}
	tests := []struct {
		name  string
		in    trace.Image
		rings int
	}{
		{"white between", diagonal(255), 1},
		{"dark between", diagonal(0), 1},
		{"touching at the middle", grayer(0), 1},
		{"touching below the middle", grayer(2), 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := len(mustTrace(t, tt.in).Dark); got != tt.rings {
				t.Errorf("rings = %d, want %d", got, tt.rings)
			}
		})
	}
}

func TestTraceThreshold(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		light, alpha uint8
		dark         bool
		opaque       bool
	}{
		{"black", 0, 255, true, false},
		{"darkest white", 240, 255, false, true},
		{"white", 255, 255, false, true},
		{"faint black", 0, 128, true, false},
		{"fainter black", 0, 127, false, false},
		{"faint white", 255, 128, false, true},
		{"fainter white", 255, 127, false, false},
		{"transparent white", 255, 0, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, trace.Image{
				Width: 2, Height: 2, Light: slices.Repeat([]uint8{tt.light}, 4), Alpha: slices.Repeat([]uint8{tt.alpha}, 4),
			})
			if (len(got.Dark) > 0) != tt.dark || (len(got.Opaque) > 0) != tt.opaque {
				t.Errorf("dark = %v, opaque = %v", got.Dark, got.Opaque)
			}
		})
	}
}

// いちばん濃い所が中間より十分に濃ければ中間で、淡ければその半分の濃さで分ける
func TestTracePale(t *testing.T) {
	t.Parallel()
	// 左から、いちばん濃い所・調べる明るさ・白を 4 列ずつ
	bands := func(darkest, light int) trace.Image {
		return shadeBy(12, 4, func(x, _ int) int { return []int{darkest, light, 255}[x/4] })
	}
	hidden := bands(209, 233)
	hidden.Alpha = slices.Repeat([]uint8{255}, len(hidden.Light))
	// 見えない黒は、いちばん濃い所に数えない
	hidden.Light[11], hidden.Alpha[11] = 0, 127
	tests := []struct {
		name string
		in   trace.Image
		// 盛り上がる帯の数
		want int
	}{
		{"below the middle", bands(0, 127), 2},
		{"above the middle", bands(0, 128), 1},
		{"darkest pale", bands(96, 175), 2},
		{"darkest pale and a lighter one", bands(96, 176), 1},
		{"lightest strong", bands(95, 127), 2},
		{"lightest strong and a lighter one", bands(95, 128), 1},
		{"pastel", bands(209, 232), 2},
		{"pastel and a lighter one", bands(209, 233), 1},
		{"pastel and hidden black", hidden, 1},
		{"next to the faintest", bands(224, 239), 2},
		{"next to the faintest and white", bands(224, 240), 1},
		{"faintest", bands(239, 240), 1},
		{"darkest white", bands(240, 255), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := area(mustTrace(t, tt.in).Dark) / (4 * 4)
			if math.Abs(got-float64(tt.want)) > .15 {
				t.Errorf("%.2f bands are dark, want %d", got, tt.want)
			}
		})
	}
}

// 汚れほどの濃い画素が混じっても、淡い絵を残す。絵の一部といえる量があれば、濃いほうに合わせる
func TestTraceDirt(t *testing.T) {
	t.Parallel()
	// 白の上に淡い四角を置き、その左上から dark 個を黒にする。size は淡い四角の 1 辺
	dirty := func(size, dark int) trace.Image {
		return shadeBy(size+2, size+2, func(x, y int) int {
			x, y = x-1, y-1
			switch {
			case min(x, y) < 0 || max(x, y) >= size:
				return 255
			case y*size+x < dark:
				return 0
			default:
				return 209
			}
		})
	}
	tests := []struct {
		name       string
		size, dark int
		pale       bool
	}{
		{"clean", 40, 0, true},
		{"one pixel", 40, 1, true},
		{"largest speck", 40, 9, true},
		{"over a speck", 40, 10, false},
		{"small picture without dark pixels", 7, 0, true},
		{"one pixel in a small picture", 7, 1, false},
		{"one pixel in the smallest picture with dirt", 8, 1, true},
		{"two pixels in the smallest picture with dirt", 8, 2, false},
		{"largest speck in a large picture", 300, 18, true},
		{"over a speck in a large picture", 300, 19, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := area(mustTrace(t, dirty(tt.size, tt.dark)).Dark)
			if pale := got > float64(tt.size*tt.size)*.9; pale != tt.pale {
				t.Errorf("area = %.1f of %d, want the pale part = %t", got, tt.size*tt.size, tt.pale)
			}
		})
	}
}

// 面のない細い線や小さい絵でも、濃い所の濃さが分かる
func TestTraceSparse(t *testing.T) {
	t.Parallel()
	line := func(size, luma int) trace.Image {
		return shadeBy(size, size, func(x, _ int) int {
			if x == size/2 {
				return luma
			}
			return 255
		})
	}
	tests := []struct {
		name string
		in   trace.Image
		want float64
	}{
		{"black line", line(200, 0), 200},
		{"pale line", line(200, 209), 200},
		{"small black line", line(5, 0), 5},
		{"small pale line", line(5, 209), 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := area(mustTrace(t, tt.in).Dark); math.Abs(got-tt.want) > tt.want*.2 {
				t.Errorf("area = %.1f, want %g", got, tt.want)
			}
		})
	}
}

// 透明な縁のぼけた黒では、盛り上げる所と不透明な所の縁がそろい、間に隙間ができない
func TestTraceSoftAlpha(t *testing.T) {
	t.Parallel()
	mask := shade(20, 20, func(x, y float64) bool { return math.Hypot(x-10, y-10) < 7.3 })
	img := trace.Image{Width: 20, Height: 20, Light: make([]uint8, 400), Alpha: make([]uint8, 400)}
	for i, v := range mask.Light {
		img.Alpha[i] = 255 - v
	}
	// 明るい所を 1 つ置いて、不透明な所の輪郭も取らせる
	for _, i := range []int{190, 191, 210, 211} {
		img.Light[i] = 255
	}
	got := mustTrace(t, img)
	if len(got.Dark) != 2 || len(got.Opaque) != 1 {
		t.Fatalf("dark = %v, opaque = %v", got.Dark, got.Opaque)
	}
	checkRings(t, "Opaque", got.Opaque, got.Dark[:1], 0)
}

type shape struct {
	name          string
	width, height int
	inside        func(x, y float64) bool
	// 元の形の縁までの距離
	distance func(p outline.Point) float64
	area     float64
	// 点の数の上限。段や揺れが残ると超える
	points int
}

func polygon(name string, width, height, points int, corners ...outline.Point) shape {
	side := func(i int, x, y float64) float64 {
		a, b := corners[i], corners[(i+1)%len(corners)]
		return ((b.X-a.X)*(y-a.Y) - (b.Y-a.Y)*(x-a.X)) / math.Hypot(b.X-a.X, b.Y-a.Y)
	}
	nearest := func(x, y float64) float64 {
		d := math.Inf(1)
		for i := range corners {
			d = min(d, side(i, x, y))
		}
		return d
	}
	return shape{
		name: name, width: width, height: height, points: points,
		inside:   func(x, y float64) bool { return nearest(x, y) > 0 },
		distance: func(p outline.Point) float64 { return math.Abs(nearest(p.X, p.Y)) },
		area:     area([]outline.Ring{corners}),
	}
}

func circle(name string, size int, r float64, points int) shape {
	c := float64(size) / 2
	return shape{
		name: name, width: size, height: size, points: points,
		inside:   func(x, y float64) bool { return math.Hypot(x-c, y-c) < r },
		distance: func(p outline.Point) float64 { return math.Abs(math.Hypot(p.X-c, p.Y-c) - r) },
		area:     math.Pi * r * r,
	}
}

func tilted(cx, cy, w, h, degrees float64) []outline.Point {
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	out := rect(-w/2, -h/2, w/2, h/2)
	for i, p := range out {
		out[i] = outline.Point{X: cx + p.X*cos - p.Y*sin, Y: cy + p.X*sin + p.Y*cos}
	}
	return out
}

func shapes() []shape {
	return []shape{
		polygon("offset square", 20, 20, 4, rect(3.3, 4.6, 15.25, 14.9)...),
		polygon("tilted square", 60, 60, 4, tilted(30, 30, 38, 34, 17)...),
		polygon("diamond", 60, 60, 4, tilted(30, 30, 34, 34, 45)...),
		polygon("gentle slope", 200, 40, 4, tilted(100, 20, 180, 8, 4)...),
		polygon("steep slope", 40, 200, 4, tilted(20, 100, 180, 8, 86)...),
		polygon("thin slope", 120, 120, 6, tilted(60, 60, 120, 6, 31)...),
		circle("circle", 60, 23.4, 32),
		circle("dot", 12, 3.7, 14),
	}
}

func TestTraceEdges(t *testing.T) {
	t.Parallel()
	for _, s := range shapes() {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			img := shade(s.width, s.height, s.inside)
			// ぼかした縁は、画素より細かい位置に置き、角も鈍らせない
			checkShape(t, s, mustTrace(t, img).Dark, .25, .035)
			// 階調のない縁でも、段を残さない
			s.points *= 3
			checkShape(t, s, mustTrace(t, harden(img)).Dark, 1, .12)
		})
	}
}

func checkShape(t *testing.T, s shape, got []outline.Ring, off, share float64) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("rings = %v, want one", got)
	}
	for _, p := range got[0] {
		if d := s.distance(p); d > off {
			t.Errorf("%v is %.2f pixels off", p, d)
		}
	}
	if len(got[0]) > s.points {
		t.Errorf("%d points, want at most %d: %v", len(got[0]), s.points, got[0])
	}
	if a := area(got); math.Abs(a-s.area) > s.area*share {
		t.Errorf("area = %g, want %g", a, s.area)
	}
}

// 画像の縁に沿う 1 画素の線は、段とみなして縁から離さない
func TestTraceBorderLines(t *testing.T) {
	t.Parallel()
	const width, height = 60, 50
	tests := []struct {
		name    string
		line    outline.Rect
		corners [2]outline.Point
	}{
		{"top", outline.Rect{MinX: 20, MaxX: 40, MaxY: 1}, [...]outline.Point{{X: 20}, {X: 40}}},
		{
			"bottom", outline.Rect{MinX: 20, MinY: height - 1, MaxX: 40, MaxY: height},
			[...]outline.Point{{X: 20, Y: height}, {X: 40, Y: height}},
		},
		{"left", outline.Rect{MinY: 20, MaxX: 1, MaxY: 40}, [...]outline.Point{{Y: 20}, {Y: 40}}},
		{
			"right", outline.Rect{MinX: width - 1, MinY: 20, MaxX: width, MaxY: 40},
			[...]outline.Point{{X: width, Y: 20}, {X: width, Y: 40}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, harden(shade(width, height, func(x, y float64) bool {
				return tt.line.MinX < x && x < tt.line.MaxX && tt.line.MinY < y && y < tt.line.MaxY
			}))).Dark
			if len(got) != 1 || !slices.Contains(got[0], tt.corners[0]) || !slices.Contains(got[0], tt.corners[1]) {
				t.Errorf("rings = %v, want one with %v", got, tt.corners)
			}
		})
	}
}

// 階調のない角の丸い四角の長い辺は、丸い所につられて傾かない
func TestTraceRoundedSquare(t *testing.T) {
	t.Parallel()
	inside := func(x, y float64) bool {
		dx, dy := max(20-x, x-100, 0), max(20-y, y-60, 0)
		return math.Hypot(dx, dy) < 15
	}
	got := mustTrace(t, harden(shade(120, 80, inside))).Dark
	if len(got) != 1 {
		t.Fatalf("rings = %v", got)
	}
	flat := 0.0
	for i, p := range got[0] {
		if q := got[0][(i+1)%len(got[0])]; p.Y == q.Y && (p.Y == 5 || p.Y == 75) {
			flat += math.Abs(p.X - q.X)
		}
	}
	if flat < 160 {
		t.Errorf("flat sides are %g long in total, want at least 160: %v", flat, got[0])
	}
}

// 角が 1 つだけの形。輪のどこから始まっても、その角を残す
func TestTraceOneCorner(t *testing.T) {
	t.Parallel()
	const center, r = 30, 20
	for _, to := range []outline.Point{{X: 1, Y: 1}, {X: -1, Y: 1}, {X: -1, Y: -1}, {X: 1, Y: -1}} {
		// 円に、中心から 1 辺が半径の四角を足す
		img := shade(center*2, center*2, func(x, y float64) bool {
			dx, dy := (x-center)*to.X, (y-center)*to.Y
			return math.Hypot(dx, dy) < r || (dx > 0 && dy > 0 && dx < r && dy < r)
		})
		got := mustTrace(t, img).Dark
		if len(got) != 1 {
			t.Fatalf("%v: rings = %v", to, got)
		}
		corner := outline.Point{X: center + r*to.X, Y: center + r*to.Y}
		near := func(p outline.Point) bool { return math.Hypot(p.X-corner.X, p.Y-corner.Y) < .1 }
		if !slices.ContainsFunc(got[0], near) {
			t.Errorf("%v: no point at %v: %v", to, corner, got[0])
		}
		// 円の 4 分の 3 と四角の 1 つ
		if a, want := area(got), r*r*(math.Pi*.75+1); math.Abs(a-want) > want*.01 || len(got[0]) > 24 {
			t.Errorf("%v: area = %g with %d points, want %g", to, a, len(got[0]), want)
		}
	}
}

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
			if got := trace.Toned(tt.in); got != tt.want {
				t.Errorf("Toned = %t, want %t", got, tt.want)
			}
		})
	}
}

type rgb [3]uint8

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
			if got := trace.Toned(tt.in); got != tt.want {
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

func shadeBy(width, height int, luma func(x, y int) int) trace.Image {
	img := trace.Image{Width: width, Height: height}
	for i := range width * height {
		img.Light = append(img.Light, uint8(luma(i%width, i/width)&0xff))
	}
	return img
}

// 上限のちょうどと、すぐ上
func TestTraceLimits(t *testing.T) {
	t.Parallel()
	square := picture("......", ".####.", ".####.", ".####.", ".####.", "......")
	ringed := picture("      ", " #### ", " #..# ", " #..# ", " #### ", "      ")
	points := func(img trace.Image) int {
		got := mustTrace(t, img)
		n := 0
		for _, r := range slices.Concat(got.Dark, got.Opaque) {
			n += len(r)
		}
		return n
	}
	// 左の端の列でつながった櫛。1 行おきに、行の両側を 1 回ずつ渡る
	comb := func(width, height int) trace.Image {
		return shadeBy(width, height, func(x, y int) int { return min(x, y%2) * 255 })
	}
	// 1 画素の点を、間と縁を 1 画素ずつ空けて並べたもの。1 つで 4 回渡るので、1,024×512 個で上限の 2^21 回にちょうど届く
	dots := func(columns, rows int) trace.Image {
		return shadeBy(columns*2+1, rows*2+1, func(x, y int) int { return 255 * (1 - x%2*(y%2)) })
	}
	tests := []struct {
		name string
		in   trace.Image
		most int
		want error
	}{
		{"points at the limit", square, 4, nil},
		{"points over the limit", square, 3, trace.ErrTooComplex},
		{"points of the opaque part at the limit", ringed, points(ringed), nil},
		{"points of the opaque part over the limit", ringed, points(ringed) - 1, trace.ErrTooComplex},
		{"long ring", comb(1000, 1000), plenty, nil},
		{"too long ring", comb(1050, 1050), plenty, trace.ErrTooComplex},
		{"rings at the limit", dots(1024, 512), plenty, nil},
		{"rings over the limit", dots(1024, 513), plenty, trace.ErrTooComplex},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := trace.Trace(tt.in, tt.most); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
