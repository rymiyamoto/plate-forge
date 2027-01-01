package svg_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

// 薄い白は、何も切り抜かないよう最初に描いたことにする
func TestParseFaintWhite(t *testing.T) {
	t.Parallel()
	const black, d = `<path d="M0 0H9V9Z"/>`, ` d="M0 0H1V1Z"/>`
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"opaque", `<path fill="#fff"` + d, false},
		{"fill-opacity at the limit", `<path fill="#fff" fill-opacity=".5"` + d, false},
		{"fill-opacity below the limit", `<path fill="#fff" fill-opacity=".499"` + d, true},
		{"fill-opacity in percent", `<path fill="#fff" fill-opacity="50%"` + d, false},
		{"lower fill-opacity in percent", `<path fill="#fff" fill-opacity="49%"` + d, true},
		{"opacity at the limit", `<path fill="#fff" opacity=".5"` + d, false},
		{"opacity below the limit", `<path fill="#fff" opacity=".499"` + d, true},
		{"product above the limit", `<path fill="#fff" opacity=".71" fill-opacity=".71"` + d, false},
		{"product below the limit", `<path fill="#fff" opacity=".7" fill-opacity=".7"` + d, true},
		{"product with the alpha", `<path fill="rgba(255,255,255,.7)" fill-opacity=".7"` + d, true},
		{"product with the group", `<g opacity=".7"><g><path fill="#fff" opacity=".7"` + d + `</g></g>`, true},
		{"group does not stay", `<g opacity=".1"/><path fill="#fff"` + d, false},
		{"above one", `<path fill="#fff" opacity="3" fill-opacity=".4"` + d, true},
		{"alpha above one", `<path fill="rgba(255,255,255,3)" fill-opacity=".4"` + d, true},
		{"display-p3", `<path fill="color(display-p3 1 1 1 / .4)"` + d, true},
		{"currentColor", `<path color="#ffffff66" fill="currentColor"` + d, true},
		{"not white", `<path fill="#000" opacity=".1"` + d, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(black + tt.in)))
			if err != nil {
				t.Fatal(err)
			}
			// 黒は x が 9 まで、もう一方は 1 まである
			if len(got.Fills) != 2 || (got.Fills[0].Rings[0][1].X == 1) != tt.want || got.Fills[0].Cutout != tt.want {
				t.Errorf("fills = %v, want the small one first: %t", got.Fills, tt.want)
			}
		})
	}
}

func TestParseFillWarnings(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkCodes(t, []codeCase{
		{"two colors", fills("#000", "#0f0"), []string{svg.WarnMultipleColors}},
		{"white and a color", fills("#fff", "#000", "#fff", "#000"), nil},
		{"white only", fills("#fff", "#fefefe"), nil},
		{"white and two colors", fills("#fff", "#000", "#fff", "red"), []string{svg.WarnMultipleColors}},
		{"white and a gradient", fills("#fff", "url(#a)"), []string{svg.WarnPaintServer}},
		{"clipped white", `<g clip-path="url(#a)">` + fills("#fff") + `</g>`, []string{svg.WarnClip}},
		{"invisible color", fills("#000", "none", "#fff0") + `<path d="M0 0H9" fill="red"/>`, nil},
		{"gradient", fills("URL(#a)"), []string{svg.WarnPaintServer}},
		{"unused gradient", `<defs><linearGradient id="a"><stop/></linearGradient></defs>` + shape, nil},
	})
}

func TestParseStrokeWarnings(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkCodes(t, []codeCase{
		{"stroke only", `<path d="M0 0H1V1Z" fill="none" stroke="red"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"gradient stroke only", `<path d="M0 0H1V1Z" fill="none" stroke="url(#a)"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"stroke of an empty path", `<path d="" stroke="red"/>` + shape, nil},
		{"stroke of a circle with a zero radius", `<circle r="0" stroke="red"/>` + shape, nil},
		{"stroke of an ellipse with a zero rx", `<ellipse rx="0" ry="1" stroke="red"/>` + shape, nil},
		{"stroke of an ellipse with a zero ry", `<ellipse rx="1" ry="0" stroke="red"/>` + shape, nil},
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
	})
}
