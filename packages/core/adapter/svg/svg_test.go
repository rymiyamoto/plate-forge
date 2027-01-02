package svg_test

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"", "<svg/>", "\ufeff<?xml version='1.0'?><!DOCTYPE svg [<!ENTITY a \"b\">]><svg xmlns=\"&a;\"/>",
		path("M1 2L3 4H5V6C1 2 3 4 5 6S1 2 3 4Q1 2 3 4T5 6A1 2 3 0 1 4 5Z"),
		path("m.5.5-1-2 1e-3 1a1 1 0 01.5.5z"),
		wrap(`<g transform="matrix(1 2 3 4 5 6) rotate(1,2,3) skewX(4)" style="fill:rgb(1 2 3/.5);opacity:0.5">` +
			`<rect width="9%" height="9mm" rx="1"/></g>`),
		wrap(`<circle r="5"/><ellipse rx="1" ry="2"/><line x2="1" stroke="red"/><polygon points="1 2 3,4 5 6"/>`),
		wrap(`<svg:g xmlns:svg="http://www.w3.org/2000/svg"><svg:use/></svg:g><style><![CDATA[a]]></style><text>&lt;</text>`),
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := svg.Parse(data)
		if err == nil && len(got.Fills) == 0 {
			t.Error("no fills without an error")
		}
		checkDrawing(t, got)
	})
}

func TestParseWarnings(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkCodes(t, []codeCase{
		{"nothing", shape, nil},
		{"two colors, once", fills("#000", "#fff", "#000", "red"), []string{svg.WarnMultipleColors}},
		{
			"in order of appearance",
			`<image/><text/><use/><style/>` + fills("url(#a)", "red"),
			[]string{
				svg.WarnImage, svg.WarnText, svg.WarnUse, svg.WarnStyleElement, svg.WarnPaintServer, svg.WarnMultipleColors,
			},
		},
	})
}

// 上限のちょうどと、すぐ上
func TestParseLimits(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	const maxBytes, maxPoints = 10 << 20, 60_000
	const complexError = "svg is too complex: more than 60000 points"
	pad := func(n int) string {
		s := wrap(shape + "<!---->")
		return strings.Replace(s, "<!---->", "<!--"+strings.Repeat(" ", n-len(s))+"-->", 1)
	}
	zigzag := func(n int) string {
		return path("M0 0L" + strings.Repeat("1 1 2 0 ", (n-1)/2) + strings.Repeat("9 9", (n-1)%2))
	}
	// 曲線 1 本が何点になっても、合わせた数で止まる
	curves := func(n int) string { return path("M0 0" + strings.Repeat("c9 9 9-9 0 0", n)) }
	subpaths := func(n int) string { return path(strings.Repeat("M0 0H1", n/2)) + strings.Repeat(" ", n%2) }
	checkLimits(t, []limitCase{
		{"bytes at the limit", pad(maxBytes), ""},
		{"bytes over the limit", pad(maxBytes + 1), "svg must be at most 10485760 bytes"},
		{"points below the limit", zigzag(maxPoints - 1), ""},
		{"points at the limit", zigzag(maxPoints), ""},
		{"points over the limit", zigzag(maxPoints + 1), complexError},
		{"huge curve across the viewBox is not made coarse", path("M1e9 1e9C-1e9-1e9 1e9-1e9-1e9 1e9Z"), complexError},
		{"few curves", curves(100), ""},
		{"curves over the limit", curves(10_000), complexError},
		{"lines at the limit have no area", subpaths(maxPoints), svg.ErrNoShapes.Error()},
		{"lines over the limit", subpaths(maxPoints + 2), complexError},
		{"coordinate at the limit", path("M0 0H1e9V-1000000000Z"), ""},
		{"coordinate over the limit", path("M0 0H1000000001"), "number out of range"},
		{"coordinate below the limit", path("M0 0H1V-1000000001"), "number out of range"},
	})
}

// 画面が文言に置き換えるときのキーなので、変えると画面も直すことになる
func TestParseWarningCodes(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	tests := []struct {
		want string
		in   string
	}{
		{"svg_multiple_colors", wrap(shape + `<path d="M0 0H1V1Z" fill="red"/>`)},
		{"svg_style_element", wrap(`<style/>` + shape)},
		{"svg_stroke_only", wrap(`<path d="M0 0H9" stroke="red"/>` + shape)},
		{"svg_use", wrap(`<use/>` + shape)},
		{"svg_clip", wrap(`<g clip-path="url(#a)">` + shape + `</g>`)},
		{"svg_text", wrap(`<text/>` + shape)},
		{"svg_image", wrap(`<image/>` + shape)},
		{"svg_image_too_large", drawImages(shape + `<image href="` + sized(1<<13, 1<<13) + `"/>`)},
		{"svg_image_tones", drawImages(`<image href="` + uri(pixels("oo", "#o")) + `"/>` + shape)},
		{"svg_paint_server", wrap(`<path d="M0 0H1V1Z" fill="url(#a)"/>`)},
		{"svg_nested_svg", wrap(`<svg/>` + shape)},
		{"svg_entity", wrap(`&a;` + shape)},
		{"svg_root_transform", `<svg transform="scale(2)">` + shape + `</svg>`},
		{"svg_css_geometry", wrap(`<g style="scale:2">` + shape + `</g>`)},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{tt.want}; !slices.Equal(got.Warnings, want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, want)
			}
		})
	}
}

func TestParseNoShapesKeepsWarnings(t *testing.T) {
	t.Parallel()
	got, err := svg.Parse([]byte(wrap(`<text>a</text><path d="M0 0H9" stroke="red"/>`)))
	if !errors.Is(err, svg.ErrNoShapes) {
		t.Errorf("err = %v, want ErrNoShapes", err)
	}
	if want := []string{svg.WarnText, svg.WarnStrokeOnly}; !slices.Equal(got.Warnings, want) {
		t.Errorf("Warnings = %v, want %v", got.Warnings, want)
	}
	if got.ViewBox == nil {
		t.Error("ViewBox = nil")
	}
}

// どこから描き始めても比べられるよう、p から始まる輪にする
func startAt(r outline.Ring, p outline.Point) outline.Ring {
	i := slices.IndexFunc(r, func(q outline.Point) bool { return near(p, q) })
	if i < 0 {
		return r
	}
	return slices.Concat(r[i:], r[:i])
}

// 書き出すツールの癖をまねた自作のもの。どれも同じ「四角に丸い穴」と四角を描く
func TestParseExports(t *testing.T) {
	t.Parallel()
	tests := []struct {
		file string
		want []string
	}{
		{"illustrator.svg", []string{svg.WarnStyleElement}},
		{"inkscape.svg", nil},
		{"figma.svg", []string{svg.WarnClip, svg.WarnMultipleColors}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(filepath.Join("testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			got, err := svg.Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, tt.want)
			}
			if got.ViewBox == nil || *got.ViewBox != (outline.Rect{MinX: 0, MinY: -100, MaxX: 200, MaxY: 0}) {
				t.Errorf("ViewBox = %v", got.ViewBox)
			}
			if len(got.Fills) != 2 || len(got.Fills[0].Rings) != 2 || got.Fills[0].Rule != outline.EvenOdd {
				t.Fatalf("fills = %v, want a holed fill and a plain one", got.Fills)
			}
			checkCurve(t, got.Fills[0].Rings[1], curve{off: circleOff(50, 20), area: math.Pi * 400}, 170)
			plain := ring(120, 30, 180, 30, 180, 70, 120, 70)
			checkRings(t, []outline.Ring{got.Fills[0].Rings[0], startAt(got.Fills[1].Rings[0], plain[0])}, []outline.Ring{
				ring(10, 10, 90, 10, 90, 90, 10, 90), plain,
			})
		})
	}
}
