package generate_test

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

// 幅と高さの単位は em
func textOf(width, height float64) *generate.Text {
	return &generate.Text{Fills: []outline.Fill{rect(-width/2, 0, width/2, height)}}
}

// 高さに対する幅
func logoOf(ratio float64) *generate.Logo {
	return &generate.Logo{Fills: []outline.Fill{rect(0, 0, ratio, 1)}}
}

func names(res generate.Result) []string {
	out := make([]string, len(res.Parts))
	for i, p := range res.Parts {
		out[i] = p.Name
	}
	return out
}

// 盛り上げた部品の xy の範囲
type area struct{ minX, minY, maxX, maxY float32 }

func areaOf(t *testing.T, res generate.Result, name string) *area {
	t.Helper()
	i := slices.IndexFunc(res.Parts, func(p plate.Part) bool { return p.Name == name })
	if i < 0 {
		return nil
	}
	b := bounds(res.Parts[i].Positions)
	if b.minZ != 2.6 || b.maxZ != 4.2 {
		t.Errorf("%s is from z=%g to %g, want 2.6 to 4.2", name, b.minZ, b.maxZ)
	}
	return &area{b.minX, b.minY, b.maxX, b.maxY}
}

func checkArea(t *testing.T, res generate.Result, name string, want *area) {
	t.Helper()
	got := areaOf(t, res, name)
	if (got == nil) != (want == nil) || (got != nil && *got != *want) {
		t.Errorf("%s = %+v, want %+v", name, got, want)
	}
}

// 100×100 mm のプレートで、余白の内側は 80×80 mm、ロゴと文字の間は 5 mm
func TestPlateTextArrangement(t *testing.T) {
	t.Parallel()
	shrunk := []string{generate.WarnTextShrunk}
	tests := []struct {
		name          string
		width, height float64 // 0 なら既定
		textMM        float64
		logo          *generate.Logo
		text          *generate.Text
		wantLogo      *area
		wantText      *area
		warn          []string
	}{
		{name: "text", textMM: 10, text: textOf(4, 1), wantText: &area{-20, -5, 20, 5}},
		{name: "as wide as the space", textMM: 10, text: textOf(8, 1), wantText: &area{-40, -5, 40, 5}},
		{
			name: "wider than the space", textMM: 10.01, text: textOf(8, 1),
			wantText: &area{-40, -5, 40, 5}, warn: shrunk,
		},
		{name: "much wider", textMM: 1000, text: textOf(8, 2), wantText: &area{-40, -10, 40, 10}, warn: shrunk},
		{name: "as tall as the space", textMM: 10, text: textOf(1, 8), wantText: &area{-5, -40, 5, 40}},
		{
			name: "taller than the space", textMM: 10.01, text: textOf(1, 8),
			wantText: &area{-5, -40, 5, 40}, warn: shrunk,
		},
		{
			name: "margins from the short side", width: 170, height: 50, textMM: 20, text: textOf(8, 1),
			wantText: &area{-80, -10, 80, 10},
		},
		// 80 - 5 - 10 = 65 mm がロゴの高さになる
		{
			name: "logo as tall as the rest", textMM: 10, logo: logoOf(1), text: textOf(4, 1),
			wantLogo: &area{-32.5, -25, 32.5, 40}, wantText: &area{-20, -40, 20, -30},
		},
		{
			name: "wide logo", textMM: 10, logo: logoOf(4), text: textOf(4, 1),
			wantLogo: &area{-40, -2.5, 40, 17.5}, wantText: &area{-20, -17.5, 20, -7.5},
		},
		{
			name: "margins and gap from the short side", width: 60, textMM: 10, logo: logoOf(4), text: textOf(2, 1),
			wantLogo: &area{-24, 0.5, 24, 12.5}, wantText: &area{-10, -12.5, 10, -2.5},
		},
		// 文字は、余白の内側の高さの半分の 40 mm まで
		{
			name: "half of the height", textMM: 10, logo: logoOf(1), text: textOf(1, 4),
			wantLogo: &area{-17.5, 5, 17.5, 40}, wantText: &area{-5, -40, 5, 0},
		},
		{
			name: "over half of the height", textMM: 10.01, logo: logoOf(1), text: textOf(1, 4),
			wantLogo: &area{-17.5, 5, 17.5, 40}, wantText: &area{-5, -40, 5, 0}, warn: shrunk,
		},
		// ロゴがなければ、残りの高さも使う
		{
			name: "empty logo", textMM: 10, logo: &generate.Logo{}, text: textOf(1, 8),
			wantText: &area{-5, -40, 5, 40},
		},
		{name: "empty text", textMM: 10, logo: logoOf(1), text: &generate.Text{}, wantLogo: &area{-40, -40, 40, 40}},
		{name: "empty logo and text", textMM: 10, logo: &generate.Logo{}, text: &generate.Text{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.WidthMM, p.HeightMM = 100, 100
			p.Text, p.TextMM = "a", tt.textMM
			if tt.width > 0 {
				p.WidthMM = tt.width
			}
			if tt.height > 0 {
				p.HeightMM = tt.height
			}
			res, err := generate.Plate(p, tt.logo, tt.text)
			if err != nil {
				t.Fatal(err)
			}
			checkArea(t, res, plate.PartLogo, tt.wantLogo)
			checkArea(t, res, plate.PartText, tt.wantText)
			if want := tt.logo != nil && tt.wantLogo == nil; res.LogoEmpty != want {
				t.Errorf("LogoEmpty = %t, want %t", res.LogoEmpty, want)
			}
			if want := tt.wantText == nil; res.TextEmpty != want {
				t.Errorf("TextEmpty = %t, want %t", res.TextEmpty, want)
			}
			if !slices.Equal(res.Warnings, tt.warn) {
				t.Errorf("warnings = %v, want %v", res.Warnings, tt.warn)
			}
		})
	}
}

func checkOneChange(t *testing.T, p params.Params, res generate.Result) {
	t.Helper()
	// 盛り上げは余白の内側に収まるので、下辺（y=-50）より先のタブには載らない
	for _, part := range res.Parts[1:] {
		b := bounds(part.Positions)
		if b.minY < -40 {
			t.Errorf("%s is down to y=%g, want within -40", part.Name, b.minY)
		}
		if part.Filament != 2 || b.minZ != 2.6 || b.maxZ != 4.2 {
			t.Errorf("%s is on filament %d from z=%g to %g, want 2 from 2.6 to 4.2",
				part.Name, part.Filament, b.minZ, b.maxZ)
		}
	}
	want, _ := p.ColorChange()
	if raised := len(res.Parts) > 1; (res.ColorChange != nil) != raised || (raised && *res.ColorChange != want) {
		t.Errorf("ColorChange = %+v, want %+v only with a raised part", res.ColorChange, want)
	}
}

// AMS のない機械でも刷れるよう、土台の上はすべて同じ色・同じ層にし、色替えを 1 回だけにする
func TestPlateTextColorChange(t *testing.T) {
	t.Parallel()
	off := params.WarnBaseOffLayers
	const base, logo, text = plate.PartBase, plate.PartLogo, plate.PartText
	tests := []struct {
		name  string
		raise float64
		layer float64
		tab   bool
		logo  *generate.Logo
		text  *generate.Text
		parts []string
		warn  []string
	}{
		{name: "text", raise: 1.6, layer: 0.2, text: textOf(1, 1), parts: []string{base, text}},
		{
			name: "logo and text", raise: 1.6, layer: 0.2, logo: logoOf(1), text: textOf(1, 1),
			parts: []string{base, logo, text},
		},
		{
			name: "one warning about the layers", raise: 1.6, layer: 0.7, logo: logoOf(1), text: textOf(100, 1),
			parts: []string{base, logo, text}, warn: []string{generate.WarnTextShrunk, off},
		},
		{
			name: "with a tab", raise: 1.6, layer: 0.2, tab: true, logo: logoOf(1), text: textOf(1, 1),
			parts: []string{base, logo, text},
		},
		{
			name: "text with a tab", raise: 1.6, layer: 0.2, tab: true, text: textOf(1, 1),
			parts: []string{base, text},
		},
		{
			name: "empty logo", raise: 1.6, layer: 0.2, logo: &generate.Logo{}, text: textOf(1, 1),
			parts: []string{base, text},
		},
		{
			name: "empty text", raise: 1.6, layer: 0.2, logo: logoOf(1), text: &generate.Text{},
			parts: []string{base, logo},
		},
		{name: "only empty text", raise: 1.6, layer: 0.7, text: &generate.Text{}, parts: []string{base}},
		// 大きさの警告は、盛り上げなくても付ける
		{
			name: "no raise", raise: 0, layer: 0.7, logo: logoOf(1), text: textOf(100, 1),
			parts: []string{base}, warn: []string{generate.WarnTextShrunk},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.WidthMM, p.HeightMM = 100, 100
			p.RaiseMM, p.LayerMM, p.Tab = tt.raise, tt.layer, tt.tab
			res, err := generate.Plate(p, tt.logo, tt.text)
			if err != nil {
				t.Fatal(err)
			}
			if got := names(res); !slices.Equal(got, tt.parts) {
				t.Fatalf("parts = %v, want %v", got, tt.parts)
			}
			checkOneChange(t, p, res)
			if top := bounds(res.Parts[0].Positions).maxZ; top != 2.6 {
				t.Errorf("base is up to z=%g, want 2.6", top)
			}
			if !slices.Equal(res.Warnings, tt.warn) {
				t.Errorf("warnings = %v, want %v", res.Warnings, tt.warn)
			}
		})
	}
}

func TestPlateTextTooSmall(t *testing.T) {
	t.Parallel()
	const kanji = "\u6f22"
	small, shrunk := generate.WarnTextTooSmall, generate.WarnTextShrunk
	tests := []struct {
		name string
		text string
		size float64
		fill *generate.Text
		warn []string
	}{
		{name: "below", text: kanji, size: 5.99, warn: []string{small}},
		{name: "at the limit", text: kanji, size: 6},
		{name: "above", text: kanji, size: 6.01},
		{name: "smallest", text: kanji, size: 1, warn: []string{small}},
		// 80 mm に 14 文字・13 文字
		{name: "shrunk below", text: kanji, size: 10, fill: textOf(14, 1), warn: []string{shrunk, small}},
		{name: "shrunk above", text: kanji, size: 10, fill: textOf(13, 1), warn: []string{shrunk}},
		{name: "empty", text: kanji, size: 1, fill: &generate.Text{}},
		{name: "latin", text: "Go 1.27, \u00e9\u03b1", size: 1},
		{name: "after latin", text: "Go\n" + kanji, size: 1, warn: []string{small}},
	}
	for _, r := range []struct{ first, last rune }{
		{0x3005, 0x3007}, {0x3040, 0x30ff}, {0x31f0, 0x9fff}, {0xf900, 0xfaff}, {0xff66, 0xff9f}, {0x20000, 0x3ffff},
	} {
		for c, inside := range map[rune]bool{r.first - 1: false, r.first: true, r.last: true, r.last + 1: false} {
			i := len(tests)
			tests = append(tests, tests[0])
			tests[i].name, tests[i].text, tests[i].size, tests[i].warn = string(c), string(c), 1, nil
			if inside {
				tests[i].warn = []string{small}
			}
		}
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.WidthMM, p.HeightMM = 100, 100
			p.Text, p.TextMM = tt.text, tt.size
			fill := tt.fill
			if fill == nil {
				fill = textOf(1, 1)
			}
			res, err := generate.Plate(p, nil, fill)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(res.Warnings, tt.warn) {
				t.Errorf("warnings = %v, want %v", res.Warnings, tt.warn)
			}
		})
	}
}

func TestPlateTextSizes(t *testing.T) {
	t.Parallel()
	for _, size := range []float64{0.1, 0.2, 1, 999.9, 1000} {
		for _, text := range []*generate.Text{textOf(1, 1), textOf(200, 1), textOf(1, 250)} {
			p := params.Default()
			p.WidthMM, p.HeightMM = size, size
			res, err := generate.Plate(p, logoOf(1), text)
			if err != nil {
				t.Fatalf("%g mm: %v", size, err)
			}
			// 丸めた分だけ、余白にはみ出してよい
			limit := float32(size*0.4 + 0.0011)
			for _, part := range res.Parts[1:] {
				if b := bounds(part.Positions); min(b.minX, b.minY) < -limit || max(b.maxX, b.maxY) > limit {
					t.Errorf("%g mm: %s = %+v, want within ±%g", size, part.Name, b, limit)
				}
			}
			if logo, text := areaOf(t, res, plate.PartLogo), areaOf(t, res, plate.PartText); logo == nil ||
				(text != nil && math.Abs(float64(logo.minY-text.maxY)-size*0.05) > 0.0011) {
				t.Errorf("%g mm: logo %+v and text %+v, want a gap of %g", size, logo, text, size*0.05)
			}
		}
	}
}

func TestPlateTextLimits(t *testing.T) {
	t.Parallel()
	const badSize = "invalid params: textMm must be between 1 and 1000 mm: "
	tests := []struct {
		name   string
		textMM float64
		runes  int
		text   *generate.Text
		want   string
	}{
		{name: "size below min", textMM: 0.99, text: textOf(1, 1), want: badSize + "0.99"},
		{name: "size at min", textMM: 1, text: textOf(1, 1)},
		{name: "size at max", textMM: 1000, text: textOf(1, 1)},
		{name: "size above max", textMM: 1001, text: textOf(1, 1), want: badSize + "1001"},
		{name: "longest", textMM: 10, runes: 200, text: textOf(1, 1)},
		{
			name: "too long", textMM: 10, runes: 201, text: textOf(1, 1),
			want: "invalid params: text must be at most 200 characters: 201",
		},
		{name: "not checked without text", textMM: 0, runes: 201},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.Text, p.TextMM = strings.Repeat("a", tt.runes), tt.textMM
			_, err := generate.Plate(p, nil, tt.text)
			if got := message(err); got != tt.want {
				t.Errorf("error = %q, want %q", got, tt.want)
			}
		})
	}
}

func message(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestPlateTextInvalid(t *testing.T) {
	t.Parallel()
	broken := []outline.Fill{rect(0, 0, 1, math.NaN())}
	const reason = "outline has a coordinate that is not finite"
	tests := []struct {
		name   string
		logo   *generate.Logo
		text   *generate.Text
		want   string
		ofText bool
	}{
		{name: "text", text: &generate.Text{Fills: broken}, want: "place text: " + reason, ofText: true},
		{
			name: "text with a logo", logo: logoOf(1), text: &generate.Text{Fills: broken},
			want: "place text: " + reason, ofText: true,
		},
		{name: "logo with a text", logo: &generate.Logo{Fills: broken}, text: textOf(1, 1), want: "place logo: " + reason},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res, err := generate.Plate(params.Default(), tt.logo, tt.text)
			if message(err) != tt.want || errors.Is(err, generate.ErrText) != tt.ofText {
				t.Errorf("error = %v, want %q (of the text: %t)", err, tt.want, tt.ofText)
			}
			if res.Parts != nil || res.Warnings != nil {
				t.Errorf("result = %+v with error, want zero Result", res)
			}
		})
	}
}
