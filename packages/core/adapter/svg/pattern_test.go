package svg_test

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

// 壊れて止まらなくなったとき、メモリを使い切る前にテストごと落とす
func watch(t *testing.T) {
	t.Helper()
	const (
		limit = 20 * time.Second
		heap  = 1 << 30
	)
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	name := t.Name()
	go func() {
		deadline := time.After(limit)
		for {
			select {
			case <-done:
				return
			case <-deadline:
				panic(name + " does not end")
			case <-time.After(time.Millisecond):
			}
			var m runtime.MemStats
			if runtime.ReadMemStats(&m); m.HeapAlloc > heap {
				panic(name + " uses too much memory")
			}
		}
	}()
}

// p1 から順に参照し、最後の 1 つだけが画像を持つ
func chain(n int) string {
	var b strings.Builder
	for i := 1; i < n; i++ {
		fmt.Fprintf(&b, `<pattern id="p%d" href="#p%d"/>`, i, i+1)
	}
	fmt.Fprintf(&b, `<pattern id="p%d" width="1" height="1" viewBox="0 0 8 8"><image href="@"/></pattern>`, n)
	return b.String()
}

func TestParseTiles(t *testing.T) {
	t.Parallel()
	watch(t)
	const full = `rect width="60" height="40"`
	tooLarge := []string{svg.WarnImageTooLarge}
	tests := []struct {
		name string
		// 置いた 1 枚は 4 点なので、15,000 枚で上限の 60,000 点になる
		tile  string
		shape string
		want  []string
	}{
		{"at the limit", `width=".004" height="40"`, full, nil},
		{"over the limit", `width=".00399" height="40"`, full, tooLarge},
		{"many over the limit", `width=".00001" height=".00001"`, full, tooLarge},
		{"at the limit after scaling", `patternTransform="scale(2)" width=".002" height="20"`, full, nil},
		{"at the limit after turning", `patternTransform="rotate(90) scale(2 4)" width="20" height=".001"`, full, nil},
		{"rounded on the left", `x=".0000002" width=".004" height="40"`, full, nil},
		{"rounded on the right", `x="-.0000002" width=".004" height="40"`, full, nil},
		{"rounded at the top", `y=".001" width=".004" height="40"`, full, nil},
		{"rounded at the bottom", `y="-.001" width=".004" height="40"`, full, nil},
		{"more than rounding", `y=".01" width=".004" height="40"`, full, tooLarge},
		// 1 を足しても変わらない番号のタイル
		{"far to the right", `width=".0000001" height="1"`, `rect x="999999999" width=".00000024" height="1"`, nil},
		{"far to the bottom", `width="1" height=".0000001"`, `rect y="999999999" width="1" height=".00000024"`, nil},
		{"no columns", `width="1" height=".0000000001"`, `path d="M0 0V40H0Z"`, nil},
		{"no rows", `width=".0000000001" height="1"`, `path d="M0 0H60V0Z"`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(drawImages(`<path d="M0 0H10V10H0Z"/>` +
				`<pattern id="p" patternUnits="userSpaceOnUse" ` + tt.tile + `><image width="100" height="100" ` +
				`href="` + uri(pixels("#")) + `"/></pattern><` + tt.shape + ` fill="url(#p)"/>`)))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, slices.Concat([]string{}, tt.want)) {
				t.Errorf("warnings = %v, want %v", got.Warnings, tt.want)
			}
		})
	}
}

// 見えない所まで細かさを決めるのに使うと、小さい図形の曲線が粗くなる
func TestParsePatternPrecision(t *testing.T) {
	t.Parallel()
	circle := func(paint string) string { return `<circle cx="30" cy="20" r="1" fill="` + paint + `"/>` }
	parse := func(body string) svg.Drawing {
		got, err := svg.Parse([]byte(drawImages(body)))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	pattern := `<pattern id="p" patternUnits="userSpaceOnUse" width="60" height="40">` +
		`<image width="60" height="40" preserveAspectRatio="none" href="` + uri(pixels("#")) + `"/></pattern>`
	want := parse(circle("#000")).Fills[0].Tolerance
	for _, f := range parse(pattern + circle("url(#p)")).Fills {
		if f.Tolerance != want {
			t.Errorf("tolerance = %g, want %g", f.Tolerance, want)
		}
	}
}

// 切り取っても変わらなければ、切り取る形は要らない
func TestParsePatternMask(t *testing.T) {
	t.Parallel()
	const rect = `<rect x="10" y="10" width="20" height="20" fill="url(#p)"/>`
	pattern := func(attrs string) string {
		return `<pattern id="p" ` + attrs + ` viewBox="0 0 8 8"><image href="@"/></pattern>`
	}
	tests := []struct {
		name string
		body string
		want bool
	}{
		{"image", `<image width="20" height="20" href="@"/>`, false},
		{"tile of the same size", pattern(`width="1" height="1"`) + rect, false},
		{"tiles filling the shape", pattern(`width=".5" height=".5"`) + rect, false},
		{"larger tile", pattern(`width="1.01" height="1.01"`) + rect, true},
		{"triangle", pattern(`width="1" height="1"`) + `<path d="M0 0H20V20Z" fill="url(#p)"/>`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(drawImages(tt.body)))
			if err != nil || len(got.Fills) != 2 {
				t.Fatalf("fills = %v, err = %v, want two fills", got.Fills, err)
			}
			for _, f := range got.Fills {
				if (f.Mask != nil) != tt.want {
					t.Errorf("Mask = %v, want one: %t", f.Mask, tt.want)
				}
			}
		})
	}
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
	// 図形の範囲いっぱいに 1 枚
	half := func(data []byte) string {
		return `<pattern id="p" width="1" height="1" patternContentUnits="objectBoundingBox">` +
			`<image width="1" height="1" preserveAspectRatio="none" href="` + uri(data) + `"/></pattern>`
	}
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
		{
			"viewBox centered in a wide shape", `<pattern id="p" width="1" height="1" viewBox="0 0 8 8">` + def +
				`</pattern><rect x="10" y="10" width="40" height="20" fill="url(#p)"/>`, "/..#/..##",
		},
		{
			"viewBox above the origin",
			`<pattern id="p" width="1" height="1" viewBox="0 -8 8 16" preserveAspectRatio="xMinYMax ` +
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
		{
			"turned pattern", user(`width="20" height="20" patternTransform="translate(20 10) rotate(90)"`, big) + rect,
			"/.##/..#",
		},
		{
			"mirrored pattern", user(`width="20" height="20" patternTransform="translate(40 0) scale(-1 1)"`, big) + rect,
			"/.##/.#",
		},
		{
			"initial units", `<pattern id="p" patternUnits="objectBoundingBox" patternContentUnits="userSpaceOnUse" ` +
				`width="1" height="1"><image width="20" height="20" href="@"/></pattern>` + rect, "/.#/.##",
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
		{
			"wide shape", `<pattern id="p" x=".25" y=".5" width=".5" height="1" viewBox="0 0 8 8">` + def + `</pattern>` +
				`<rect x="10" y="10" width="40" height="20" fill="url(#p)"/>`, "/.####/..#.#",
		},
		{
			"content in units of a wide shape", `<pattern id="p" width="1" height="1" patternContentUnits="objectBoundingBox">` +
				`<image x=".5" width=".5" height="1" preserveAspectRatio="none" href="@"/></pattern>` +
				`<rect x="10" y="10" width="40" height="20" fill="url(#p)"/>`, "/...#/...##",
		},
		// 制御点は図形の範囲の外にあり、折り返す所は端の点より外にある
		{
			"shape rounded at the top", half(pixels("#", ".")) + `<path fill="url(#p)" d="M0 40C0 -13.3 60 -13.3 60 40Z"/>`,
			".####/.####",
		},
		{
			"shape rounded on the left", half(pixels("#.")) + `<path fill="url(#p)" d="M60 0C-20 0 -20 40 60 40Z"/>`,
			"..#/###/###/..#",
		},
		{
			"unevenly rounded shape", half(pixels("#.")) + `<path fill="url(#p)" d="M20 0C-40 0 60 40 60 40Z"/>`, "##/.##",
		},
		{
			"rounded after a line", half(pixels("#.")) + `<path fill="url(#p)" d="M0 0H60C-40 0 0 40 60 40Z"/>`, "/##/###/..#",
		},
		{
			"auto position", `<pattern id="p" x="auto" width="1" height="1" viewBox="0 0 8 8">` + def + `</pattern>` + rect,
			"/.#/.##",
		},
		{
			"namespaces around the shape", `<pattern id="p" width="1" height="1" viewBox="0 0 8 8">` + def + `</pattern>` +
				`<s:g xmlns:s="http://www.w3.org/2000/svg" xmlns="urn:a">` + strings.Replace(rect, "<", "<s:", 1) + `</s:g>`,
			"/.#/.##",
		},
		{
			"size in the units of another pattern", `<pattern id="q" patternUnits="userSpaceOnUse" x="10" y="25%" width="9" ` +
				`height="50%" viewBox="0 0 8 8">` + def + `</pattern><pattern id="p" href="#q" width="33.3334%"/>` + rect,
			"/.#/.##",
		},
		{
			"stretched viewBox", `<pattern id="p" width="1" height="1" viewBox="0 0 8 8" preserveAspectRatio="none">` + def +
				`</pattern><rect x="10" y="10" width="40" height="20" fill="url(#p)"/>`, "/.##/.####",
		},
		{
			"color written like the id of a pattern",
			`<pattern id="ff0000" width="1" height="1" viewBox="0 0 8 8">` + def + `</pattern>` +
				strings.Replace(rect, "url(#p)", "#ff0000", 1), "/.##/.##",
		},
		{"longest chain of patterns", chain(8) + `<rect width="20" height="20" fill="url(#p1)"/>`, "#/##"},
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
		{"less opaque content", `<path d="M0 0H60V10H0Z"/>` + user(`width="20" height="20"`,
			`<image opacity=".3" width="20" height="20" href="@"/>`) +
			`<rect width="20" height="20" fill="url(#p)"/>`, "######/##"},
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

// q は、書かれていない値の継承元
func TestParsePatternInheritance(t *testing.T) {
	t.Parallel()
	const def = `<image id="a" width="8" height="8" href="@"/>`
	const shape = `<path d="M0 0H10V10H0Z"/>`
	linked := func(p, q, target string) string {
		return shape + `<pattern id="q" ` + q + `>` + def + `</pattern><pattern id="p" href="#q" ` + p + `/>` + target
	}
	const square = `<rect x="20" y="10" width="20" height="20" fill="url(#p)"/>`
	const wide = `<rect x="20" y="10" width="40" height="20" fill="url(#p)"/>`
	const user, whole = `patternUnits="userSpaceOnUse" `, `x="0" y="0" width="1" height="1" `
	const view = `viewBox="0 0 8 8" `
	const omitted, drawn = "#", "#/..#/..##"
	unread := []string{svg.WarnImage}
	checkWarnings(t, []warningCase{
		{"everything", linked("", whole+view, square), drawn, nil},
		{"units", linked(`x="20" y="10" width="20" height="20"`, user+view, square), drawn, nil},
		{"initial units written", linked(`patternUnits="objectBoundingBox"`, user+whole+view, square), drawn, nil},
		{"unknown units written", linked(`patternUnits="a"`, user+whole+view, square), drawn, nil},
		{"content units", linked("", whole+`patternContentUnits="objectBoundingBox"`, square), "#/..##/..##", nil},
		{
			"initial content units written",
			linked(`patternContentUnits="userSpaceOnUse"`, whole+`patternContentUnits="objectBoundingBox" `+
				`patternTransform="translate(20 10) scale(2.5) translate(-20 -10)"`, square),
			drawn, nil,
		},
		{"transform", linked(user+`width="20" height="20"`, view+`patternTransform="translate(20 10)"`, square), drawn, nil},
		{
			"transform written", linked(user+`width="20" height="20" patternTransform="translate(20 10)"`,
				view+`patternTransform="a"`, square), drawn, nil,
		},
		{"viewBox written", linked(view, whole+`viewBox="a"`, square), drawn, nil},
		{"ratio", linked("", whole+view+`preserveAspectRatio="none"`, wide), "#/..##/..####", nil},
		{
			"initial ratio written", linked(`preserveAspectRatio="xMidYMid"`, whole+view+`preserveAspectRatio="none"`, wide),
			"#/...#/...##", nil,
		},
		{"unread x written", linked(`x="a"`, whole+view, square), omitted, unread},
		{"unread y written", linked(`y="a"`, whole+view, square), omitted, unread},
		{"unread width written", linked(`width="a"`, whole+view, square), omitted, unread},
		{"unread height written", linked(`height="a"`, whole+view, square), omitted, unread},
		{"auto width written", linked(`width="auto"`, whole+view, square), omitted, unread},
		{"unread transform written", linked(`patternTransform="scale(1) a"`, whole+view, square), omitted, unread},
		{"unread viewBox written", linked(`viewBox="0 0 8"`, whole+view, square), omitted, unread},
		{
			"unread viewBox stretched", linked(`viewBox="a" preserveAspectRatio="none"`, whole+view, square), omitted, unread,
		},
	})
}

// % は、図形の範囲に対してなら、全体の大きさが分からなくても決まる
func TestParsePatternPercentWithoutSize(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		attrs string
		want  string
		warn  []string
	}{
		{"of the shape", `x="0%" y="0%" width="100%" height="100%"`, "#.#/..##", []string{}},
		{"x of the image", `patternUnits="userSpaceOnUse" x="0%" width="20" height="20"`, "#", []string{svg.WarnImage}},
		{"y of the image", `patternUnits="userSpaceOnUse" y="0%" width="20" height="20"`, "#", []string{svg.WarnImage}},
		{"width of the image", `patternUnits="userSpaceOnUse" width="50%" height="20"`, "#", []string{svg.WarnImage}},
		{"height of the image", `patternUnits="userSpaceOnUse" width="20" height="50%"`, "#", []string{svg.WarnImage}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			body := drawImages(`<path d="M0 0H10V10H0Z"/><pattern id="p" viewBox="0 0 8 8" ` + tt.attrs +
				`><image width="8" height="8" href="@"/></pattern><rect x="20" width="20" height="20" fill="url(#p)"/>`)
			got, err := svg.Parse([]byte(strings.Replace(body, ` viewBox="0 0 60 40"`, "", 1)))
			if err != nil {
				t.Fatal(err)
			}
			if c := cells(got); c != tt.want || !slices.Equal(got.Warnings, tt.warn) {
				t.Errorf("cells = %q, warnings %v, want %q, %v", c, got.Warnings, tt.want, tt.warn)
			}
		})
	}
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

func TestParsePatternWarnings(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H10V10H0Z"/>`
	const def = `<image id="a" width="8" height="8" href="@"/>`
	fill := func(attrs, content string) string {
		return shape + `<defs><pattern id="p" ` + attrs + `>` + content + `</pattern></defs>` +
			`<rect x="20" width="20" height="20" fill="url(#p)"/>`
	}
	const one = `width="1" height="1"`
	const omitted, solid = "#", "#.##/..##"
	const target = `<pattern id="q" width="1" height="1" viewBox="0 0 8 8"><image href="@"/></pattern>`
	checkWarnings(t, []warningCase{
		{
			"clipped pattern", strings.Replace(fill(one+` viewBox="0 0 8 8"`, def), "<rect", `<rect clip-path="url(#c)"`, 1),
			"#.#/..##", []string{svg.WarnClip},
		},
		{"use of a pattern", fill(one+` viewBox="0 0 8 8"`, def) + `<use href="#p"/>`, "#.#/..##", []string{svg.WarnUse}},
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
