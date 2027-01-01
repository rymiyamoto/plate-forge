package svg_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

// 先に描いた黒を切り抜く塗り（白）になる色。境目は RGB の最小の成分が 240
func TestParseCutout(t *testing.T) {
	t.Parallel()
	tests := []struct {
		color string
		want  bool
	}{
		{"#fff", true},
		{"white", true},
		{"#fefefe", true},
		{"#f8f8f8", true},
		{"#f1f1f1", true},
		{"#f0f0f0", true},
		{"#efefef", false},
		{"#dddddd", false},
		{"#808080", false},
		{"#000", false},
		{"#efffff", false},
		{"#ffefff", false},
		{"#ffffef", false},
		{"#ff0", false},
		{"#ffffff80", true},
		{"#ffffff7f", false},
		{"#ffffff01", false},
		{"rgb(240 240 240)", true},
		{"rgb(239 240 240)", false},
		{"rgba(255, 255, 255, .5)", true},
		{"rgba(255, 255, 255, .49)", false},
		{"rgba(255, 255, 255, .1)", false},
		{"currentColor", false},
		{"url(#a)", false},
		{"tomato", false},
		{"gainsboro", false},
		{"snow", true},
		{"ghostwhite", true},
		{"whitesmoke", true},
		{"mintcream", true},
		{"ivory", true},
		{"floralwhite", true},
		{"lavenderblush", true},
		{"honeydew", true},
		{"azure", true},
		{"aliceblue", true},
		{"color(display-p3 1 1 1)", true},
		{"color(display-p3 1 1 1 / 0.5)", true},
		{"color(srgb 100% 100% 94%)", true},
		// 0.9392 × 255 = 239.496、0.9393 × 255 = 239.52
		{"color(srgb 1 1 0.9393)", true},
		{"color(srgb 1 0.9392 1)", false},
		{"color(srgb 0.9392 1 1)", false},
		{"color(srgb 2 2 2)", true},
		{"color(srgb 1 1)", false},
		{"color(srgb none 1 1)", false},
		{"color(xyz 1 1 1)", false},
		{"color()", false},
		{"lab(100 0 0)", false},
		{"hsl(0, 0%, 100%)", true},
		{"hsla(0, 0%, 100%, 0.5)", true},
		{"hsl(120deg 0 100)", true},
		{"hsl(0 0% 94%)", true},
		{"hsl(0 0% 93%)", false},
		// 最小の成分は 0.97 - s × 0.03
		{"hsl(0 100% 97%)", true},
		{"hsl(0 100% 96%)", false},
		{"hsl(0 0% 96%)", true},
		{"hsl(0 100% 50%)", false},
		{"hsl(0 100% 10%)", false},
		// 彩度と明度は 0〜100% に丸める
		{"hsl(0 -50% 90%)", false},
		{"hsl(0 -50% 95%)", true},
		{"hsl(0 200% 97%)", true},
		{"hsl(0 200% 96%)", false},
		{"hsl(0 100% 150%)", true},
		{"hsl(0 -100% -100%)", false},
		{"hsl(0 none 100%)", false},
		{"hsl(0 0% none)", false},
	}
	for _, tt := range tests {
		t.Run(tt.color, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(`<path d="M0 0H9V9Z"/><path d="M0 0H1V1Z" fill="` + tt.color + `"/>`)))
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Fills) != 2 || got.Fills[1].Cutout != tt.want {
				t.Errorf("fills = %v, want two and Cutout %t for the last", got.Fills, tt.want)
			}
		})
	}
}

func TestParseNamedColors(t *testing.T) {
	t.Parallel()
	for name, hex := range map[string]string{
		"black": "#000", "silver": "#c0c0c0", "gray": "#808080", "grey": "#808080", "white": "#fff", "maroon": "#800000",
		"red": "#f00", "purple": "#800080", "fuchsia": "#f0f", "green": "#008000", "lime": "#0f0", "olive": "#808000",
		"yellow": "#ff0", "navy": "#000080", "blue": "#00f", "teal": "#008080", "aqua": "#0ff", "orange": "#ffa500",
	} {
		in := wrap(`<path d="M0 0H1V1Z" fill="` + hex + `"/><path d="M0 0H1V1Z" fill="` + name + `"/>`)
		got, err := svg.Parse([]byte(in))
		if err != nil || len(got.Warnings) > 0 {
			t.Errorf("%s and %s: warnings = %v, err = %v", name, hex, got.Warnings, err)
		}
	}
}

// 長い色はないものとして扱う
func TestParseLongColor(t *testing.T) {
	t.Parallel()
	color := func(n int) string { return "x(" + strings.Repeat("1", n-len("x()")) + ")" }
	tests := []struct {
		name string
		size int
		want []string
	}{
		{"at the limit", 128, []string{svg.WarnMultipleColors}},
		{"over the limit", 129, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(`<path d="M0 0H1V1Z"/><path d="M0 0H1V1Z" fill="` + color(tt.size) + `"/>`)))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, tt.want)
			}
		})
	}
}

// 長い参照先は、見つからないものとして扱う
func TestParseLongReference(t *testing.T) {
	t.Parallel()
	// size は # を含む長さ
	body := func(size int) string {
		id := strings.Repeat("a", size-len("#"))
		return `<pattern id="` + id + `" width="1" height="1"><image width="20" height="20" href="@"/></pattern>` +
			`<rect width="20" height="20" fill="url(#` + id + `)"/>`
	}
	const tiled, solid = "#/##", "##/##"
	checkWarnings(t, []warningCase{
		{"under the limit", body(127), tiled, nil},
		{"at the limit", body(128), tiled, nil},
		{"over the limit", body(129), solid, []string{svg.WarnPaintServer}},
	})
}

func TestParsePaint(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkShown(t, []shownCase{
		{"fill none", with(`fill="none"`), false},
		{"fill none with spaces", with(`fill=" None "`), false},
		{"transparent", with(`fill="transparent"`), false},
		{"hex alpha zero", with(`fill="#1230"`), false},
		{"long hex alpha zero", with(`fill="#12345600"`), false},
		{"hex alpha", with(`fill="#12345601"`), true},
		{"rgba alpha zero", with(`fill="rgba(1, 2, 3, 0)"`), false},
		{"rgba alpha zero with an invalid channel", with(`fill="rgba(1, 2, x, 0)"`), false},
		{"rgba alpha", with(`fill="rgba(1, 2, 3, .1)"`), true},
		{"rgb slash alpha zero", with(`fill="rgb(1 2 3 / 0%)"`), false},
		{"hsla alpha zero", with(`fill="hsla(1, 2%, 3%, 0)"`), false},
		{"display-p3 black", with(`fill="color(display-p3 0 0 0)"`), true},
		{"invalid fill is ignored", with(`fill="#12"`), true},
		{"unclosed function is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1,2,3"/>`), false},
		{"invalid name is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="a1"/>`), false},
		{"name with a hyphen", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="a-b"/>`), true},
		{"invalid channel is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1,2,x)"/>`), false},
		{"invalid alpha is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1 2 3 / x)"/>`), false},
		{"invalid alpha is not transparent", with(`fill="rgb(1 2 3 / x)"`), true},
		{"missing alpha is not transparent", with(`fill="rgb(1 2 3 /)"`), true},
		{"negative alpha", with(`fill="rgb(1 2 3 / -1)"`), false},
		{"four channels are ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1 2 3 4 / 1)"/>`), false},
		{"hex with other letters is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="#ggg"/>`), false},
		{"hex with five digits is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="#12345"/>`), false},
		{"hex with nine digits is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="#123456789"/>`), false},
		{"currentColor", with(`fill="currentColor"`), true},
		{"transparent currentColor", group(`color="transparent"`, `<path d="M0 0H1V1Z" fill="currentColor"/>`), false},
		{
			"color cannot be a reference",
			group(`color="transparent"`, `<g color="url(#a)" fill="currentColor">`+shape+`</g>`),
			false,
		},
		{
			"invalid color inherits",
			group(`color="transparent"`, `<g color="#12" fill="currentColor">`+shape+`</g>`),
			false,
		},
		{
			"color cannot be currentColor",
			group(`color="transparent"`, `<g color="currentColor" fill="currentColor">`+shape+`</g>`),
			false,
		},
	})
}

func TestParseSameColors(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkCodes(t, []codeCase{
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
		{"last digit differs", fills("#000000", "#000001"), []string{svg.WarnMultipleColors}},
		{"channels split differently", fills("lab(1 23 4)", "lab(12 3 4)"), []string{svg.WarnMultipleColors}},
		{
			"two function colors",
			fills("color(display-p3 0 0 0)", "color(display-p3 0 0 1)"),
			[]string{svg.WarnMultipleColors},
		},
	})
}
