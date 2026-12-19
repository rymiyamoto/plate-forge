package params

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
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

func (r *reader) string() (string, error) {
	if b, ok := r.peek(); !ok || b != '"' {
		return "", r.errorf("expected a string")
	}
	r.pos++
	var out []byte
	for {
		b, ok := r.peek()
		if !ok {
			return "", r.errorf("unterminated string")
		}
		switch {
		case b == '"':
			r.pos++
			return string(out), nil
		case b < 0x20:
			return "", r.errorf("control character in string")
		case b == '\\':
			r.pos++
			e, ok := r.peek()
			if !ok {
				return "", r.errorf("unterminated string")
			}
			r.pos++
			switch e {
			case '"', '\\', '/':
				out = append(out, e)
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'u':
				c, err := r.hex4()
				if err != nil {
					return "", err
				}
				// サロゲートの組は 1 文字にし、組にならないものは encoding/json と同じく U+FFFD にする
				if utf16.IsSurrogate(c) {
					c2 := utf8.RuneError
					if r.pos+1 < len(r.data) && r.data[r.pos] == '\\' && r.data[r.pos+1] == 'u' {
						save := r.pos
						r.pos += 2
						lo, err := r.hex4()
						if err != nil {
							return "", err
						}
						if d := utf16.DecodeRune(c, lo); d != utf8.RuneError {
							c2 = d
						} else {
							r.pos = save
						}
					}
					c = c2
				}
				out = utf8.AppendRune(out, c)
			default:
				return "", r.errorf("invalid escape")
			}
		default:
			out = append(out, b)
			r.pos++
		}
	}
}

func (r *reader) hex4() (rune, error) {
	if r.pos+4 > len(r.data) {
		return 0, r.errorf("invalid \\u escape")
	}
	var c rune
	for _, h := range r.data[r.pos : r.pos+4] {
		switch {
		case '0' <= h && h <= '9':
			c = c<<4 | rune(h-'0')
		case 'a' <= h && h <= 'f':
			c = c<<4 | rune(h-'a'+10)
		case 'A' <= h && h <= 'F':
			c = c<<4 | rune(h-'A'+10)
		default:
			return 0, r.errorf("invalid \\u escape")
		}
	}
	r.pos += 4
	return c, nil
}

// number は JSON の数値の文法を確かめてから strconv.ParseFloat に渡す（ParseFloat は 0x・inf・_ なども受け付けるため）
func (r *reader) number(key string) (float64, error) {
	start := r.pos
	digits := func() int {
		n := 0
		for r.pos < len(r.data) && '0' <= r.data[r.pos] && r.data[r.pos] <= '9' {
			r.pos++
			n++
		}
		return n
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
	case start == r.pos && bytes.HasPrefix(r.data[r.pos:], []byte("null")):
		return 0, fmt.Errorf("%s must be a number, got null", key)
	default:
		return 0, fmt.Errorf("%s must be a number", key)
	}
	if b, ok := r.peek(); ok && b == '.' {
		r.pos++
		if digits() == 0 {
			return 0, r.errorf("invalid number")
		}
	}
	if b, ok := r.peek(); ok && (b == 'e' || b == 'E') {
		r.pos++
		if b, ok := r.peek(); ok && (b == '+' || b == '-') {
			r.pos++
		}
		if digits() == 0 {
			return 0, r.errorf("invalid number")
		}
	}
	v, err := strconv.ParseFloat(string(r.data[start:r.pos]), 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return v, nil
}
