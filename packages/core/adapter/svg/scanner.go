package svg

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const expectedNumber = "expected a number"

const spaces = " \t\n\r\f"

func isSpace(c byte) bool { return strings.IndexByte(spaces, c) >= 0 }

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func isLetter(c byte) bool { return ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') }

// 属性の値の中の数値の並び
type scanner struct {
	s   string
	pos int
}

func (c *scanner) errorf(msg string) error {
	const shown = 16
	found := "end of data"
	if c.pos < len(c.s) {
		found = strconv.Quote(c.s[c.pos:min(c.pos+shown, len(c.s))])
	}
	return fmt.Errorf("offset %d: %s, found %s", c.pos, msg, found)
}

func (c *scanner) atEnd() bool { return c.pos == len(c.s) }

func (c *scanner) skipSpace() {
	for !c.atEnd() && isSpace(c.s[c.pos]) {
		c.pos++
	}
}

func (c *scanner) skipByte(b byte) bool {
	if !c.atEnd() && c.s[c.pos] == b {
		c.pos++
		return true
	}
	return false
}

// 空白と、あれば 1 つのコンマ。コンマがあったかを返す
func (c *scanner) skipSeparator() bool {
	c.skipSpace()
	comma := c.skipByte(',')
	c.skipSpace()
	return comma
}

func (c *scanner) digits() int {
	start := c.pos
	for !c.atEnd() && isDigit(c.s[c.pos]) {
		c.pos++
	}
	return c.pos - start
}

func (c *scanner) atNumber() bool {
	return !c.atEnd() && (isDigit(c.s[c.pos]) || strings.IndexByte("+-.", c.s[c.pos]) >= 0)
}

// [strconv.ParseFloat] が inf や 0x なども受け付けるので、先に数値の文法で切り出す
func (c *scanner) number() (float64, error) {
	start := c.pos
	if !c.skipByte('+') {
		c.skipByte('-')
	}
	n := c.digits()
	if c.skipByte('.') {
		n += c.digits()
	}
	if n == 0 {
		c.pos = start
		return 0, c.errorf(expectedNumber)
	}
	c.exponent()
	v, err := strconv.ParseFloat(c.s[start:c.pos], 64)
	if err != nil || math.Abs(v) > maxCoord {
		c.pos = start
		return 0, c.errorf("number out of range")
	}
	return v, nil
}

// 1em のように後ろが数字でなければ、e は単位なので読まない
func (c *scanner) exponent() {
	start := c.pos
	if !c.skipByte('e') && !c.skipByte('E') {
		return
	}
	if !c.skipByte('+') {
		c.skipByte('-')
	}
	if c.digits() == 0 {
		c.pos = start
	}
}

// 次の数値があれば、区切りを飛ばして真を返す
func (c *scanner) more() (bool, error) {
	comma := c.skipSeparator()
	if c.atNumber() {
		return true, nil
	}
	if comma {
		return false, c.errorf(expectedNumber)
	}
	return false, nil
}

// 終わりか、数値でないものの手前まで
func (c *scanner) numbers(limit int) ([]float64, error) {
	var out []float64
	c.skipSpace()
	for more := c.atNumber(); more; {
		if len(out) == limit {
			return nil, c.errorf("too many numbers")
		}
		v, err := c.number()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if more, err = c.more(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
