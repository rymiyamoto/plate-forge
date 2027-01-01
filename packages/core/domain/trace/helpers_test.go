package trace_test

import (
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

type rgb [3]uint8

func shadeBy(width, height int, luma func(x, y int) int) trace.Image {
	img := trace.Image{Width: width, Height: height}
	for i := range width * height {
		img.Light = append(img.Light, uint8(luma(i%width, i/width)&0xff))
	}
	return img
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
