package svg_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

func TestParseImageOverShapes(t *testing.T) {
	t.Parallel()
	const box = `x="10" y="10" width="20" height="20"`
	const black = `<path d="M0 0H60V40H0Z"/>`
	checkImages(t, []imageCase{
		{"light cuts what is below", black + `<image ` + box + ` href="@"/>`, "######/##.###/######/######"},
		{"transparent leaves what is below", black + `<image ` + box + ` href="~"/>`, "######/######/#.####/######"},
		{"later shapes stay", `<image ` + box + ` href="@"/><path d="M20 10h10v10h-10Z"/>`, "/.##/.##"},
		{"half opaque", black + `<image opacity=".5" ` + box + ` href="@"/>`, "######/##.###/######/######"},
		{"less opaque", black + `<image opacity=".49" ` + box + ` href="@"/>`, "######/######/######/######"},
	})
}

// 縦に 2 画素の黒い点を、間を空けて並べた絵。点と外の縁は、輪郭がどれも 4 点になる
func dotted(columns, rows int) string {
	line := strings.Repeat(".#", columns) + "."
	blank := strings.Repeat(".", len(line))
	return uri(draw(1, append(slices.Repeat([]string{blank, line, line}, rows), blank)...))
}

func TestParseImagePointLimits(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H10V10H0Z"/>`
	const def = `<image id="a" width="8" height="8" href="@"/>`
	const omitted = "#"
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
