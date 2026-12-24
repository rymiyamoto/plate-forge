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
