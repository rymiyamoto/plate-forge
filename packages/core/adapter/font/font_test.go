package font_test

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/font"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 空白は 300、欧文は 1 文字ずつ違う幅にする
func square() []byte {
	return buildTTF(
		// 番号 0 は .notdef。行の先頭では使わない
		[]kerning{{left: 0, right: 1, value: 400}, {left: 1, right: 2, value: -200}, {left: 3, right: 1, value: 50}},
		testGlyph{char: 'A', advance: 1000, contours: [][]vertex{box(100, 0, 900, 700)}},
		testGlyph{char: 'V', advance: 800, contours: [][]vertex{box(0, -200, 800, 700)}},
		// 空白にも形のあるフォント
		testGlyph{char: ' ', advance: 300, contours: [][]vertex{box(0, 0, 300, 300)}},
		testGlyph{char: '\u2800', advance: 0},
		// 読み飛ばす文字にも字形のあるフォント
		testGlyph{char: '\u200b', advance: 500, contours: [][]vertex{box(0, 0, 500, 500)}},
		testGlyph{char: '\U000e0100', advance: 500, contours: [][]vertex{box(0, 0, 500, 500)}},
	)
}

func parse(t *testing.T, data []byte) *font.Font {
	t.Helper()
	f, err := font.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// 縮めずに置ける広さ
func roomy() font.Size { return font.Size{EmMM: 10, WidthMM: 1e6, HeightMM: 1e6} }

func bounds(f outline.Fill) outline.Rect {
	box := outline.Rect{MinX: math.Inf(1), MinY: math.Inf(1), MaxX: math.Inf(-1), MaxY: math.Inf(-1)}
	for _, r := range f.Rings {
		for _, p := range r {
			box.MinX, box.MaxX = min(box.MinX, p.X), max(box.MaxX, p.X)
			box.MinY, box.MaxY = min(box.MinY, p.Y), max(box.MaxY, p.Y)
		}
	}
	return box
}

func near(a, b outline.Rect) bool {
	const slack = 1e-9
	return math.Abs(a.MinX-b.MinX) < slack && math.Abs(a.MinY-b.MinY) < slack &&
		math.Abs(a.MaxX-b.MaxX) < slack && math.Abs(a.MaxY-b.MaxY) < slack
}

func TestDrawLayout(t *testing.T) {
	t.Parallel()
	missing := []string{"text_missing_glyphs"}
	// 字形の左端の位置から、A と V の範囲
	a := func(x, y float64) outline.Rect {
		return outline.Rect{MinX: x + 0.1, MinY: y, MaxX: x + 0.9, MaxY: y + 0.7}
	}
	v := func(x, y float64) outline.Rect {
		return outline.Rect{MinX: x, MinY: y - 0.2, MaxX: x + 0.8, MaxY: y + 0.7}
	}
	tests := []struct {
		name string
		text string
		want []outline.Rect
		warn []string
	}{
		{name: "empty"},
		{name: "one letter", text: "A", want: []outline.Rect{a(-0.5, 0)}},
		{name: "two letters", text: "VA", want: []outline.Rect{v(-0.9, 0), a(-0.1, 0)}},
		{name: "kerned", text: "AV", want: []outline.Rect{a(-0.8, 0), v(0, 0)}},
		{name: "kerned across a missing glyph", text: "A?V", want: []outline.Rect{a(-0.8, 0), v(0, 0)}, warn: missing},
		{name: "kerned with a space", text: "V A", want: []outline.Rect{v(-1.075, 0), a(0.075, 0)}},
		{name: "tab as a space", text: "V\tA", want: []outline.Rect{v(-1.075, 0), a(0.075, 0)}},
		{name: "ideographic space", text: "A\u3000V", want: []outline.Rect{a(-1.4, 0), v(0.6, 0)}},
		{name: "space without a glyph", text: "A\u00a0V", want: []outline.Rect{a(-1.15, 0), v(0.35, 0)}},
		{name: "space at the end", text: "A\u3000", want: []outline.Rect{a(-1, 0)}},
		{name: "two lines", text: "A\nV", want: []outline.Rect{a(-0.5, 0), v(-0.4, -1.25)}},
		{name: "kerning does not cross lines", text: "VA\nV", want: []outline.Rect{v(-0.9, 0), a(-0.1, 0), v(-0.4, -1.25)}},
		{name: "blank line in the middle", text: "A\n \nA", want: []outline.Rect{a(-0.5, 0), a(-0.5, -2.5)}},
		{name: "blank lines around", text: "\n \u3000\r\nA\n\t\n", want: []outline.Rect{a(-0.5, 0)}},
		{name: "carriage returns", text: "A\r\nV\r", want: []outline.Rect{a(-0.5, 0), v(-0.4, -1.25)}},
		{name: "carriage return in a line", text: "A\rV", want: []outline.Rect{a(-0.8, 0), v(0, 0)}},
		{name: "control character", text: "\x01A", want: []outline.Rect{a(-0.5, 0)}, warn: missing},
		{name: "only blank lines", text: " \n\n\u3000"},
		{name: "glyph without a shape", text: "\u2800"},
		{name: "missing glyphs are skipped", text: "\u3042A\u3044\u3046", want: []outline.Rect{a(-0.5, 0)}, warn: missing},
		{name: "only missing glyphs", text: "\u3042", warn: missing},
	}
	f := parse(t, square())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := f.Draw(tt.text, roomy())
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.warn) {
				t.Errorf("warnings = %v, want %v", got.Warnings, tt.warn)
			}
			if len(got.Fills) != len(tt.want) {
				t.Fatalf("fills = %d, want %d", len(got.Fills), len(tt.want))
			}
			for i, fill := range got.Fills {
				if b := bounds(fill); !near(b, tt.want[i]) {
					t.Errorf("fill %d = %v, want %v", i, b, tt.want[i])
				}
				if fill.Rule != outline.NonZero || fill.Cutout {
					t.Errorf("fill %d = %+v, want it painted with nonzero", i, fill)
				}
			}
		})
	}
}

func TestDrawInvisible(t *testing.T) {
	t.Parallel()
	missing, varied := []string{"text_missing_glyphs"}, []string{"text_variation_ignored"}
	tests := []struct {
		name string
		text string
		// 同じ形になる文字
		same string
		warn []string
	}{
		{name: "before the variations", text: "A\ufdffV", same: "AV", warn: missing},
		{name: "first variation", text: "A\ufe00V", same: "AV", warn: varied},
		{name: "middle variation", text: "A\ufe07V", same: "AV", warn: varied},
		{name: "last variation", text: "A\ufe0dV", same: "AV", warn: varied},
		{name: "text style", text: "A\ufe0eV", same: "AV"},
		{name: "emoji style", text: "A\ufe0fV", same: "AV"},
		{name: "after the variations", text: "A\ufe10V", same: "AV", warn: missing},
		{name: "before the ideographic variations", text: "A\U000e00ffV", same: "AV", warn: missing},
		{name: "first ideographic variation", text: "A\U000e0100V", same: "AV", warn: varied},
		{name: "middle ideographic variation", text: "A\U000e0177V", same: "AV", warn: varied},
		{name: "last ideographic variation", text: "A\U000e01efV", same: "AV", warn: varied},
		{name: "after the ideographic variations", text: "A\U000e01f0V", same: "AV", warn: missing},
		{name: "zero width space", text: "A\u200bV", same: "AV"},
		{name: "byte order mark", text: "\ufeffAV", same: "AV"},
		{name: "warned once", text: "A\ufe00V\ufe00\nA\ufe00", same: "AV\nA", warn: varied},
		{name: "variation of the last letter", text: "AV\ufe00", same: "AV", warn: varied},
		{name: "variation before a letter", text: "\ufe00AV", same: "AV"},
		{name: "variation on the next line", text: "A\n\ufe00V", same: "A\nV"},
		{name: "variation after a space", text: "A \ufe00V", same: "A V"},
		{name: "variation after a space without a glyph", text: "A\u3000\ufe00V", same: "A\u3000V"},
		{name: "variation after an invisible character", text: "A\u200b\ufe00V", same: "AV"},
		{name: "variation of a missing glyph", text: "A?\ufe00V", same: "AV", warn: missing},
		{name: "variation of a glyph without a shape", text: "A\u2800\ufe00", same: "A\u2800"},
		{
			name: "variation and a missing glyph", text: "?A\ufe00V", same: "AV",
			warn: slices.Concat(missing, varied),
		},
		{name: "only invisible characters", text: "\ufe00\u200b\n \U000e0100"},
		{name: "invisible line at the top", text: "\u200b\n \ufeff\nA", same: "A"},
	}
	f := parse(t, square())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := f.Draw(tt.text, roomy())
			if err != nil {
				t.Fatal(err)
			}
			want, err := f.Draw(tt.same, roomy())
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Fills, want.Fills) {
				t.Errorf("fills = %v, want %v", got.Fills, want.Fills)
			}
			if !slices.Equal(got.Warnings, tt.warn) {
				t.Errorf("warnings = %v, want %v", got.Warnings, tt.warn)
			}
		})
	}
}

func TestDrawTTFShapes(t *testing.T) {
	t.Parallel()
	// 半径 0.4 em の円に近い、2 次ベジェ 4 本。つなぎ目の点は省ける
	round := box(100, 100, 900, 900)
	for i := range round {
		round[i].off = true
	}
	f := parse(t, buildTTF(nil,
		testGlyph{char: 'o', advance: 1000, contours: [][]vertex{round, box(400, 400, 600, 600)}},
	))
	const flatnessMM = 0.03
	// 「o」1 字の範囲は 0.8 em 角
	tests := []struct {
		name string
		text string
		size font.Size
		// 刷るときの 1 em
		emMM float64
	}{
		{name: "as large as asked", text: "o", size: font.Size{EmMM: 10, WidthMM: 100, HeightMM: 100}, emMM: 10},
		{name: "larger", text: "o", size: font.Size{EmMM: 80, WidthMM: 100, HeightMM: 100}, emMM: 80},
		{name: "just fits", text: "o", size: font.Size{EmMM: 50, WidthMM: 40, HeightMM: 40}, emMM: 50},
		{name: "too wide", text: "o", size: font.Size{EmMM: 50, WidthMM: 20, HeightMM: 40}, emMM: 25},
		{name: "too tall", text: "o", size: font.Size{EmMM: 50, WidthMM: 40, HeightMM: 10}, emMM: 12.5},
		{name: "a line too wide", text: "ooo", size: font.Size{EmMM: 1000, WidthMM: 28, HeightMM: 1000}, emMM: 10},
		{
			name: "lines too tall", text: strings.Repeat("o\n", 3),
			size: font.Size{EmMM: 1000, WidthMM: 1000, HeightMM: 33}, emMM: 10,
		},
		{
			name: "spaces do not count", text: "o" + strings.Repeat("\u3000", 100),
			size: font.Size{EmMM: 80, WidthMM: 80, HeightMM: 80}, emMM: 80,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := f.Draw(tt.text, tt.size)
			if err != nil {
				t.Fatal(err)
			}
			tolerance := flatnessMM / tt.emMM
			fill := got.Fills[0]
			if math.Abs(fill.Tolerance-tolerance) > 1e-12 {
				t.Errorf("tolerance = %g, want %g", fill.Tolerance, tolerance)
			}
			if len(fill.Rings) != 2 {
				t.Fatalf("rings = %d, want 2", len(fill.Rings))
			}
			// 1 本の 2 階微分は 2×|(-0.4, -0.4)|。n 等分のずれは、それを 8n² で割ったもの
			n := int(math.Ceil(math.Sqrt(0.8 * math.Sqrt2 / 8 / tolerance)))
			if got := len(fill.Rings[0]); got < 4*n || got > 4*n+1 {
				t.Errorf("points = %d, want about %d", got, 4*n)
			}
			b := bounds(outline.Fill{Rings: fill.Rings[:1]})
			if width := b.MaxX - b.MinX; math.Abs(width-0.8) > 1e-9 {
				t.Errorf("width = %g, want 0.8", width)
			}
			if !near(outline.Rect{MinY: b.MinY, MaxY: b.MaxY}, outline.Rect{MinY: 0.1, MaxY: 0.9}) {
				t.Errorf("bounds = %v, want from 0.1 to 0.9 above the baseline", b)
			}
		})
	}
}

// Type 2 charstring の整数
func number(v int) []byte { return append([]byte{28}, be16(v)...) }

func operate(operator byte, args ...int) []byte {
	var out []byte
	for _, a := range args {
		out = append(out, number(a)...)
	}
	return append(out, operator)
}

const (
	hstem     = 1
	rlineto   = 5
	hlineto   = 6
	rrcurveto = 8
	endchar   = 14
	rmoveto   = 21
)

func TestDrawOTF(t *testing.T) {
	t.Parallel()
	arch := slices.Concat(
		operate(rmoveto, 100, 200), operate(rrcurveto, 0, 400, 800, 0, 0, -400), []byte{endchar},
	)
	got, err := parse(t, buildOTF(testGlyph{char: 'n', advance: 1000, program: arch})).Draw("n", roomy())
	if err != nil || len(got.Fills) != 1 || len(got.Fills[0].Rings) != 1 {
		t.Fatalf("Draw() = %+v, %v, want 1 ring", got, err)
	}
	b := bounds(got.Fills[0])
	// 3 次ベジェのいちばん高い所は制御点の高さの 3/4 で、分け目に当たるとは限らない
	if math.Abs(b.MaxY-0.5) > 3e-3 {
		t.Errorf("top = %g, want 0.5", b.MaxY)
	}
	b.MaxY = 0.5
	if want := (outline.Rect{MinX: -0.4, MinY: 0.2, MaxX: 0.4, MaxY: 0.5}); !near(b, want) {
		t.Errorf("bounds = %v, want %v", b, want)
	}
}

// 3 次ベジェの範囲も、制御点でなく端の点で測る
func TestDrawOTFTolerance(t *testing.T) {
	t.Parallel()
	arch := slices.Concat(
		operate(rmoveto, 100, 200), operate(rrcurveto, 0, 900, 800, 0, 0, -500), []byte{endchar},
	)
	f := parse(t, buildOTF(testGlyph{char: 'n', advance: 1000, program: arch}))
	got, err := f.Draw("n", font.Size{EmMM: 100, WidthMM: 40, HeightMM: 10})
	if err != nil {
		t.Fatal(err)
	}
	// 端の点の範囲は、幅 0.8 em・高さ 0.4 em
	if want := 0.03 / 25; math.Abs(got.Fills[0].Tolerance-want) > 1e-12 {
		t.Errorf("tolerance = %g, want %g", got.Fills[0].Tolerance, want)
	}
}

func TestDrawBrokenGlyph(t *testing.T) {
	t.Parallel()
	const broken = "read glyph 2: sfnt: invalid CFF table"
	noMove := slices.Concat(operate(hstem, 0, 10), operate(hlineto, 5), []byte{endchar})
	f := parse(t, buildOTF(
		testGlyph{char: 'x', advance: 1000, program: noMove},
		testGlyph{char: 'y', advance: 1000, program: operate(rlineto, 5)},
	))
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "line without a move", text: "x", want: "read glyph 1: glyph does not start with a move"},
		{name: "broken program", text: "y", want: broken},
		{name: "after a missing glyph", text: "?\ny", want: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := f.Draw(tt.text, roomy())
			if err == nil || err.Error() != tt.want || got.Fills != nil {
				t.Errorf("Draw() = %v, %v, want %q", got, err, tt.want)
			}
		})
	}
}

// 折れ線にする前に、すべての字形を読めることを確かめる
func TestDrawBrokenGlyphBeforePointLimit(t *testing.T) {
	t.Parallel()
	arch := slices.Concat(
		operate(rmoveto, 100, 200), operate(rrcurveto, 0, 400, 800, 0, 0, -400), []byte{endchar},
	)
	f := parse(t, buildOTF(
		testGlyph{char: 'n', advance: 1000, program: arch},
		testGlyph{char: 'y', advance: 1000, program: operate(rlineto, 5)},
	))
	huge := font.Size{EmMM: 1e12, WidthMM: 1e15, HeightMM: 1e15}
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "too many points", text: "n", want: font.ErrTooComplex.Error()},
		{name: "broken glyph at the end", text: "ny", want: "read glyph 2: sfnt: invalid CFF table"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := f.Draw(tt.text, huge)
			if err == nil || err.Error() != tt.want || got.Fills != nil {
				t.Errorf("Draw() = %v, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestDrawBrokenTables(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		table string
		data  []byte
		want  string
	}{
		{
			name: "character outside the cmap", table: "cmap", data: brokenCmap('V'),
			want: "find the glyph of U+0056: sfnt: invalid cmap table",
		},
		{
			name: "glyph outside the font", table: "cmap", data: cmap12(map[rune]int{'V': 99}),
			want: "read the width of glyph 99: sfnt: not found",
		},
		{
			name: "class outside the kerning", table: "GPOS", data: brokenGPOS(1, 2),
			want: "read the kerning of glyph 2: sfnt: invalid GPOS table",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tables := ttfTables(nil,
				testGlyph{char: 'A', advance: 1000, contours: [][]vertex{box(100, 0, 900, 700)}},
				testGlyph{char: 'V', advance: 800, contours: [][]vertex{box(0, -200, 800, 700)}},
			)
			tables[tt.table] = tt.data
			got, err := parse(t, pack(versionTTF, tables)).Draw("AV", roomy())
			if err == nil || err.Error() != tt.want || got.Fills != nil {
				t.Errorf("Draw() = %v, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestDrawPointLimit(t *testing.T) {
	t.Parallel()
	// 点 300 個の輪
	comb := make([]vertex, 300)
	for i := range comb {
		comb[i] = vertex{x: int16(i), y: int16(i % 2 * 500)}
	}
	// 始点と、始点へ戻る線も数える
	dense := testGlyph{char: 'm', advance: 1000, contours: [][]vertex{comb[:299]}}
	loose := testGlyph{char: 'n', advance: 1000, contours: [][]vertex{comb[:298]}}
	one := testGlyph{char: 'i', advance: 1000, contours: [][]vertex{{{x: 0, y: 0}}}}
	line := testGlyph{char: 'l', advance: 1000, contours: [][]vertex{{{x: 0, y: 0}, {x: 5, y: 0}}}}
	f := parse(t, buildTTF(nil, dense, loose, one, line))
	tests := []struct {
		name string
		text string
		err  error
	}{
		{name: "half", text: strings.Repeat("m", 100)},
		{name: "at the limit", text: strings.Repeat("m", 200)},
		{name: "a line over the limit", text: strings.Repeat("m", 199) + "nl", err: font.ErrTooComplex},
		{name: "a point over the limit", text: strings.Repeat("m", 200) + "i", err: font.ErrTooComplex},
		{name: "a glyph over the limit", text: strings.Repeat("m", 201), err: font.ErrTooComplex},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := f.Draw(tt.text, roomy())
			if err != tt.err { //nolint:errorlint // 包まずに返すことも確かめる
				t.Errorf("err = %v, want %v", err, tt.err)
			}
			if err != nil && got.Fills != nil {
				t.Errorf("Draw() = %d fills with error, want none", len(got.Fills))
			}
		})
	}
	if want := "text is too complex: more than 60000 points"; font.ErrTooComplex.Error() != want {
		t.Errorf("ErrTooComplex = %q, want %q", font.ErrTooComplex, want)
	}
}

// 輪の始点だけでも 1 点に数える
func TestDrawPointLimitMove(t *testing.T) {
	t.Parallel()
	// 始点・線 298 本・始点へ戻る線で 300 点
	comb := operate(rmoveto, 0, 0)
	for i := range 298 {
		comb = append(comb, operate(rlineto, 1, 500*(1-i%2*2))...)
	}
	f := parse(t, buildOTF(
		testGlyph{char: 'm', advance: 1000, program: append(comb, endchar)},
		testGlyph{char: 'i', advance: 1000, program: append(operate(rmoveto, 0, 0), endchar)},
	))
	tests := []struct {
		name string
		text string
		err  error
	}{
		{name: "at the limit", text: strings.Repeat("m", 200)},
		{name: "a move over the limit", text: strings.Repeat("m", 200) + "i", err: font.ErrTooComplex},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := f.Draw(tt.text, roomy()); !errors.Is(err, tt.err) {
				t.Errorf("err = %v, want %v", err, tt.err)
			}
		})
	}
}

func TestDrawBlankLinesAround(t *testing.T) {
	t.Parallel()
	f := parse(t, gobold.TTF)
	want, err := f.Draw("Go 1\ng", roomy())
	if err != nil {
		t.Fatal(err)
	}
	if len(want.Fills) != 4 {
		t.Fatalf("fills = %d, want 4", len(want.Fills))
	}
	got, err := f.Draw("\n \nGo 1\ng\n\n\u3000\n", roomy())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Error("blank lines around the text change the drawing")
	}
}

func TestParseError(t *testing.T) {
	t.Parallel()
	valid := square()
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{name: "nothing", want: "parse: sfnt: invalid source data"},
		{name: "not a font", data: []byte("<svg></svg>  "), want: "parse: sfnt: invalid font"},
		{name: "WOFF2", data: []byte("wOF2\x00\x01\x00\x00\x00\x00\x00\x00"), want: "parse: sfnt: invalid font"},
		{
			name: "collection", data: []byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x01"),
			want: "parse: sfnt: invalid single font (data is a font collection)",
		},
		{name: "cut", data: valid[:len(valid)-32], want: "parse: sfnt: invalid source data"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, err := font.Parse(tt.data)
			if err == nil || err.Error() != tt.want || f != nil {
				t.Errorf("Parse() = %v, %v, want %q", f, err, tt.want)
			}
		})
	}
}
