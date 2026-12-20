package params

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
)

type reader struct {
	data []byte
	pos  int
}

func (r *reader) errorf(format string, args ...any) error {
	return fmt.Errorf("invalid JSON at offset %d: "+format, append([]any{r.pos}, args...)...)
}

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
		b, ok := r.peek()
		if !ok {
			return r.errorf("unexpected end")
		}
		r.pos++
		switch b {
		case '}':
			return nil
		case ',':
		default:
			return r.errorf("expected ',' or '}'")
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

// キーは 4 つの固定の ASCII なので、エスケープは受け付けない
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

// strconv.ParseFloat が 0x・inf・_ なども受け付けるので、先に JSON の数値の文法を確かめる
func (r *reader) number(key string) (float64, error) {
	if bytes.HasPrefix(r.data[r.pos:], []byte("null")) {
		r.pos += len("null")
		if r.atValueEnd() {
			return 0, fmt.Errorf("%s must be a number, got null", key)
		}
		return 0, fmt.Errorf("%s must be a number", key)
	}
	start := r.pos
	mantissaEnd, ok := r.scanNumber()
	if !ok || !r.atValueEnd() {
		return 0, fmt.Errorf("%s must be a number", key)
	}
	v, err := strconv.ParseFloat(string(r.data[start:r.pos]), 64)
	// アンダーフローは ParseFloat でエラーにならず 0 になる
	if errors.Is(err, strconv.ErrRange) || (v == 0 && bytes.ContainsAny(r.data[start:mantissaEnd], "123456789")) {
		return 0, fmt.Errorf("%s is out of range", key)
	}
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", key)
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
