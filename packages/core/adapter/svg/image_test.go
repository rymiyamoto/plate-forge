package svg_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 1 文字を 4×4 画素とする
func pixels(rows ...string) []byte { return draw(4, rows...) }

// 縦に 2 画素の黒い点を、間を空けて並べた絵。点と外の縁は、輪郭がどれも 4 点になる
func dotted(columns, rows int) string {
	line := strings.Repeat(".#", columns) + "."
	blank := strings.Repeat(".", len(line))
	return uri(draw(1, append(slices.Repeat([]string{blank, line, line}, rows), blank)...))
}

// 1 文字を scale×scale 画素とする。# は黒、. は白、o は灰色、空白は透明
func draw(scale int, rows ...string) []byte {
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

// p1 から順に参照し、最後の 1 つだけが画像を持つ
func chain(n int) string {
	var b strings.Builder
	for i := 1; i < n; i++ {
		fmt.Fprintf(&b, `<pattern id="p%d" href="#p%d"/>`, i, i+1)
	}
	fmt.Fprintf(&b, `<pattern id="p%d" width="1" height="1" viewBox="0 0 8 8"><image href="@"/></pattern>`, n)
	return b.String()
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

type warningCase struct {
	name string
	body string
	want string
	warn []string
}

func checkWarnings(t *testing.T, tests []warningCase) {
	t.Helper()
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

func TestParseDataURI(t *testing.T) {
	t.Parallel()
	const kind = "data:image/png;base64,"
	raw := pixels("#.", "##")
	// 末尾の = が 0〜2 個になるよう、読まれないバイトを後ろに足す
	encode := func(data []byte) string { return base64.StdEncoding.EncodeToString(data) }
	padded := map[int]string{}
	for n := range 3 {
		data := encode(append(slices.Clone(raw), make([]byte, n)...))
		padded[strings.Count(data, "=")] = data
	}
	good, one := padded[0], padded[1]
	var escaped strings.Builder
	for _, c := range []byte(padded[2]) {
		fmt.Fprintf(&escaped, "%%%02x", c)
	}
	tests := []struct {
		name string
		href string
		want bool
	}{
		{"empty", "", false},
		{"scheme only", "data:", false},
		{"web address", "https://example.com/a.png", false},
		{"file name", "a.png", false},
		{"no data", kind, false},
		{"no comma", kind[:len(kind)-1], false},
		{"not base64", "data:image/png," + good, false},
		{"base64 in the middle", "data:image/png;base64;a=b," + good, false},
		{"other scheme before data", "cata" + kind[len("data"):] + good, false},
		{"other scheme after data", "date" + kind[len("data"):] + good, false},
		{"upper case", strings.ToUpper(kind) + good, true},
		{"wrong type name", "data:image/jpeg;base64," + good, true},
		{"no type name", "data:;base64," + good, true},
		{"spaces around the type name", "data: image/png;base64 ," + good, true},
		{"no padding", kind + good, true},
		{"one padding", kind + one, true},
		{"two paddings", kind + padded[2], true},
		{"padding left out", kind + strings.TrimRight(one, "="), true},
		{"paddings left out", kind + strings.TrimRight(padded[2], "="), true},
		{"half of the paddings", kind + padded[2][:len(padded[2])-1], true},
		{"line breaks", kind + "\n" + good[:9] + "\n " + good[9:] + "\r\n", true},
		{"line breaks around the padding", kind + strings.TrimRight(one, "=") + "\n=\n", true},
		{"escaped line break", kind + good[:9] + "%0a" + good[9:], true},
		{"escaped padding", kind + strings.ReplaceAll(padded[2], "=", "%3D"), true},
		{"escaped padding in lower case", kind + strings.ReplaceAll(one, "=", "%3d"), true},
		{"every letter escaped", kind + escaped.String(), true},
		{"broken escape", kind + good[:9] + "%zz" + good[9:], false},
		{"escaped NUL", kind + good[:9] + "%00" + good[9:], false},
		{"escaped letter over the last character", kind + good[:9] + "%c3" + good[9:], false},
		{"escape without digits", kind + good + "%", false},
		{"escape with one digit", kind + good + "%0", false},
		{"other letter", kind + good[:9] + "*" + good[9:], false},
		{"letter of the other alphabet", kind + good[:9] + "-" + good[9:], false},
		{"data after the padding", kind + one + "A", false},
		{"padding in the middle", kind + good[:8] + "=" + good[8:], false},
		{"letter missing", kind + good[:9] + good[10:], false},
	}
	cases := make([]warningCase, len(tests))
	for i, tt := range tests {
		body := `<path d="M0 0H10V10H0Z"/><image width="20" height="20" href="` + tt.href + `"/>`
		cases[i] = warningCase{tt.name, body, "#", []string{svg.WarnImage}}
		if tt.want {
			cases[i].want, cases[i].warn = "#/##", nil
		}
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

// q は、書かれていない値の継ぎ元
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
