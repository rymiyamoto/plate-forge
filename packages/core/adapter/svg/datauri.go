package svg

import (
	"math"
	"strconv"
	"strings"
)

// base64 で埋め込んだデータだけを読む。ほかの URL は取りに行かない。読めなければ nil
func dataURI(uri string) []byte {
	const scheme = "data:"
	if len(uri) < len(scheme) || lower(uri[:len(scheme)]) != scheme {
		return nil
	}
	// 形式の名前は間違っていることもあるので、中身の先頭で見分ける
	kind, body, _ := strings.Cut(uri, ",")
	if !strings.HasSuffix(lower(strings.Trim(kind, spaces)), ";base64") {
		return nil
	}
	return decodeBase64(body)
}

// 書き出すツールによっては途中で改行するので、空白は捨てる。encoding/base64 は空白を捨てられず、
// 先に捨てるとコピーがもう 1 つ要る
func decodeBase64(body string) []byte {
	const (
		digitBits = 6
		byteBits  = 8
	)
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var table [1 << byteBits]byte // 0 は使わない文字
	for i := range len(alphabet) {
		table[alphabet[i]] = byte(i + 1)
	}
	out := make([]byte, 0, len(body))
	// bits の上には、書き終えた桁も残る
	var bits, count int
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c == '%' {
			c = percent(body[i+1:])
			i += len("ff")
		}
		if isSpace(c) {
			continue
		}
		// 終わりの = は省けることになっているので、数は見ない
		if c == '=' && strings.Trim(body[i:], spaces+"=%3Dd") == "" {
			return out
		}
		if table[c] == 0 {
			return nil
		}
		bits = bits<<digitBits | int(table[c]-1)
		if count += digitBits; count >= byteBits {
			count -= byteBits
			out = append(out, byte(bits>>count&math.MaxUint8))
		}
	}
	return out
}

// % の後ろの 2 桁が表す文字。正しくなければ、使わない文字の 0
func percent(rest string) byte {
	const (
		digits = len("ff")
		base   = 16
		bits   = 8
	)
	if len(rest) < digits {
		return 0
	}
	v, _ := strconv.ParseUint(rest[:digits], base, bits)
	return byte(v)
}
