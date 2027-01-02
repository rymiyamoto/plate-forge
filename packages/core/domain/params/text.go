package params

import (
	"fmt"
	"unicode"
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

func (p Params) HasText() bool { return !Blank(p.Text) }

// 空白・改行と目に見えない文字だけなら、文字がないものとして扱う。
// 画面（apps/web/src/model/text.ts）も同じ判定で、フォントを渡すかを決める
func Blank(text string) bool {
	for _, c := range text {
		if !unicode.IsSpace(c) && !Invisible(c) {
			return false
		}
	}
	return true
}

// 字形の選び方や並べ方を指定するだけの文字か。unicode の表を使うと WASM が大きくなるので、範囲で見る
func Invisible(c rune) bool {
	ranges := [...]struct{ first, last rune }{
		{0x00ad, 0x00ad},   // ソフトハイフン
		{0x034f, 0x034f},   // 結合書記素結合子
		{0x200b, 0x200f},   // 幅のない空白・結合の指定・書字方向マーク
		{0x202a, 0x202e},   // 書字方向の埋め込みと上書き
		{0x2060, 0x2064},   // 単語結合子・見えない演算子
		{0x2066, 0x2069},   // 書字方向の分離
		{0xfe00, 0xfe0f},   // 異体字セレクタ
		{0xfeff, 0xfeff},   // BOM
		{0xe0100, 0xe01ef}, // 異体字セレクタ補助
	}
	for _, r := range ranges {
		if c >= r.first && c <= r.last {
			return true
		}
	}
	return false
}
