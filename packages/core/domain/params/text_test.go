package params_test

import (
	"math"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

func TestValidateText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		mm   float64
		want string
	}{
		{name: "no text", mm: 10},
		{name: "one character", text: "a", mm: 10},
		{name: "100 characters", text: strings.Repeat("a", 100), mm: 10},
		{name: "200 characters", text: strings.Repeat("a", 200), mm: 10},
		{name: "200 characters of 4 bytes", text: strings.Repeat("\U00020bb7", 200), mm: 10},
		{name: "201 characters", text: strings.Repeat("a", 201), mm: 10, want: "text must be at most 200 characters: 201"},
		{
			name: "201 characters with a line break", text: strings.Repeat("a", 200) + "\n", mm: 10,
			want: "text must be at most 200 characters: 201",
		},
		{name: "below min", mm: math.Nextafter(1, 0), want: "textMm must be between 1 and 1000 mm: 0.9999999999999999"},
		{name: "min", mm: 1},
		{name: "middle", mm: 500},
		{name: "max", mm: 1000},
		{name: "above max", mm: math.Nextafter(1000, 2000), want: "textMm must be between 1 and 1000 mm: 1000.0000000000001"},
		{name: "zero", mm: 0, want: "textMm must be between 1 and 1000 mm: 0"},
		{name: "NaN", mm: math.NaN(), want: "textMm must be between 1 and 1000 mm: NaN"},
		{name: "infinity", mm: math.Inf(1), want: "textMm must be between 1 and 1000 mm: +Inf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := params.Params{Text: tt.text, TextMM: tt.mm}.ValidateText()
			if got := errorText(err); got != tt.want {
				t.Errorf("ValidateText() = %q, want %q", got, tt.want)
			}
		})
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestHasText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "empty"},
		{name: "spaces, tabs and line breaks", text: " \t\r\n\n"},
		{name: "ideographic space", text: "\u3000\n"},
		{name: "letter", text: "a", want: true},
		{name: "letter among spaces", text: "\n \u3000a\n", want: true},
		{name: "invisible character", text: "\u200b"},
		{name: "invisible characters among spaces", text: " \ufeff\n\U000e0100\u3000"},
		{name: "letter among invisible characters", text: "\u200ba\ufe00", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := (params.Params{Text: tt.text}).HasText(); got != tt.want {
				t.Errorf("HasText(%q) = %t, want %t", tt.text, got, tt.want)
			}
		})
	}
}

func TestInvisible(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		outside []rune
		inside  []rune
	}{
		{name: "soft hyphen", outside: []rune{0xac, 0xae}, inside: []rune{0xad}},
		{name: "grapheme joiner", outside: []rune{0x34e, 0x350}, inside: []rune{0x34f}},
		{name: "zero width", outside: []rune{0x200a, 0x2010}, inside: []rune{0x200b, 0x200d, 0x200f}},
		{name: "direction", outside: []rune{0x2029, 0x202f}, inside: []rune{0x202a, 0x202c, 0x202e}},
		{name: "word joiner", outside: []rune{0x205f, 0x2065}, inside: []rune{0x2060, 0x2062, 0x2064}},
		{name: "isolate", outside: []rune{0x2065, 0x206a}, inside: []rune{0x2066, 0x2067, 0x2069}},
		{name: "variation", outside: []rune{0xfdff, 0xfe10}, inside: []rune{0xfe00, 0xfe07, 0xfe0d, 0xfe0e, 0xfe0f}},
		{name: "byte order mark", outside: []rune{0xfefe, 0xff00}, inside: []rune{0xfeff}},
		{name: "more variations", outside: []rune{0xe00ff, 0xe01f0}, inside: []rune{0xe0100, 0xe0177, 0xe01ef}},
		{name: "letters", outside: []rune{0, ' ', 'a', 0x845b, 0x10ffff}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for want, chars := range map[bool][]rune{false: tt.outside, true: tt.inside} {
				for _, c := range chars {
					if got := params.Invisible(c); got != want {
						t.Errorf("Invisible(%U) = %t, want %t", c, got, want)
					}
				}
			}
		})
	}
}
