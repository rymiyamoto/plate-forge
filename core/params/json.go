package params

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
)

// reader は RFC 8259 の JSON のうち、数値だけを値に持つオブジェクトを読む
type reader struct {
	data []byte
	pos  int
}

func (r *reader) errorf(format string, args ...any) error {
	return fmt.Errorf("invalid JSON at offset %d: "+format, append([]any{r.pos}, args...)...)
}

func (r *reader) skipSpace() {
	for r.pos < len(r.data) {
		switch r.data[r.pos] {
		case ' ', '\t', '\n', '\r':
			r.pos++
		default:
			return
		}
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

// object は最上位のオブジェクトを読み、キーごとに value を呼ぶ。value はキーの後ろの値を読み進める。
// 同じキーが 2 度出たらエラーにする。オブジェクトの後ろは空白しか許さない
func (r *reader) object(value func(key string) error) error {
	r.skipSpace()
	if b, ok := r.peek(); !ok || b != '{' {
		return errors.New("params must be a JSON object")
	}
	r.pos++
	seen := map[string]bool{}
	r.skipSpace()
	if b, ok := r.peek(); ok && b == '}' {
		r.pos++
	} else {
		for {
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
				return fmt.Errorf("duplicate key %q", key)
			}
			seen[key] = true
			if err := value(key); err != nil {
				return err
			}
			r.skipSpace()
			b, ok := r.peek()
			if !ok {
				return r.errorf("unexpected end")
			}
			r.pos++
			if b == '}' {
				break
			}
			if b != ',' {
				return r.errorf("expected ',' or '}'")
			}
		}
	}
	r.skipSpace()
	if r.pos != len(r.data) {
		return errors.New("unexpected data after the JSON object")
	}
	return nil
}

// string はキーを読む。キーは 4 つの固定の ASCII なので、エスケープは受け付けない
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
		case b < 0x20:
			return "", r.errorf("control character in string")
		}
		r.pos++
	}
}

// number は JSON の数値の文法を確かめてから strconv.ParseFloat に渡す（ParseFloat は 0x・inf・_ なども受け付けるため）。
// 値の後ろ（空白を除く）が , か } か終わりでなければ、数値の書き方の誤りとして同じ文言にする
func (r *reader) number(key string) (float64, error) {
	notNumber := fmt.Errorf("%s must be a number", key)
	start := r.pos
	digits := func() int {
		n := 0
		for r.pos < len(r.data) && '0' <= r.data[r.pos] && r.data[r.pos] <= '9' {
			r.pos++
			n++
		}
		return n
	}
	ends := func() bool {
		i := r.pos
		for i < len(r.data) && (r.data[i] == ' ' || r.data[i] == '\t' || r.data[i] == '\n' || r.data[i] == '\r') {
			i++
		}
		return i == len(r.data) || r.data[i] == ',' || r.data[i] == '}'
	}
	if bytes.HasPrefix(r.data[r.pos:], []byte("null")) {
		r.pos += 4
		if ends() {
			return 0, fmt.Errorf("%s must be a number, got null", key)
		}
		return 0, notNumber
	}
	if b, ok := r.peek(); ok && b == '-' {
		r.pos++
	}
	b, ok := r.peek()
	switch {
	case ok && b == '0':
		r.pos++
	case ok && '1' <= b && b <= '9':
		digits()
	default:
		return 0, notNumber
	}
	if b, ok := r.peek(); ok && b == '.' {
		r.pos++
		if digits() == 0 {
			return 0, notNumber
		}
	}
	if b, ok := r.peek(); ok && (b == 'e' || b == 'E') {
		r.pos++
		if b, ok := r.peek(); ok && (b == '+' || b == '-') {
			r.pos++
		}
		if digits() == 0 {
			return 0, notNumber
		}
	}
	if !ends() {
		return 0, notNumber
	}
	v, err := strconv.ParseFloat(string(r.data[start:r.pos]), 64)
	if errors.Is(err, strconv.ErrRange) {
		return 0, fmt.Errorf("%s is out of range", key)
	}
	if err != nil {
		return 0, notNumber
	}
	return v, nil
}
