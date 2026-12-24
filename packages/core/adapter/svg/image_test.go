package svg_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 1 文字を 4×4 画素とする。# は黒、. は白、o は灰色、空白は透明
func pixels(rows ...string) []byte {
	const scale = 4
	img := image.NewNRGBA(image.Rect(0, 0, len(rows[0])*scale, len(rows)*scale))
	colors := map[byte]color.NRGBA{
		'#': {A: 255}, '.': {R: 255, G: 255, B: 255, A: 255}, 'o': {R: 128, G: 128, B: 128, A: 255},
	}
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			img.SetNRGBA(x, y, colors[rows[y/scale][x/scale]])
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func uri(data []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// 形を持たない、寸法だけの PNG
func sized(w, h uint32) string {
	data := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), w), h)
	data = append(data, 8, 0, 0, 0, 0)
	data = binary.BigEndian.AppendUint32(data, crc32.ChecksumIEEE(data))
	return uri(append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), data...))
}

// @ は 2×2 文字の不透明な絵、~ は同じ大きさで透明な所のある絵、^ は横に長い絵
func drawImages(body string) string {
	body = strings.NewReplacer(
		"@", uri(pixels("#.", "##")), "~", uri(pixels("# ", ".#")), "^", uri(pixels("#..#")),
	).Replace(body)
	return `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 60 40">` +
		body + `</svg>`
}

func inside(a outline.Area, p outline.Point) bool {
	winding := 0
	for _, r := range a.Rings {
		for i, q := range r {
			next := r[(i+1)%len(r)]
			if (q.Y <= p.Y) == (next.Y <= p.Y) || q.X+(p.Y-q.Y)/(next.Y-q.Y)*(next.X-q.X) <= p.X {
				continue
			}
			if q.Y < next.Y {
				winding++
			} else {
				winding--
			}
		}
	}
	return winding != 0 && (a.Rule == outline.NonZero || winding%2 != 0)
}

// 10 ごとの升目の真ん中が盛り上がるか。最後の行と列の空きは省く
func cells(d svg.Drawing) string {
	rows := make([]string, 4)
	for y := range rows {
		row := make([]byte, 6)
		for x := range row {
			row[x] = '.'
			p := outline.Point{X: float64(x)*10 + 5, Y: -float64(y)*10 - 5}
			for _, f := range d.Fills {
				if inside(outline.Area{Rings: f.Rings, Rule: f.Rule}, p) && (f.Mask == nil || inside(*f.Mask, p)) {
					row[x] = map[bool]byte{false: '#', true: '.'}[f.Cutout]
				}
			}
		}
		rows[y] = strings.TrimRight(string(row), ".")
	}
	return strings.TrimRight(strings.Join(rows, "/"), "/")
}

type imageCase struct {
	name string
	body string
	want string
}

func checkImages(t *testing.T, tests []imageCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(drawImages(tt.body)))
			if err != nil && !errors.Is(err, svg.ErrNoShapes) {
				t.Fatal(err)
			}
			if c := cells(got); c != tt.want || len(got.Warnings) > 0 {
				t.Errorf("cells = %q, want %q, warnings %v", c, tt.want, got.Warnings)
			}
		})
	}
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
		{"ids in order", `<defs><image id="c"/><image id="b"/></defs>` + def + `<use href="#a"/>`, ".#/.##"},
		{"hidden use", def + `<use visibility="hidden" href="#a"/><path d="M0 0H10V10H0Z"/>`, "#"},
		{
			"hidden image", `<defs><image id="a" visibility="hidden" href="@"/><image id="b" display="none" href="@"/></defs>` +
				`<use href="#a"/><use href="#b"/><path d="M0 0H10V10H0Z"/>`, "#",
		},
		{
			"opacity of both", `<path d="M0 0H60V20H0Z"/><defs>` +
				`<image id="a" opacity=".7" width="20" height="20" href="@"/></defs>` +
				`<use href="#a" opacity=".7"/><use href="#a" opacity=".8" x="20"/>`, "###.##/######",
		},
	})
}

func TestParsePattern(t *testing.T) {
	t.Parallel()
	const def = `<image id="a" width="8" height="8" href="@"/>`
	const rect = `<rect x="10" y="10" width="20" height="20" fill="url(#p)"/>`
	// 絵は 8 画素なので、2.5 倍で 20 になる
	user := func(attrs, content string) string {
		return `<defs><pattern id="p" patternUnits="userSpaceOnUse" ` + attrs + `>` + content + `</pattern>` + def + `</defs>`
	}
	const whole = `x="10" y="10" width="20" height="20"`
	const big = `<use href="#a" transform="scale(2.5)"/>`
	const sheet = `width="60" height="40"`
	ink := `<image width="60" height="40" preserveAspectRatio="none" href="` + uri(pixels("#")) + `"/>`
	checkImages(t, []imageCase{
		{
			"written by Figma", rect + `<defs><pattern id="p" patternContentUnits="objectBoundingBox" width="1" height="1">` +
				`<use xlink:href="#a" transform="scale(0.125)"/></pattern>` + def + `</defs>`, "/.#/.##",
		},
		{
			"image in the pattern", `<pattern id="p" width="100%" height="1">` +
				`<image width="20" height="20" href="@"/></pattern>` + rect,
			"/.#/.##",
		},
		{
			"viewBox", `<pattern id="p" width="1" height="1" viewBox="0 0 8 8">` + def + `</pattern>` + rect, "/.#/.##",
		},
		{
			"viewBox away from the origin",
			`<pattern id="p" width="1" height="1" viewBox="-8 0 16 8" preserveAspectRatio="xMaxYMin ` +
				`slice">` + def + `</pattern>` + rect,
			"/.#/.##",
		},
		{"viewBox over content units", `<pattern id="p" width="1" height="1" viewBox="0 0 8 8" ` +
			`patternContentUnits="objectBoundingBox">` + def + `</pattern>` + rect, "/.#/.##"},
		{"user space", user(whole, big) + rect, "/.#/.##"},
		{"user space in percent", user(`x="10" y="10" width="50%" height="50%"`, big) + rect, "/.#/.##"},
		{
			"pattern transform",
			user(`width="8" height="8" patternTransform="translate(10 10) scale(2.5)"`, `<use href="#a"/>`) + rect,
			"/.#/.##",
		},
		{"transform of the shape", user(`width="20" height="20"`, big) +
			`<rect transform="translate(20 10)" width="20" height="20" fill="url(#p)"/>`, "/..#/..##"},
		{
			"repeated", user(`width="20" height="20"`, big) + `<rect width="60" height="40" fill="url(#p)"/>`,
			"#.#.#/######/#.#.#/######",
		},
		{"repeated from the middle", user(`x="10" width="20" height="20"`, big) +
			`<rect width="60" height="20" fill="url(#p)"/>`, ".#.#.#/######"},
		{
			"gaps between tiles", user(`width="30" height="20"`, big) + `<rect width="60" height="20" fill="url(#p)"/>`,
			"#..#/##.##",
		},
		{
			"content outside the tile",
			user(`width="20" height="10"`, big) + `<rect width="60" height="20" fill="url(#p)"/>`, "#.#.#/#.#.#",
		},
		{"cut by the shape", user(`width="60" height="40" viewBox="0 0 12 8"`, `<image width="12" height="8" `+
			`preserveAspectRatio="none" href="@"/>`) +
			`<path fill="url(#p)" d="M0 0H20V40H0Z"/>`, "##/##/##/##"},
		{"cut by an evenodd shape", user(`width="20" height="20"`, big) +
			`<path fill="url(#p)" fill-rule="evenodd" d="M0 0H60V40H0ZM20 0V20H40V0Z"/>`, "#...#/##..##/#.#.#/######"},
		{"nonzero shape", user(`width="20" height="20"`, big) +
			`<path fill="url(#p)" d="M0 0H60V20H0ZM20 0H40V20H20Z"/>`, "#.#.#/######"},
		{
			"below",
			`<path d="M0 0H60V20H0Z"/>` + user(`width="20" height="20"`, big) +
				`<rect width="20" height="20" fill="url(#p)"/>`, "#.####/######",
		},
		{"less opaque fill", `<path d="M0 0H60V10H0Z"/>` + user(`width="20" height="20"`, big) +
			`<rect width="20" height="20" fill-opacity=".49" fill="url(#p)"/>`, "######/##"},
		{"content of another pattern", `<pattern id="q" patternUnits="userSpaceOnUse" width="9" ` +
			`height="20">` + big + `</pattern>` +
			`<pattern id="p" href="#q" width="20"/><defs>` + def + `</defs>` + rect, "/.##/..#"},
		// 60×40 の絵から、図形の外の 1 方向だけを切り取る
		{
			"cut on the left", user(sheet, ink) + `<rect x="10" width="50" height="40" fill="url(#p)"/>`,
			".#####/.#####/.#####/.#####",
		},
		{"cut on the right", user(sheet, ink) + `<rect width="50" height="40" fill="url(#p)"/>`, "#####/#####/#####/#####"},
		{
			"cut at the top", user(sheet, ink) + `<rect y="10" width="60" height="30" fill="url(#p)"/>`,
			"/######/######/######",
		},
		{"cut at the bottom", user(sheet, ink) + `<rect width="60" height="30" fill="url(#p)"/>`, "######/######/######"},
		{"white stroke", user(whole, big) + strings.Replace(rect, "/>", ` stroke="#fff"/>`, 1), "/.#/.##"},
	})
}

func TestParseImageWarnings(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H10V10H0Z"/>`
	img := func(href string) string { return shape + `<image width="20" height="20" href="` + href + `"/>` }
	raw := pixels("#.", "##")
	good := base64.StdEncoding.EncodeToString(raw)
	const def = `<image id="a" width="8" height="8" href="@"/>`
	fill := func(attrs, content string) string {
		return shape + `<defs><pattern id="p" ` + attrs + `>` + content + `</pattern></defs>` +
			`<rect x="20" width="20" height="20" fill="url(#p)"/>`
	}
	const one = `width="1" height="1"`
	const omitted, solid = "#", "#.##/..##"
	tests := []struct {
		name string
		body string
		want string
		warn []string
	}{
		{"no href", shape + `<image/>`, omitted, []string{svg.WarnImage}},
		{"empty", img(""), omitted, []string{svg.WarnImage}},
		{"web address", img("https://example.com/a.png"), omitted, []string{svg.WarnImage}},
		{"file name", img("a.png"), omitted, []string{svg.WarnImage}},
		{"empty data", img("data:image/png;base64,"), omitted, []string{svg.WarnImage}},
		{"no comma", img("data:image/png;base64"), omitted, []string{svg.WarnImage}},
		{"not base64", img("data:image/png," + good), omitted, []string{svg.WarnImage}},
		{"other scheme", img("date:image/png;base64," + good), omitted, []string{svg.WarnImage}},
		{"upper case", img("DATA:IMAGE/PNG;BASE64," + good), "#/##", nil},
		{"wrong type name", img("data:image/jpeg;base64," + good), "#/##", nil},
		{"line breaks", img("data:image/png;base64,\n" + good[:9] + "\n " + good[9:]), "#/##", nil},
		{
			"escaped", img("data:image/png;base64," + good[:9] + "%0a" + strings.ReplaceAll(good[9:], "=", "%3D")),
			"#/##", nil,
		},
		{"without padding", img("data:image/png;base64," + strings.TrimRight(good, "=")), "#/##", nil},
		{"broken escape", img("data:image/png;base64," + good[:9] + "%zz" + good[9:]), omitted, []string{svg.WarnImage}},
		{"cut escape", img("data:image/png;base64," + good + "%0"), omitted, []string{svg.WarnImage}},
		{"other letter", img("data:image/png;base64," + good[:9] + "*" + good[9:]), omitted, []string{svg.WarnImage}},
		{"data after the padding", img("data:image/png;base64," + good + "=A"), omitted, []string{svg.WarnImage}},
		{"jpeg", img(uri([]byte("\xff\xd8\xff\xe0"))), omitted, []string{svg.WarnImage}},
		{"cut png", img(uri(raw[:len(raw)-20])), omitted, []string{svg.WarnImage}},
		{"bad width", shape + `<image width="a" href="@"/>`, omitted, []string{svg.WarnImage}},
		{"bad transform", shape + `<image transform="a" href="@"/>`, omitted, []string{svg.WarnImage}},
		{
			"css transform", shape + `<image style="scale:2" width="20" height="20" href="@"/>`, "#/##",
			[]string{svg.WarnCSSGeometry},
		},
		{"clipped", shape + `<image clip-path="url(#c)" width="20" height="20" href="@"/>`, "#/##", []string{svg.WarnClip}},
		{"entity", shape + `<image style="&a;" width="20" height="20" href="@"/>`, "#/##", []string{svg.WarnEntity}},
		{
			"clipped pattern", strings.Replace(fill(one+` viewBox="0 0 8 8"`, def), "<rect", `<rect clip-path="url(#c)"`, 1),
			"#.#/..##", []string{svg.WarnClip},
		},
		{
			"tones", shape + `<image width="20" height="20" href="` + uri(pixels("oo", "#o")) + `"/>`, "/#",
			[]string{svg.WarnImageTones},
		},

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
		{"unused unreadable image", shape + `<defs><image id="a"/><pattern id="p"><image/></pattern></defs>`, omitted, nil},

		{
			"no pattern", shape + `<image display="none"/><rect x="20" width="20" height="20" fill="url(#p)"/>`, solid,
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
		{"pattern with a bad size", fill(`width="a" height="1"`, def), omitted, []string{svg.WarnImage}},
		{"pattern with a bad viewBox", fill(one+` viewBox="0 0 0 1"`, def), omitted, []string{svg.WarnImage}},
		{"pattern with a bad transform", fill(one+` patternTransform="a"`, def), omitted, []string{svg.WarnImage}},
		{"flat pattern", fill(one+` patternTransform="scale(0)"`, def), omitted, nil},
		{
			"line around the pattern", strings.Replace(fill(one+` viewBox="0 0 8 8"`, def), ` fill="url(#p)"`, ` `+
				`stroke="red" fill="url(#p)"`, 1),
			"#.#/..##", []string{svg.WarnStrokeOnly},
		},
		{
			"tiny tiles",
			fill(`patternUnits="userSpaceOnUse" width=".01" height=".01"`, `<image width=".01" height=".01" href="@"/>`),
			omitted, []string{svg.WarnImageTooLarge},
		},

		{"too wide", img(sized(4097, 4096)), omitted, []string{svg.WarnImageTooLarge}},
		{"at the limit, without data", img(sized(4096, 4096)), omitted, []string{svg.WarnImage}},
		{"huge", img(sized(1<<31-1, 1<<31-1)), omitted, []string{svg.WarnImageTooLarge}},
		{"no pixels left", img(sized(4096, 4096)) + def, omitted, []string{svg.WarnImage, svg.WarnImageTooLarge}},
		{
			"just enough pixels left",
			shape + `<image href="` + sized(4096, 4095) + `"/><image width="20" height="20" href="@"/>`, "#/##",
			[]string{svg.WarnImage},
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
		{
			"no points left for images", `<image width="20" height="20" href="@"/>` +
				`<path d="M0 0H10V10H0` + strings.Repeat("V0H0", 29_995) + `"/>`,
			omitted, []string{svg.WarnImageTooLarge},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(drawImages(tt.body)))
			if err != nil {
				t.Fatal(err)
			}
			if c := cells(got); c != tt.want || !slices.Equal(got.Warnings, slices.Concat([]string{}, tt.warn)) {
				t.Errorf("cells = %q, warnings %v, want %q, %v", c, got.Warnings, tt.want, tt.warn)
			}
		})
	}
}
