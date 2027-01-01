package svg_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

// 縦に 2 画素の黒い点を、間を空けて並べた絵。点と外の縁は、輪郭がどれも 4 点になる
func dotted(columns, rows int) string {
	line := strings.Repeat(".#", columns) + "."
	blank := strings.Repeat(".", len(line))
	return uri(draw(1, append(slices.Repeat([]string{blank, line, line}, rows), blank)...))
}

func TestParseImage(t *testing.T) {
	t.Parallel()
	const box = `x="10" y="10" width="20" height="20"`
	const black = `<path d="M0 0H60V40H0Z"/>`
	ratio := func(size, value string) string {
		return `<image ` + size + ` preserveAspectRatio="` + value + `" href="@"/>`
	}
	const wide, tall = `width="60" height="20"`, `width="20" height="40"`
	checkImages(t, []imageCase{
		{"href", `<image ` + box + ` href="@"/>`, "/.#/.##"},
		{"xlink:href", `<image ` + box + ` xlink:href="@"/>`, "/.#/.##"},
		{"other prefix", `<image xmlns:l="http://www.w3.org/1999/xlink" ` + box + ` l:href="@"/>`, "/.#/.##"},
		{"href over xlink:href", `<image ` + box + ` xlink:href="a.png" href="@"/>`, "/.#/.##"},
		{"spaces around the data", `<image ` + box + ` href=" @ "/>`, "/.#/.##"},
		{"size of the image", `<image transform="scale(2.5)" href="@"/>`, "#/##"},
		{"width only", `<image width="40" href="@"/>`, "##/##/####/####"},
		{"height only", `<image height="40" href="@"/>`, "##/##/####/####"},
		{"narrow width only", `<image transform="scale(40)" width=".5" href="@"/>`, "#/##"},
		{"low height only", `<image transform="scale(40)" height=".5" href="@"/>`, "#/##"},
		{"percent", `<image x="50%" y="25%" width="50%" height="50%" href="@"/>`, "/...#/...##"},
		{"no width", `<image width="0" height="20" href="@"/>`, ""},
		{"no height", `<image width="20" height="0" href="@"/>`, ""},
		{"centered", ratio(wide, ""), "..#/..##"},
		{"xMidYMid", ratio(wide, "xMidYMid"), "..#/..##"},
		{"xMinYMid", ratio(wide, "xMinYMid meet"), "#/##"},
		{"xMaxYMid", ratio(wide, "xMaxYMid"), "....#/....##"},
		{"xMidYMin", ratio(tall, "xMidYMin"), "#/##"},
		{"centered in a tall box", ratio(tall, "xMinYMid"), "/#/##"},
		{"xMidYMax", ratio(tall, "xMidYMax"), "//#/##"},
		{"defer", ratio(tall, "defer xMidYMax"), "//#/##"},
		{"stretched", ratio(`width="60" height="20"`, "none"), "###/######"},
		{"slice at the start", ratio(`width="40" height="20"`, "xMinYMin slice"), "##/##"},
		{"slice at the end", ratio(`width="40" height="20"`, "xMinYMax slice"), "####/####"},
		{"slice a wide image", `<image width="20" height="20" preserveAspectRatio="xMaxYMid slice" href="^"/>`, "##/##"},
		{
			"slice a wide image at the start", black +
				`<image x="-20" width="20" height="20" preserveAspectRatio="xMinYMid slice" href="^"/>`,
			"######/######/######/######",
		},
		{"slice below the cut part", ratio(`y="20" width="40" height="20"`, "xMinYMax slice"), "//####/####"},
		{"transform", `<image transform="translate(20 0) rotate(90)" width="20" height="20" href="@"/>`, "##/#"},
		{
			"transform of a group", `<g transform="translate(20 10)"><image width="20" height="20" href="@"/></g>`,
			"/..#/..##",
		},
		{"light cuts what is below", black + `<image ` + box + ` href="@"/>`, "######/##.###/######/######"},
		{"transparent leaves what is below", black + `<image ` + box + ` href="~"/>`, "######/######/#.####/######"},
		{"later shapes stay", `<image ` + box + ` href="@"/><path d="M20 10h10v10h-10Z"/>`, "/.##/.##"},
		{"half opaque", black + `<image opacity=".5" ` + box + ` href="@"/>`, "######/##.###/######/######"},
		{"less opaque", black + `<image opacity=".49" ` + box + ` href="@"/>`, "######/######/######/######"},
		{"transparent image", `<image opacity="0" ` + box + ` href="@"/>` + `<path d="M0 0H10V10H0Z"/>`, "#"},
		{"fill does not matter", `<image fill="none" ` + box + ` href="@"/>`, "/.#/.##"},
		{"hidden", `<image visibility="hidden" href="a"/><image display="none" href="a"/><path d="M0 0H10V10H0Z"/>`, "#"},
	})
}

// 20×20 画素。黒い点の大きさは size で、3 画素おきに置く
func dots(size int, background string) string {
	const width = 20
	rows := make([]string, width)
	for y := range rows {
		row := []byte(strings.Repeat(background, width))
		for x := range row {
			if y%(size+3) >= 3 && x%(size+3) >= 3 {
				row[x] = '#'
			}
		}
		rows[y] = string(row)
	}
	return uri(draw(1, rows...))
}

// 盛り上がる所が残るか。白しかなければ、白が盛り上がる
func TestParseSpecks(t *testing.T) {
	t.Parallel()
	const (
		black = `<path d="M0 0H60V40H0Z"/>`
		white = `<path fill="#fff" d="M40 0H60V20H40Z"/>`
	)
	img := func(attrs, href string) string {
		return `<image width="20" height="20" ` + attrs + ` href="` + href + `"/>`
	}
	specks := dots(1, ".")
	tests := []struct {
		name string
		body string
		// 描く順の、切り抜く塗りか
		want []bool
	}{
		{"specks", img("", specks), nil},
		{"faint specks", img(`opacity=".4"`, specks), nil},
		{"specks in a pattern", `<pattern id="p" width="1" height="1" viewBox="0 0 20 20">` + img("", specks) +
			`</pattern><path d="M0 0H40V20Z" fill="url(#p)"/>`, []bool{true}},
		{
			"specks in a cut image", `<image width="40" height="20" preserveAspectRatio="xMinYMin slice" href="` +
				specks + `"/>`, nil,
		},
		{"use of specks", `<defs>` + img(`id="a"`, specks) + `</defs><use href="#a"/>`, nil},
		{"specks and a white shape", img("", specks) + white, []bool{true}},
		{"specks over a black shape", black + img("", specks), []bool{false, true}},
		{"specks under a black shape", img("", specks) + black, []bool{true, false}},
		{"specks and a white image", img("", specks) + img(`x="30"`, uri(pixels(".."))), []bool{true}},
		{"white image", img("", uri(pixels(".."))), []bool{true}},
		{"specks on a transparent background", img("", dots(1, " ")), nil},
		{"dots of 2×2 pixels", img("", dots(2, ".")), []bool{true, false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(drawImages(tt.body)))
			if (len(tt.want) == 0) != errors.Is(err, svg.ErrNoShapes) || (len(tt.want) > 0 && err != nil) {
				t.Fatalf("err = %v, want fills %v", err, tt.want)
			}
			var cutouts []bool
			for _, f := range got.Fills {
				cutouts = append(cutouts, f.Cutout)
			}
			if !slices.Equal(cutouts, tt.want) || len(got.Warnings) > 0 {
				t.Errorf("cutouts = %v, want %v, warnings %v", cutouts, tt.want, got.Warnings)
			}
		})
	}
}

func TestParseUseOfImage(t *testing.T) {
	t.Parallel()
	const def = `<defs><image id="a" x="10" width="20" height="20" href="@"/></defs>`
	checkImages(t, []imageCase{
		{"use", def + `<use href="#a"/>`, ".#/.##"},
		{"use before the image", `<use xlink:href="#a"/>` + def, ".#/.##"},
		{"moved", def + `<use href="#a" x="10" y="50%"/>`, "//..#/..##"},
		{"transform before moving", def + `<use href="#a" x="10" transform="scale(2)"/>`, "....##/....##/....##/....##"},
		{"twice", def + `<use href="#a" x="-10"/><use href="#a" x="20" y="20"/>`, "#/##/...#/...##"},
		{"image drawn too", `<image id="a" width="20" height="20" href="@"/><use href="#a" x="40"/>`, "#...#/##..##"},
		{"first of the same id", def + `<image id="a" display="none" href="~"/><use href="#a"/>`, ".#/.##"},
		{
			"images of the same id drawn", `<image id="a" width="20" height="20" href="@"/>` +
				`<image id="a" x="40" width="20" height="20" href="~"/>`, "#...#/##...#",
		},
		{"ids in order", `<defs><image id="c"/><image id="b"/></defs>` + def + `<use href="#a"/>`, ".#/.##"},
		{"same id on other elements", `<g id="a"/><symbol id="a"/>` + def + `<use href="#a"/>`, ".#/.##"},
		{"use of an image with a prefix", strings.Replace(def, "<image", `<s:image xmlns:s="http://www.w3.org/2000/svg"`, 1) +
			`<use href="#a"/>`, ".#/.##"},
		{"hidden use", def + `<use visibility="hidden" href="#a"/><path d="M0 0H10V10H0Z"/>`, "#"},
		{
			"hidden image", `<defs><image id="a" visibility="hidden" width="20" height="20" href="@"/>` +
				`<image id="b" display="none" width="20" height="20" href="@"/></defs>` +
				`<use href="#a"/><use href="#b"/><path d="M0 0H10V10H0Z"/>`, "#",
		},
		{
			"visible image of a hidden use", `<defs><image id="a" visibility="visible" width="20" height="20" ` +
				`href="@"/></defs><use visibility="hidden" href="#a"/>`, "#/##",
		},
		{
			"opacity of both", `<path d="M0 0H60V20H0Z"/><defs>` +
				`<image id="a" opacity=".7" width="20" height="20" href="@"/></defs>` +
				`<use href="#a" opacity=".7"/><use href="#a" opacity=".8" x="20"/>`, "###.##/######",
		},
	})
}

// 入れ子の pattern。いちばん外の p1 を最後に使う
func nest(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `<pattern id="p%d" width="1" height="1" viewBox="0 0 8 8"><image href="@"/>`, i+1)
	}
	fmt.Fprintf(&b, "%s%s", strings.Repeat(`<g/>`, 3000), strings.Repeat(`</pattern>`, n))
	for i := range n - 1 {
		fmt.Fprintf(&b, `<rect y="99" width="1" height="1" fill="url(#p%d)"/>`, n-i)
	}
	return b.String()
}

// 中身のない大きな画像で先に画素を使い、残りを 4,096 画素にする。中身がないので WarnImage が 1 つ出る
func fewPixels() string { return `<image href="` + sized(4096, 4095) + `"/>` }

// 2 回数えると残りの画素を超える大きさの画像。1 枚につき 1 回しか数えない
func TestParseImageOnce(t *testing.T) {
	t.Parallel()
	const size = `width="10" height="10" preserveAspectRatio="none" `
	img := `<image id="a" ` + size + `href="` + uri(pixels(slices.Repeat([]string{"########"}, 17)...)) + `"/>`
	fill := func(x, id string) string {
		return `<rect x="` + x + `" width="10" height="10" fill="url(#` + id + `)"/>`
	}
	const one = `width="1" height="1"`
	tests := []struct{ name, body string }{
		{"image and use", img + `<use href="#a" x="20"/>`},
		{"use and image", `<use href="#a" x="20"/>` + img},
		{"image and pattern", img + `<pattern id="p" ` + one + `><use href="#a"/></pattern>` + fill("20", "p")},
		{"same pattern", `<pattern id="p" ` + one + `>` + img + `</pattern>` + fill("0", "p") + fill("20", "p")},
		{
			"patterns with the content of another", `<pattern id="q" ` + one + `>` + strings.Replace(img, `id="a" `, "", 1) +
				`</pattern><pattern id="p" href="#q"/><pattern id="r" href="#q"/>` + fill("0", "p") + fill("20", "r"),
		},
		{
			"patterns using an image", `<defs>` + img + `</defs><pattern id="p" ` + one + `><use href="#a"/></pattern>` +
				`<pattern id="r" ` + one + `><use href="#a"/></pattern>` + fill("0", "p") + fill("20", "r"),
		},
	}
	cases := make([]warningCase, len(tests))
	for i, tt := range tests {
		cases[i] = warningCase{tt.name, fewPixels() + tt.body, "#.#", []string{svg.WarnImage}}
	}
	checkWarnings(t, cases)
}

func TestParseImageWarnings(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H10V10H0Z"/>`
	img := func(href string) string { return shape + `<image width="20" height="20" href="` + href + `"/>` }
	raw := pixels("#.", "##")
	const def = `<image id="a" width="8" height="8" href="@"/>`
	fill := func(attrs, content string) string {
		return shape + `<defs><pattern id="p" ` + attrs + `>` + content + `</pattern></defs>` +
			`<rect x="20" width="20" height="20" fill="url(#p)"/>`
	}
	const one = `width="1" height="1"`
	const omitted, solid = "#", "#.##/..##"
	const target = `<pattern id="q" width="1" height="1" viewBox="0 0 8 8"><image href="@"/></pattern>`
	checkWarnings(t, []warningCase{
		{"no href", shape + `<image/>`, omitted, []string{svg.WarnImage}},
		{"jpeg", img(uri([]byte("\xff\xd8\xff\xe0"))), omitted, []string{svg.WarnImage}},
		{"cut png", img(uri(raw[:len(raw)-20])), omitted, []string{svg.WarnImage}},
		{"bad width", shape + `<image width="a" href="@"/>`, omitted, []string{svg.WarnImage}},
		{"bad transform", shape + `<image transform="a" href="@"/>`, omitted, []string{svg.WarnImage}},
		{
			"css transform", shape + `<image style="scale:2" width="20" height="20" href="@"/>`, "#/##",
			[]string{svg.WarnCSSGeometry},
		},
		{"unreadable with a css transform", shape + `<image style="scale:2"/>`, omitted, []string{svg.WarnImage}},
		{"clipped", shape + `<image clip-path="url(#c)" width="20" height="20" href="@"/>`, "#/##", []string{svg.WarnClip}},
		{
			"use of a clipped image", shape + `<defs><image id="a" clip-path="url(#c)" width="20" height="20" href="@"/>` +
				`</defs><use href="#a"/>`, "#/##", []string{svg.WarnClip},
		},
		{
			"use of an image with entities and css", shape + `<defs><image id="a" style="&a;" width="20" height="20" ` +
				`transform="rotate(0)" href="@"/><image id="b" style="x:9px" width="20" height="20" href="@"/></defs>` +
				`<use href="#a"/><use href="#b"/>`, "#/##", []string{svg.WarnEntity, svg.WarnCSSGeometry},
		},
		{"entity", shape + `<image style="&a;" width="20" height="20" href="@"/>`, "#/##", []string{svg.WarnEntity}},
		{
			"clipped pattern", strings.Replace(fill(one+` viewBox="0 0 8 8"`, def), "<rect", `<rect clip-path="url(#c)"`, 1),
			"#.#/..##", []string{svg.WarnClip},
		},
		{
			"tones", shape + `<image width="20" height="20" href="` + uri(pixels("oo", "#o")) + `"/>`, "/#",
			[]string{svg.WarnImageTones},
		},

		{"other attribute ending in href", shape + `<image xhref="@"/>`, omitted, []string{svg.WarnImage}},
		{"use of nothing", shape + `<use href="#b"/>` + `<defs>` + def + `</defs>`, omitted, []string{svg.WarnUse}},
		{
			"use of another element", shape + `<g id="a"><image display="none"/></g><use href="#a"/>`, omitted,
			[]string{svg.WarnUse},
		},
		{"use of a pattern", fill(one+` viewBox="0 0 8 8"`, def) + `<use href="#p"/>`, "#.#/..##", []string{svg.WarnUse}},
		{
			"use with a bad place", shape + `<defs>` + def + `</defs><use x="a" href="#a"/>`, omitted,
			[]string{svg.WarnImage},
		},
		{
			"use with a bad transform", shape + `<defs>` + def + `</defs><use transform="a" href="#a"/>`, omitted,
			[]string{svg.WarnImage},
		},
		{
			"use of an unreadable image", shape + `<defs><image id="a"/></defs><use href="#a"/><use href="#a"/>`, omitted,
			[]string{svg.WarnImage},
		},
		{
			"use of an image without data", shape + `<defs><image id="a" href="` + sized(4096, 4096) + `"/></defs>` +
				`<use href="#a"/><use href="#a"/>`, omitted, []string{svg.WarnImage},
		},
		{
			"use of an image without an id", shape + `<defs><image href="@"/><image id="" href="@"/></defs><use href="#"/>`,
			omitted, []string{svg.WarnUse},
		},
		{"use of another file", shape + `<defs>` + def + `</defs><use href="a"/>`, omitted, []string{svg.WarnUse}},
		{"unused unreadable image", shape + `<defs><image id="a"/><pattern id="p"><image/></pattern></defs>`, omitted, nil},

		{
			"no pattern", shape + `<image display="none"/><rect x="20" width="20" height="20" fill="url(#p)"/>`, solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"pattern in another file", fill(`href="q"`, "") + `<pattern id="q" ` + one + `>` + def + `</pattern>`, solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"paint in another file", strings.Replace(fill(one, def), "url(#p)", "url(p)", 1), solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"too long chain of patterns", shape + chain(9) + `<rect x="20" width="20" height="20" fill="url(#p1)"/>`, solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"broken shape in the pattern", fill(one, def+`<path d="x"/>`), solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{"deepest nested patterns", nest(5) + `<path fill="url(#p1)" d="M0 0H20V20H0Z"/>`, "#/##", nil},
		{
			"too deeply nested patterns", nest(6) + `<path fill="url(#p1)" d="M0 0H20V20H0Z"/>`, "##/##",
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{"empty pattern", fill(one, ""), solid, []string{svg.WarnMultipleColors, svg.WarnPaintServer}},
		{"shape in the pattern", fill(one, def+shape), solid, []string{svg.WarnMultipleColors, svg.WarnPaintServer}},
		{
			"text in the pattern", fill(one, def+`<text>a</text>`), solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{"use in the pattern", fill(one, def+`<use/>`), solid, []string{svg.WarnMultipleColors, svg.WarnPaintServer}},
		{
			"line in the pattern", fill(one, def+`<path d="M0 0H9" stroke="red"/>`), solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"svg in the pattern", fill(one, `<svg>`+def+`</svg>`), solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{"two images in the pattern", fill(one, def+def), solid, []string{svg.WarnMultipleColors, svg.WarnPaintServer}},
		{
			"hidden pattern", fill(one+` visibility="hidden"`, def), solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"shape instead of the content of another pattern", fill(one+` href="#q"`, shape) + target, solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"two images instead of the content of another pattern", fill(one+` href="#q"`, def+def) + target, solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"fill with an image", shape + target + `<image id="p" display="none" href="#q"/>` +
				`<rect x="20" width="20" height="20" fill="url(#p)"/>`, solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"style element in the pattern", fill(one+` viewBox="0 0 8 8"`, def+`<style/>`), "#.#/..##",
			[]string{svg.WarnStyleElement},
		},
		{
			"hidden image in the pattern", fill(one, `<g display="none">`+def+`</g>`), solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"pattern in the pattern", fill(one, def+`<path fill="url(#p)" d="M0 0H1V1Z"/>`), solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{
			"patterns in a loop", fill(`href="#q"`, "") + `<pattern id="q" href="#p"/><image display="none"/>`, solid,
			[]string{svg.WarnMultipleColors, svg.WarnPaintServer},
		},
		{"unreadable image in the pattern", fill(one, `<image href="a.png"/>`), omitted, []string{svg.WarnImage}},
		{
			"tones in the pattern", fill(one+` viewBox="0 0 8 8"`, `<image href="`+uri(pixels("oo", "#o"))+`"/>`),
			"#/..#", []string{svg.WarnImageTones},
		},
		{"pattern without a size", fill("", def), omitted, []string{svg.WarnImage}},
		{"pattern without a width", fill(`width="0" height="1"`, def), omitted, []string{svg.WarnImage}},
		{"pattern without a height", fill(`width="1" height="0"`, def), omitted, []string{svg.WarnImage}},
		{"pattern with a bad height", fill(`width="1" height="a"`, def), omitted, []string{svg.WarnImage}},
		{"pattern with a bad place", fill(one+` x="b"`, def), omitted, []string{svg.WarnImage}},
		{
			"pattern with a bad place in user space", fill(`patternUnits="userSpaceOnUse" x="b" width="9" height="9"`, def),
			omitted, []string{svg.WarnImage},
		},
		{"pattern with a bad size", fill(`width="a" height="1"`, def), omitted, []string{svg.WarnImage}},
		{"pattern with a bad viewBox", fill(one+` viewBox="0 0 0 1"`, def), omitted, []string{svg.WarnImage}},
		{"pattern with a bad transform", fill(one+` patternTransform="a"`, def), omitted, []string{svg.WarnImage}},
		{
			"pattern with an overflowing transform",
			fill(one+` patternTransform="`+strings.Repeat("scale(1e9)", 40)+`"`, def), omitted, []string{svg.WarnImage},
		},
		{"flat pattern", fill(one+` patternTransform="scale(0)"`, def), omitted, nil},
		{"flat mirrored pattern", fill(one+` patternTransform="scale(-1 0)"`, def), omitted, nil},
		{
			"line around the pattern", strings.Replace(fill(one+` viewBox="0 0 8 8"`, def), ` fill="url(#p)"`, ` `+
				`stroke="red" fill="url(#p)"`, 1),
			"#.#/..##", []string{svg.WarnStrokeOnly},
		},
		{
			"gradient around the pattern",
			strings.Replace(fill(one+` viewBox="0 0 8 8"`, def), "<rect", `<rect stroke="url(#g)"`, 1), "#.#/..##",
			[]string{svg.WarnStrokeOnly},
		},
		{
			"tiny tiles",
			fill(`patternUnits="userSpaceOnUse" width=".01" height=".01"`, `<image width=".01" height=".01" href="@"/>`),
			omitted, []string{svg.WarnImageTooLarge},
		},
	})
}

func TestParseImageLimits(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H10V10H0Z"/>`
	const def = `<image id="a" width="8" height="8" href="@"/>`
	const omitted = "#"
	img := func(href string) string { return shape + `<image width="20" height="20" href="` + href + `"/>` }
	const cut = `<image id="a" width="20" height="20" preserveAspectRatio="xMaxYMid slice" href="^"/>`
	almost := `<image id="a" y="99" width="20" height="20" href="@"/>` + strings.Repeat(`<use href="#a"/>`, 5998)
	stripes := `href="` + uri(pixels("#..#..#")) + `"`
	// 点の多い絵の左上に、黒い四角がある。a は直接、q は 20×20 のタイルで置く
	block := slices.Repeat([]string{strings.Repeat("#.", 30), strings.Repeat(".", 60)}, 30)
	for i := range 20 {
		block[i+5] = strings.Repeat(".", 5) + strings.Repeat("#", 20) + strings.Repeat(".", 35)
	}
	busy := `<defs><image id="a" width="20" height="20" href="` + uri(pixels(block...)) + `"/>` +
		`<pattern id="q" width="1" height="1" viewBox="0 0 20 20"><use href="#a"/></pattern></defs>`
	const direct, tiled = `<use href="#a" x="20"/>`, `<rect x="40" width="20" height="20" fill="url(#q)"/>`
	// 違う画像を、タイルの外に置く。切り取る画像の輪郭は、合わせて 240,000 点まで取れる
	apart := func(n int, data string) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, `<pattern id="p%d" width="1" height="1"><image x="100" href="%s"/></pattern>`+
				`<rect x="20" width="20" height="20" fill="url(#p%d)"/>`, i, data, i)
		}
		return b.String()
	}
	// 460 点を残すものと、使い切るもの
	most, all := apart(59, dotted(26, 39)), apart(60, dotted(27, 37))
	// 1 枚 4,096 点なので、切り取るために見る輪郭の上限の 2^23 点には 2,048 枚でちょうど届く。
	// 見えるのは右の端の白い所だけで、タイルには何も残らない
	cuts := func(images, tiles int) string {
		return shape + `<defs><image id="a" x="20" width=".1" height="20" preserveAspectRatio="xMaxYMid slice" href="` +
			dotted(31, 33) + `"/></defs>` + strings.Repeat(`<use href="#a"/>`, images) +
			`<pattern id="p" width="1" height="1"><use href="#a" x="50"/></pattern>` +
			strings.Repeat(`<rect x="20" width="20" height="20" fill="url(#p)"/>`, tiles)
	}
	checkWarnings(t, []warningCase{
		{"too wide", img(sized(4097, 4096)), omitted, []string{svg.WarnImageTooLarge}},
		{
			"image after a too wide one", img(sized(4097, 4096)) + `<image x="20" width="20" height="20" href="@"/>`,
			"#.#/..##", []string{svg.WarnImageTooLarge},
		},
		{"at the limit of the width, without data", img(sized(1<<16, 1)), omitted, []string{svg.WarnImage}},
		{"over the limit of the width", img(sized(1<<16+1, 1)), omitted, []string{svg.WarnImageTooLarge}},
		{"at the limit, without data", img(sized(4096, 4096)), omitted, []string{svg.WarnImage}},
		{"huge", img(sized(1<<31-1, 1<<31-1)), omitted, []string{svg.WarnImageTooLarge}},
		{"no pixels left", img(sized(4096, 4096)) + def, omitted, []string{svg.WarnImage, svg.WarnImageTooLarge}},
		{
			"just enough pixels left", shape + fewPixels() + `<image width="20" height="20" href="` +
				uri(pixels(slices.Repeat([]string{strings.Repeat("#", 16)}, 16)...)) + `"/>`, "##/##", []string{svg.WarnImage},
		},
		{
			"one pixel short", shape + fewPixels() + `<image href="` + sized(4097, 1) + `"/>`, omitted,
			[]string{svg.WarnImage, svg.WarnImageTooLarge},
		},
		{
			"same image many times", shape + `<defs><image id="a" width="20" height="20" href="@"/>` +
				`</defs>` + strings.Repeat(`<use href="#a"/>`, 5999),
			"#/##", nil,
		},
		{
			"same image too many times", shape + `<defs><image id="a" width="20" height="20" href="@"/>` +
				`</defs>` + strings.Repeat(`<use href="#a"/>`, 6001),
			"#/##", []string{svg.WarnImageTooLarge},
		},
		// 1 枚は 12 点で、見える右端だけなら 8 点
		{
			"cut image many times", shape + `<defs>` + cut + `</defs>` + strings.Repeat(`<use href="#a"/>`, 7500), "##/##", nil,
		},
		{
			"cut image too many times", shape + `<defs>` + cut + `</defs>` + strings.Repeat(`<use href="#a"/>`, 7501), "##/##",
			[]string{svg.WarnImageTooLarge},
		},
		{"cut contours at the limit", cuts(2047, 1), omitted, nil},
		{"image over the limit of cut contours", cuts(2049, 0), omitted, []string{svg.WarnImageTooLarge}},
		{"tile over the limit of cut contours", cuts(2048, 1), omitted, []string{svg.WarnImageTooLarge}},
		// 残りの 10 点では全体の 16 点を置けないが、右端の 8 点だけなら置ける
		{
			"omitted image cut by a pattern", almost + `<image id="b" ` + stripes + `/>` +
				`<pattern id="p" width="1" height="1" viewBox="24 0 4 4"><use href="#b"/></pattern>` +
				`<rect width="20" height="20" fill="url(#p)"/>`, "##/##", []string{svg.WarnImageTooLarge},
		},
		{
			"omitted twice before cut by a pattern", almost + `<image id="b" ` + stripes + `/><use href="#b"/>` +
				`<pattern id="p" width="1" height="1" viewBox="24 0 4 4"><use href="#b"/></pattern>` +
				`<rect width="20" height="20" fill="url(#p)"/>`, "##/##", []string{svg.WarnImageTooLarge},
		},
		{
			"cut by a pattern before placed", shape + busy + most + tiled + direct, "#.#",
			[]string{svg.WarnImageTooLarge},
		},
		{
			"cut with no points left before placed", shape + busy + all + tiled + direct, "#.#",
			[]string{svg.WarnImageTooLarge},
		},
		// 切り取らない画像は、切り取る画像の輪郭に数えない
		{
			"placed before cut by a pattern", shape + busy + most + direct + tiled +
				strings.Replace(cut, " width", ` y="20" width`, 1), "#.#.#//##/##", nil,
		},
		{
			"pixels counted once", fewPixels() + almost + `<image id="b" href="` +
				uri(pixels(slices.Repeat([]string{"#.#.#.#."}, 16)...)) + `"/>` +
				`<pattern id="p" width="1" height="1" viewBox="24 0 4 64" preserveAspectRatio="none">` +
				`<use href="#b"/></pattern><rect width="20" height="20" fill="url(#p)"/>`,
			"##/##", []string{svg.WarnImage, svg.WarnImageTooLarge},
		},
		{
			"image without data after the points are used up",
			`<defs>` + def + `</defs>` + strings.Repeat(`<use href="#a"/>`, 6000) + `<image href="` + sized(8, 8) + `"/>`,
			"#", []string{svg.WarnImageTooLarge},
		},
		{
			"few points left for a cut image", almost + `<image width="20" height="20" preserveAspectRatio="xMaxYMid slice" ` +
				stripes + `/>`, "##/##", nil,
		},
		{
			"points left for one of the images", `<image x="20" width="20" height="20" href="@"/>` +
				`<image x="40" width="20" height="20" href="@"/>` +
				`<path d="M0 0H10V10H0` + strings.Repeat("V0H0", 29_991) + `"/>`,
			omitted, []string{svg.WarnImageTooLarge},
		},
		{
			"no points left for images", `<image width="20" height="20" href="@"/>` +
				`<path d="M0 0H10V10H0` + strings.Repeat("V0H0", 29_995) + `"/>`,
			omitted, []string{svg.WarnImageTooLarge},
		},
	})
}
