package params

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	maxTextRunes  = 200
	minTextMM     = 1.0
	maxTextMM     = maxDimMM
	defaultTextMM = 10.0
)

// 文字の長さと大きさ。Validate と分けてあるので、文字を置くときは両方を通すこと
func (p Params) ValidateText() error {
	if n := utf8.RuneCountInString(p.Text); n > maxTextRunes {
		return fmt.Errorf("text must be at most %d characters: %d", maxTextRunes, n)
	}
	// NaN も弾くため、範囲の中にあることを肯定形で確かめる
	if !(p.TextMM >= minTextMM && p.TextMM <= maxTextMM) {
		return fmt.Errorf("textMm must be between %g and %g mm: %g", minTextMM, maxTextMM, p.TextMM)
	}
	return nil
}

// 空白と改行だけなら、文字がないものとして扱う
func (p Params) HasText() bool { return strings.TrimSpace(p.Text) != "" }
