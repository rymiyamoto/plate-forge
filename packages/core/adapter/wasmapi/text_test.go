package wasmapi_test

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/sfnt"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/font"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/stl"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/threemf"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/wasmapi"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

// gobold の「@」の字形だけを outline にし、ほかは空にしたフォント
func fontOf(t *testing.T, outline []byte) []byte {
	t.Helper()
	f, err := sfnt.Parse(gobold.TTF)
	if err != nil {
		t.Fatal(err)
	}
	at, err := f.GlyphIndex(nil, '@')
	if err != nil {
		t.Fatal(err)
	}
	data := slices.Clone(gobold.TTF)
	replace := func(tag string, table []byte) {
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
		entry := data[entryOf(tag):]
		binary.BigEndian.PutUint32(entry[8:], uint32(len(data)&0xffffffff))
		binary.BigEndian.PutUint32(entry[12:], uint32(len(table)&0xffffffff))
		data = append(data, table...)
	}
	loca := make([]byte, 4*(f.NumGlyphs()+1))
	for i := int(at) + 1; i <= f.NumGlyphs(); i++ {
		binary.BigEndian.PutUint32(loca[4*i:], uint32(len(outline)&0xffffffff))
	}
	head := slices.Clone(gobold.TTF[binary.BigEndian.Uint32(gobold.TTF[entryOf("head")+8:]):][:54])
	head[51] = 1 // loca は 32 ビット
	replace("glyf", outline)
	replace("loca", loca)
	replace("head", head)
	return data
}

// 表の一覧の、tag の項目の場所
func entryOf(tag string) int {
	const header, entry = 12, 16
	at := header
	for string(gobold.TTF[at:at+4]) != tag {
		at += entry
	}
	return at
}

// 輪 1 つの字形。点はのこぎりの刃のように並ぶ
func saw(points int) []byte {
	out := append([]byte{0, 1}, make([]byte, 8)...)
	out = binary.BigEndian.AppendUint16(out, uint16((points-1)&0xffff))
	out = append(out, 0, 0)
	out = append(out, bytes.Repeat([]byte{1}, points)...)
	for i := range 2 * points {
		// 前の点との差。x は 1 ずつ、y は 0 と 1000 の間を行き来する
		d := 1
		if i >= points {
			d = 1000 - i%2*2000
		}
		out = binary.BigEndian.AppendUint16(out, uint16(d&0xffff))
	}
	return append(out, make([]byte, -len(out)&3)...)
}

func core(t *testing.T, data []byte) *wasmapi.Core {
	t.Helper()
	c := new(wasmapi.Core)
	if err := c.SetFont(data); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGenerateText(t *testing.T) {
	t.Parallel()
	const (
		square  = `<svg viewBox="0 0 100 100"><rect width="20" height="20"/><text>a</text></svg>`
		nothing = `<svg viewBox="0 0 100 100"></svg>`
	)
	const base, logo, text = plate.PartBase, plate.PartLogo, plate.PartText
	tests := []struct {
		name   string
		params string
		logo   string
		parts  []string
		warn   []string
	}{
		{name: "text", params: `{"text":"Go"}`, parts: []string{base, text}},
		{name: "blank", params: `{"text":" \n\u3000"}`, parts: []string{base}},
		{name: "invisible", params: `{"text":"\ufe00 \u200b\n\udb40\udd00"}`, parts: []string{base}},
		{
			name: "invisible with a logo", params: `{"text":"\ufeff"}`, logo: square,
			parts: []string{base, logo}, warn: []string{svg.WarnText},
		},
		{
			name: "variation", params: `{"text":"G\udb40\udd00o"}`,
			parts: []string{base, text}, warn: []string{font.WarnVariationIgnored},
		},
		{
			name: "variation of a missing glyph", params: `{"text":"\u845b\udb40\udd00"}`,
			parts: []string{base}, warn: []string{font.WarnMissingGlyphs},
		},
		{
			name: "blank with a logo", params: `{"text":" "}`, logo: square,
			parts: []string{base, logo}, warn: []string{svg.WarnText},
		},
		{
			name: "order of the warnings", params: `{"text":"Go\u3042","textMm":5,"widthMm":200,"layerMm":0.7}`, logo: square,
			parts: []string{base, logo, text},
			warn: []string{
				params.WarnExceedsBed, generate.WarnTextTooSmall, params.WarnBaseOffLayers, svg.WarnText,
				font.WarnMissingGlyphs,
			},
		},
		{
			name: "only missing glyphs", params: `{"text":"\u3042"}`,
			parts: []string{base}, warn: []string{font.WarnMissingGlyphs},
		},
		{
			name: "only missing glyphs with a logo without shapes", params: `{"text":"\u3042"}`, logo: nothing,
			parts: []string{base}, warn: []string{wasmapi.WarnSVGNoShapes, font.WarnMissingGlyphs},
		},
		{
			name: "logo without shapes", params: `{"text":"Go"}`, logo: nothing,
			parts: []string{base, text}, warn: []string{wasmapi.WarnSVGNoShapes},
		},
	}
	c := core(t, gobold.TTF)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res, err := c.Generate(tt.params, []byte(tt.logo))
			if err != nil {
				t.Fatal(err)
			}
			if got := partNames(res); !slices.Equal(got, tt.parts) {
				t.Errorf("parts = %v, want %v", got, tt.parts)
			}
			if !slices.Equal(res.Warnings, tt.warn) {
				t.Errorf("warnings = %v, want %v", res.Warnings, tt.warn)
			}
		})
	}
}

func TestGenerateTextWithoutShapes(t *testing.T) {
	t.Parallel()
	const none, missing = wasmapi.WarnTextNoShapes, font.WarnMissingGlyphs
	// 「@」は面積のない線で、ほかの文字は字形が空
	c := core(t, fontOf(t, saw(2)))
	for text, want := range map[string][]string{
		"@":       {none},
		`@\u3042`: {missing, none},
		"a":       {none},
		// 盛り上げていないので、異体字の指定のことは知らせない
		`@\ufe00`:       {none},
		`@\ufe00\u3042`: {missing, none},
		`\u3042`:        {missing},
	} {
		res, err := c.Generate(`{"text":"`+text+`"}`, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Parts) != 1 || res.ColorChange != nil || !slices.Equal(res.Warnings, want) {
			t.Errorf("%q: parts = %v, warnings = %v, want only the base and %v", text, partNames(res), res.Warnings, want)
		}
	}
}

func TestGenerateTextError(t *testing.T) {
	t.Parallel()
	const noFont = "invalid font: no font is set"
	many := `{"text":"` + strings.Repeat("@", 200) + `"}`
	tests := []struct {
		name   string
		font   []byte
		params string
		logo   string
		want   string
	}{
		{name: "no font", params: `{"text":"a"}`, want: noFont},
		{name: "no font for a blank", params: `{"text":" \t\n"}`},
		{name: "no font for invisible characters", params: `{"text":"\u200b \ufe0f"}`},
		{name: "no font after the logo", params: `{"text":"a"}`, logo: "<", want: "invalid svg: line 1: malformed tag"},
		{
			name: "too long", font: gobold.TTF, params: `{"text":"` + strings.Repeat("a", 201) + `"}`,
			want: "invalid params: text must be at most 200 characters: 201",
		},
		{
			name: "too small", font: gobold.TTF, params: `{"textMm":0.99}`,
			want: "invalid params: textMm must be between 1 and 1000 mm: 0.99",
		},
		{
			name: "broken glyph", font: fontOf(t, saw(256)[:16]), params: many,
			want: "invalid font: read glyph 35: sfnt: invalid glyph data",
		},
		{name: "as many points as allowed", font: fontOf(t, saw(299)), params: many},
		{
			name: "too many points", font: fontOf(t, saw(300)), params: many,
			want: "invalid text: text is too complex: more than 60000 points",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := new(wasmapi.Core)
			if tt.font != nil {
				c = core(t, tt.font)
			}
			_, err := c.Generate(tt.params, []byte(tt.logo))
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tt.want {
				t.Errorf("Generate() error = %q, want %q", got, tt.want)
			}
			if _, exportErr := c.Export("stl", tt.params, []byte(tt.logo)); (exportErr == nil) != (err == nil) {
				t.Errorf("Export() error = %v, want the same as Generate(): %v", exportErr, err)
			}
		})
	}
}

// 空白は刷る形にならないので、増やしても曲線は粗くならない
func TestGenerateTextWithSpaces(t *testing.T) {
	t.Parallel()
	c := core(t, gobold.TTF)
	draw := func(text string) []float32 {
		res, err := c.Generate(`{"text":"`+text+`","textMm":80,"widthMm":100,"heightMm":100}`, nil)
		if err != nil || len(res.Parts) != 2 {
			t.Fatalf("Generate() = %v, %v, want 2 parts", partNames(res), err)
		}
		return res.Parts[1].Positions
	}
	want := draw("o")
	if got := draw("o" + strings.Repeat("\u3000", 100)); len(got) != len(want) {
		t.Errorf("triangles = %d, want %d as without the spaces", len(got)/9, len(want)/9)
	}
}

// 収まる大きさまで縮むので、それより大きい指定では細かさも変わらない
func TestGenerateTextShrunk(t *testing.T) {
	t.Parallel()
	c := core(t, gobold.TTF)
	draw := func(textMM string) []float32 {
		res, err := c.Generate(`{"text":"Go","widthMm":100,"heightMm":60,"textMm":`+textMM+`}`, nil)
		if err != nil || len(res.Parts) != 2 {
			t.Fatalf("Generate() = %v, %v, want 2 parts", partNames(res), err)
		}
		return res.Parts[1].Positions
	}
	if !slices.Equal(draw("100"), draw("1000")) {
		t.Error("the shape depends on the size before shrinking")
	}
}

func TestSetFont(t *testing.T) {
	t.Parallel()
	sawed := fontOf(t, saw(3))
	generated := func(c *wasmapi.Core) []float32 {
		res, err := c.Generate(`{"text":"@"}`, nil)
		if err != nil || len(res.Parts) != 2 {
			t.Fatalf("Generate() = %v, %v, want 2 parts", partNames(res), err)
		}
		return res.Parts[1].Positions
	}
	c := core(t, gobold.TTF)
	first := generated(c)
	for _, broken := range [][]byte{nil, []byte("not a font"), sawed[:100]} {
		if err := c.SetFont(broken); err == nil || !strings.HasPrefix(err.Error(), "invalid font: parse: sfnt: ") {
			t.Errorf("SetFont() error = %v, want an invalid font", err)
		}
		if !slices.Equal(generated(c), first) {
			t.Error("the font has changed after an error")
		}
	}
	if err := c.SetFont(sawed); err != nil {
		t.Fatal(err)
	}
	if second := generated(c); slices.Equal(second, first) || !slices.Equal(second, generated(core(t, sawed))) {
		t.Error("the font has not been replaced")
	}
}

func TestExportText(t *testing.T) {
	t.Parallel()
	const text, logo = `{"text":"Go"}`, `<svg viewBox="0 0 9 9"><rect width="9" height="9"/></svg>`
	c := core(t, gobold.TTF)
	res, err := c.Generate(text, []byte(logo))
	if err != nil || len(res.Parts) != 3 {
		t.Fatalf("Generate() = %v, %v, want 3 parts", partNames(res), err)
	}
	stand, err := new(wasmapi.Core).Export("stand", `{}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	for format, want := range map[string][]byte{
		"stl": stl.Write(res.Parts), "3mf": threemf.Write(res.Parts), "stand": stand,
	} {
		if got, err := c.Export(format, text, []byte(logo)); err != nil || !bytes.Equal(got, want) {
			t.Errorf("Export(%q) = %d bytes, %v, want %d bytes", format, len(got), err, len(want))
		}
	}
	// 台座は文字を読まないので、フォントがなくても作れる
	if got, err := new(wasmapi.Core).Export("stand", text, nil); err != nil || !bytes.Equal(got, stand) {
		t.Errorf("Export(stand) without a font = %d bytes, %v, want %d bytes", len(got), err, len(stand))
	}
}
