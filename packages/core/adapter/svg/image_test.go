package svg_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

func TestParseImage(t *testing.T) {
	t.Parallel()
	const box = `x="10" y="10" width="20" height="20"`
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
		{"transform", `<image transform="translate(20 0) rotate(90)" width="20" height="20" href="@"/>`, "##/#"},
		{
			"transform of a group", `<g transform="translate(20 10)"><image width="20" height="20" href="@"/></g>`,
			"/..#/..##",
		},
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
	const omitted = "#"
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
			"tones", shape + `<image width="20" height="20" href="` + uri(pixels("oo", "#o")) + `"/>`, "/#",
			[]string{svg.WarnImageTones},
		},
		{"other attribute ending in href", shape + `<image xhref="@"/>`, omitted, []string{svg.WarnImage}},
		{"use of nothing", shape + `<use href="#b"/>` + `<defs>` + def + `</defs>`, omitted, []string{svg.WarnUse}},
		{
			"use of another element", shape + `<g id="a"><image display="none"/></g><use href="#a"/>`, omitted,
			[]string{svg.WarnUse},
		},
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
	})
}

func TestParseImageLimits(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H10V10H0Z"/>`
	const def = `<image id="a" width="8" height="8" href="@"/>`
	const omitted = "#"
	img := func(href string) string { return shape + `<image width="20" height="20" href="` + href + `"/>` }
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
	})
}
