package paramsjson

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type reader struct {
	data []byte
	pos  int
}

func (r *reader) errorf(format string, args ...any) error {
	return fmt.Errorf("invalid JSON at offset %d: "+format, append([]any{r.pos}, args...)...)
}

const null = "null"

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func (r *reader) skipSpace() {
	for r.pos < len(r.data) && isSpace(r.data[r.pos]) {
		r.pos++
	}
}

func (r *reader) peek() (byte, bool) {
	if r.pos >= len(r.data) {
		return 0, false
	}
	return r.data[r.pos], true
}

func (r *reader) expect(c byte) error {
	r.skipSpace()
	if b, ok := r.peek(); !ok || b != c {
		return r.errorf("expected %q", c)
	}
	r.pos++
	return nil
}

// キーの後ろの値は value の中で読み進める
func (r *reader) object(value func(key string) error) error {
	r.skipSpace()
	if b, ok := r.peek(); !ok || b != '{' {
		return errors.New("params must be a JSON object")
	}
	r.pos++
	if err := r.members(value); err != nil {
		return err
	}
	r.skipSpace()
	if r.pos != len(r.data) {
		return errors.New("unexpected data after the JSON object")
	}
	return nil
}

// { の後ろから、対になる } までを読み進める
func (r *reader) members(value func(key string) error) error {
	r.skipSpace()
	if b, ok := r.peek(); ok && b == '}' {
		r.pos++
		return nil
	}
	seen := map[string]bool{}
	for {
		if err := r.member(seen, value); err != nil {
			return err
		}
		r.skipSpace()
		if r.skipByte('}') {
			return nil
		}
		// 値を読むところで後ろが , か } か入力の終わりであることを確かめているので、ここは終わりだけ
		if !r.skipByte(',') {
			return r.errorf("unexpected end")
		}
	}
}

func (r *reader) member(seen map[string]bool, value func(key string) error) error {
	r.skipSpace()
	key, err := r.string()
	if err != nil {
		return err
	}
	if err := r.expect(':'); err != nil {
		return err
	}
	r.skipSpace()
	if seen[key] {
		return fmt.Errorf("duplicate key %.32q", key)
	}
	seen[key] = true
	return value(key)
}

// キーは固定の ASCII なので、エスケープは受け付けない
func (r *reader) string() (string, error) {
	if b, ok := r.peek(); !ok || b != '"' {
		return "", r.errorf("expected a string")
	}
	r.pos++
	start := r.pos
	for {
		b, ok := r.peek()
		switch {
		case !ok:
			return "", r.errorf("unterminated string")
		case b == '"':
			r.pos++
			return string(r.data[start : r.pos-1]), nil
		case b == '\\':
			return "", r.errorf("escape in key is not supported")
		// JSON は U+0000〜U+001F をエスケープさせる
		case b < ' ':
			return "", r.errorf("control character in string")
		}
		r.pos++
	}
}

// 値の文字列。JSON.stringify は対になっていないサロゲートを \ud800 のように書くので、エラーにする
func (r *reader) text(key string) (string, error) {
	if r.literal(null) {
		return "", fmt.Errorf("%s must be a string, got null", key)
	}
	notString := fmt.Errorf("%s must be a string", key)
	if !r.skipByte('"') {
		return "", notString
	}
	v, err := r.quoted()
	if err != nil {
		return "", err
	}
	if !r.atValueEnd() {
		return "", notString
	}
	return v, nil
}

// 始まりの引用符の後ろから、対になる引用符までを読み進める
func (r *reader) quoted() (string, error) {
	var out []byte
	for {
		plain := r.plain()
		if !utf8.Valid(plain) {
			return "", r.errorf("invalid UTF-8 in string")
		}
		out = append(out, plain...)
		switch {
		case r.skipByte('"'):
			return string(out), nil
		case r.skipByte('\\'):
			c, err := r.escaped()
			if err != nil {
				return "", err
			}
			out = utf8.AppendRune(out, c)
		case r.pos == len(r.data):
			return "", r.errorf("unterminated string")
		default:
			return "", r.errorf("control character in string")
		}
	}
}

// 引用符・\・制御文字の手前まで読み進める
func (r *reader) plain() []byte {
	start := r.pos
	for r.pos < len(r.data) && r.data[r.pos] >= ' ' && r.data[r.pos] != '"' && r.data[r.pos] != '\\' {
		r.pos++
	}
	return r.data[start:r.pos]
}

// \ の後ろを読み進める
func (r *reader) escaped() (rune, error) {
	if r.skipByte('u') {
		return r.unicodeEscape()
	}
	const letters, meanings = `"\/bfnrt`, "\"\\/\b\f\n\r\t"
	b, _ := r.peek()
	i := strings.IndexByte(letters, b)
	if i < 0 {
		return 0, r.errorf("invalid escape in string")
	}
	r.pos++
	return rune(meanings[i]), nil
}

// \u の後ろの 4 桁と、サロゲートなら続くもう 1 組を読み進める
func (r *reader) unicodeEscape() (rune, error) {
	c, ok := r.hex4()
	if !ok {
		return 0, r.errorf("invalid escape in string")
	}
	if !utf16.IsSurrogate(c) {
		return c, nil
	}
	if r.skipByte('\\') && r.skipByte('u') {
		low, _ := r.hex4()
		if c = utf16.DecodeRune(c, low); c != utf8.RuneError {
			return c, nil
		}
	}
	return 0, r.errorf("unpaired surrogate in string")
}

func (r *reader) hex4() (rune, bool) {
	const (
		digits   = 4
		base     = 16
		unitBits = 16
	)
	if len(r.data)-r.pos < digits {
		return 0, false
	}
	// 符号や _ は、base を渡した ParseUint が弾く
	v, err := strconv.ParseUint(string(r.data[r.pos:r.pos+digits]), base, unitBits)
	if err != nil {
		return 0, false
	}
	r.pos += digits
	return rune(v), true
}

func (r *reader) boolean(key string) (bool, error) {
	switch {
	case r.literal("true"):
		return true, nil
	case r.literal("false"):
		return false, nil
	case r.literal(null):
		return false, fmt.Errorf("%s must be true or false, got null", key)
	default:
		return false, fmt.Errorf("%s must be true or false", key)
	}
}

// 値の全体が word のときだけ読み進める
func (r *reader) literal(word string) bool {
	start := r.pos
	if !bytes.HasPrefix(r.data[start:], []byte(word)) {
		return false
	}
	r.pos += len(word)
	if r.atValueEnd() {
		return true
	}
	r.pos = start
	return false
}

// [strconv.ParseFloat] が 0x・inf・_ なども受け付けるので、先に JSON の数値の文法を確かめる
func (r *reader) number(key string) (float64, error) {
	if r.literal(null) {
		return 0, fmt.Errorf("%s must be a number, got null", key)
	}
	start := r.pos
	mantissaEnd, ok := r.scanNumber()
	if !ok || !r.atValueEnd() {
		return 0, fmt.Errorf("%s must be a number", key)
	}
	v, err := strconv.ParseFloat(string(r.data[start:r.pos]), 64)
	// 文法は確かめてあるので、ParseFloat のエラーは範囲外（ErrRange）だけになる。
	// アンダーフローは ParseFloat でエラーにならず 0 になる
	if err != nil || (v == 0 && bytes.ContainsAny(r.data[start:mantissaEnd], "123456789")) {
		return 0, fmt.Errorf("%s is out of range", key)
	}
	return v, nil
}

// JSON の数値の文法に合う分だけ読み進め、仮数部（指数の前）の終わりの位置を返す
func (r *reader) scanNumber() (int, bool) {
	r.skipByte('-')
	if !r.scanInt() {
		return 0, false
	}
	if r.skipByte('.') && r.digits() == 0 {
		return 0, false
	}
	mantissaEnd := r.pos
	if !r.scanExponent() {
		return 0, false
	}
	return mantissaEnd, true
}

// 0 か、0 で始まらない数字の並び
func (r *reader) scanInt() bool {
	switch b, _ := r.peek(); {
	case b == '0':
		r.pos++
	case '1' <= b && b <= '9':
		r.digits()
	default:
		return false
	}
	return true
}

// 指数がないときも真
func (r *reader) scanExponent() bool {
	if !r.skipByte('e') && !r.skipByte('E') {
		return true
	}
	if !r.skipByte('+') {
		r.skipByte('-')
	}
	return r.digits() > 0
}

func (r *reader) skipByte(c byte) bool {
	if b, ok := r.peek(); ok && b == c {
		r.pos++
		return true
	}
	return false
}

// 読み進めた桁数を返す
func (r *reader) digits() int {
	start := r.pos
	for r.pos < len(r.data) && '0' <= r.data[r.pos] && r.data[r.pos] <= '9' {
		r.pos++
	}
	return r.pos - start
}

// 値の後ろが空白を挟んで , か } か入力の終わりか（読み進めない）
func (r *reader) atValueEnd() bool {
	i := r.pos
	for i < len(r.data) && isSpace(r.data[i]) {
		i++
	}
	return i == len(r.data) || r.data[i] == ',' || r.data[i] == '}'
}
