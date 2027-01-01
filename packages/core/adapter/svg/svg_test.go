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
	geometry := []string{svg.WarnCSSGeometry}
	css := func(style string) string { return `<path style="` + style + `" d="M0 0H1V1Z"/>` }
	rotated := func(attrs string) string { return `<path transform="rotate(9)" ` + attrs + ` d="M0 0H1V1Z"/>` }
	fills := func(colors ...string) string {
		const start, end = `<path d="M0 0H1V1Z" fill="`, `"/>`
		return start + strings.Join(colors, end+start) + end
	}
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"nothing", shape, nil},
		{
			"same color",
			fills("#000", "black", "#000000", "rgb(0,0,0)", "RGB(0% 0% 0%)", "#000f") +
				fills("#00000080", "rgba(0,0,0,.5)", "#000 icc-color(a)"),
			nil,
		},
		{"same rounded color", fills("#ff8000", "rgb(255, 127.6, -3)", "rgb(300 50.2% 0)"), nil},
		{"same small channel", fills("#0f1000", "rgb(15,16,0)"), nil},
		{"same named color", fills("grey", "gray", "#808080"), nil},
		{"same default color", shape + fills("black", "currentColor"), nil},
		{"same unknown color", fills("tomato", "Tomato"), nil},
		{"same unknown color in upper case", fills("azure", "AZURE"), nil},
		{"same opaque hex", fills("#fff", "#ffffffff"), nil},
		{"same function color", fills("hsl(1, 2%, 3%)", "HSL(1 2% 3%)"), nil},
		{"two colors", fills("#000", "#0f0"), []string{svg.WarnMultipleColors}},
		{"white and a color", fills("#fff", "#000", "#fff", "#000"), nil},
		{"white only", fills("#fff", "#fefefe"), nil},
		{"white and two colors", fills("#fff", "#000", "#fff", "red"), []string{svg.WarnMultipleColors}},
		{"white and a gradient", fills("#fff", "url(#a)"), []string{svg.WarnPaintServer}},
		{"clipped white", `<g clip-path="url(#a)">` + fills("#fff") + `</g>`, []string{svg.WarnClip}},
		{"two colors, once", fills("#000", "#fff", "#000", "red"), []string{svg.WarnMultipleColors}},
		{"last digit differs", fills("#000000", "#000001"), []string{svg.WarnMultipleColors}},
		{"channels split differently", fills("lab(1 23 4)", "lab(12 3 4)"), []string{svg.WarnMultipleColors}},
		{
			"two function colors",
			fills("color(display-p3 0 0 0)", "color(display-p3 0 0 1)"),
			[]string{svg.WarnMultipleColors},
		},
		{"invisible color", fills("#000", "none", "#fff0") + `<path d="M0 0H9" fill="red"/>`, nil},
		{"style element", `<style>.a{fill:red}</style>` + shape, []string{svg.WarnStyleElement}},
		{"style element in defs", `<defs><style/><style/></defs>` + shape, []string{svg.WarnStyleElement}},
		{"foreign style element", `<x:style xmlns:x="urn:x"/>` + shape, nil},
		{"stroke only", `<path d="M0 0H1V1Z" fill="none" stroke="red"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"gradient stroke only", `<path d="M0 0H1V1Z" fill="none" stroke="url(#a)"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"stroke of an empty path", `<path d="" stroke="red"/>` + shape, nil},
		{"stroke with fill", `<path d="M0 0H1V1Z" stroke="red"/>`, nil},
		{"stroke of white", shape + `<path d="M0 0H1V1Z" fill="#fff" stroke="red"/>`, []string{svg.WarnStrokeOnly}},
		{"stroke of white below", `<path d="M0 0H1V1Z" fill="#fff" stroke="red"/>` + shape, []string{svg.WarnStrokeOnly}},
		{
			"gradient stroke of faint white",
			`<path d="M0 0H1V1Z" fill="#fff" fill-opacity=".1" stroke="url(#a)"/>` + shape, []string{svg.WarnStrokeOnly},
		},
		{"white stroke of white", `<path d="M0 0H1V1Z" fill="#fff" stroke="#f0f0f0"/>` + shape, nil},
		{"gray stroke of white", `<path d="M0 0H1V1Z" fill="#fff" stroke="#efefef"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"no stroke width of white", `<path d="M0 0H1V1Z" fill="#fff" stroke="red" stroke-width="0"/>` + shape, nil},
		{
			"stroke of white and one curve",
			`<path d="M0 0H1V1Z" fill="#fff" stroke="red"/><path d="M0 0C0 9 9 9 9 0"/>`, []string{svg.WarnStrokeOnly},
		},
		{"stroke of white only", `<path d="M0 0H1V1Z" fill="#fff" stroke="red"/>`, nil},
		{"stroke of white and a line", `<path d="M0 0H1V1Z" fill="#fff" stroke="red"/><path d="M0 0L9 9"/>`, nil},
		{
			"stroke of white and a color outside the viewBox",
			`<path d="M0 0H1V1Z" fill="#fff" stroke="red"/><path d="M200 0H201V1Z"/>`, nil,
		},
		{
			"stroke of white over a hidden shape",
			shape + `<rect width="9" height="9" fill="#fff" stroke="red"/>`, []string{svg.WarnStrokeOnly},
		},
		{"line", `<line x1="1" y1="2" x2="3" y2="4" stroke="red"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"line with a gradient stroke", `<path d="M0 0H9" stroke="url(#a)"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"line without stroke", `<line x1="1" y1="2" x2="3" y2="4"/>` + shape, nil},
		{"stroke width zero", `<path d="M0 0H1V1Z" fill="none" stroke="red" stroke-width="0px"/>` + shape, nil},
		{
			"stroke width",
			`<path d="M0 0H1V1Z" fill="none" stroke="red" stroke-width=".1px"/>` + shape,
			[]string{svg.WarnStrokeOnly},
		},
		{"stroke opacity zero", `<path d="M0 0H1V1Z" fill="none" stroke="red" stroke-opacity="0"/>` + shape, nil},
		{"hidden stroke", `<path d="M0 0H1V1Z" fill="none" stroke="red" visibility="hidden"/>` + shape, nil},
		{"use", `<use href="#a"/><use href="#b"/>` + shape, []string{svg.WarnUse}},
		{"text", `<text>a<tspan>b</tspan></text>` + shape, []string{svg.WarnText}},
		{"image", `<image/>` + shape, []string{svg.WarnImage}},
		{
			"hidden use, text and image",
			`<g visibility="hidden"><use/><text/><image/></g><g display="none"><use/><text/><image/></g>` + shape,
			nil,
		},
		{"unused use, text and image", `<defs><use/><text/><image/></defs>` + shape, nil},
		{"clip path", `<path clip-path="url(#a)" d="M0 0H1V1Z"/>`, []string{svg.WarnClip}},
		{"clip path of a group", `<g style="clip-path:url(#a)"><g>` + shape + `</g></g>`, []string{svg.WarnClip}},
		{"mask", `<g mask="url(#a)">` + shape + `</g>`, []string{svg.WarnClip}},
		{"no clip path or mask", `<g mask="none" clip-path="None">` + shape + `</g>`, nil},
		{"clip path by a shape", `<g clip-path="inset(5%)">` + shape + `</g>`, []string{svg.WarnClip}},
		{"clip path canceled in style", `<g clip-path="url(#a)" style="clip-path:none">` + shape + `</g>`, nil},
		{"empty clip path", `<g clip-path="">` + shape + `</g>`, nil},
		{"clip path without shapes", `<g clip-path="url(#a)"/>` + shape, nil},
		{"gradient", fills("URL(#a)"), []string{svg.WarnPaintServer}},
		{"unused gradient", `<defs><linearGradient id="a"><stop/></linearGradient></defs>` + shape, nil},
		{"nested svg", `<svg x="1">` + shape + `</svg>`, []string{svg.WarnNestedSVG}},
		{"entity in style", `<path style="&amp;a;&st0;" d="M0 0H1V1Z"/>`, []string{svg.WarnEntity}},
		{"entity in fill", `<path fill="&c;" d="M0 0H1V1Z"/>`, []string{svg.WarnEntity}},
		{"entity of a group", `<g style="&st0;">` + shape + `</g>` + shape, []string{svg.WarnEntity}},
		{"entity of an unfilled shape", `<path fill="none" style="&st0;" d="M0 0H1V1Z"/>` + shape, []string{svg.WarnEntity}},
		{"entity in other attributes", `<path id="&c;" class="&st0;" d="M0 0H1V1Z"/>`, nil},
		{"entity of an empty group", `<g style="&st0;"/>` + shape, nil},
		{"entity in defs", `<defs style="&st0;"><path style="&st0;" d="M0 0H1V1Z"/></defs>` + shape, nil},
		{"entity of hidden shapes", `<g style="&st0;"><path visibility="hidden"/><path display="none"/></g>` + shape, nil},
		{"entity as content", `<g>a &lt; &#38; & b &shape;</g>` + shape, []string{svg.WarnEntity}},
		{"entity before a comment", `&shape;<!-- a -->` + shape, []string{svg.WarnEntity}},
		{"references in content", `<g>&amp;&lt;&gt;&quot;&apos;&#65;&#x41; &; & a; &a</g>` + shape, nil},
		{"entity in CDATA", `<![CDATA[&a;]]>` + shape, nil},
		{
			"entity in undrawn content",
			`<title>&a;</title><defs>&a;<g>&a;</g></defs><g display="none">&a;</g><path>&a;</path>` + shape, nil,
		},
		{"entity in text", `<text>&a;</text>` + shape, []string{svg.WarnText}},
		{"escaped ampersand is not an entity", `<path style="&amp;st0;" d="M0 0H1V1Z"/>`, nil},
		{"css transform", css("transform:translate(5px,5px)"), geometry},
		{"css transform of a group", `<g style="Rotate:9deg">` + shape + `</g>` + shape, geometry},
		{"css transform of a nested group", `<g style="scale:2"><g>` + shape + `</g></g>`, geometry},
		{"css translate", css("translate:5px"), geometry},
		{"css transform cancels the attribute", rotated(`style="transform:none"`), geometry},
		{"css transform none", css("transform:rotate(9deg);transform: None;translate:none;rotate:none;scale:none"), nil},
		{"last css transform wins", css("transform:none;transform:rotate(9deg)"), geometry},
		{"empty css transform", css("transform:"), nil},
		{"css path", css("d:none"), geometry},
		{"css size without attributes", `<rect style="width:10px;height:10px"/>` + shape, geometry},
		{"css x", `<rect width="1" height="1" style="x:1px"/>`, geometry},
		{"css y and radii of a rect", `<rect width="1" height="1" style="y:1px"/>`, geometry},
		{"css circle", `<circle r="1" style="cx:1px"/>`, geometry},
		{"css circle radius", `<circle style="r:1px"/>` + shape, geometry},
		{"css ellipse", `<ellipse rx="1" ry="1" style="cy:1px"/>`, geometry},
		{"css size of other elements", `<g style="x:1px;width:9px">` + shape + `</g>` + css("width:9px"), nil},
		{"transform-origin", rotated(`transform-origin="50 50"`), geometry},
		{"transform-origin in style", rotated(`transform-origin="0" style="transform-origin:center"`), geometry},
		{
			"transform-origin of a group",
			`<g transform="scale(2)" transform-origin="0 1px">` + shape + `</g>`, geometry,
		},
		{"transform-origin at zero", rotated(`transform-origin="5" style="transform-origin: 0px 0%"`), nil},
		{"transform-origin without transform", `<path transform-origin="5 5" d="M0 0H1V1Z"/>`, nil},
		{"transform-origin of a move", `<path transform="translate(1 2)" transform-origin="5" d="M0 0H1V1Z"/>`, nil},
		{"css transform of an unfilled shape", `<path fill="none" style="scale:2" d="M0 0H1V1Z"/>` + shape, nil},
		{"css transform in defs", `<defs>` + css("scale:2") + `</defs>` + shape, nil},
		{"unknown elements", `<sodipodi:namedview xmlns:sodipodi="urn:x"/><filter/>` + shape, nil},
		{
			"in order of appearance",
			`<image/><text/><use/><style/>` + fills("url(#a)", "red"),
			[]string{
				svg.WarnImage, svg.WarnText, svg.WarnUse, svg.WarnStyleElement, svg.WarnPaintServer, svg.WarnMultipleColors,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(tt.in)))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, tt.want)
			}
		})
	}
}

// 画面が文言に置き換えるときの鍵なので、変えると画面も直すことになる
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

// 書き出す道具の癖をまねた自作のもの。どれも同じ「四角に丸い穴」と四角を描く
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
