package svg

import (
	"math"
	"strconv"
	"strings"
)

// base64 で埋め込んだデータだけを読む。ほかの URL は取りに行かない
func dataURI(uri string) ([]byte, bool) {
	const scheme = "data:"
	if len(uri) < len(scheme) || lower(uri[:len(scheme)]) != scheme {
		return nil, false
	}
	// 形式の名前は間違っていることもあるので、中身の先頭で見分ける
	kind, body, _ := strings.Cut(uri, ",")
	if !strings.HasSuffix(lower(strings.Trim(kind, spaces)), ";base64") {
		return nil, false
	}
	return decodeBase64(body)
}

// 書き出す道具によっては途中で改行するので、空白は捨てる。encoding/base64 は空白を捨てられず、
// 先に捨てると写しがもう 1 つ要る
func decodeBase64(body string) ([]byte, bool) {
	const (
		digitBits = 6
		byteBits  = 8
	)
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var table [1 << byteBits]byte // 0 は使わない文字
	for i := range len(alphabet) {
		table[alphabet[i]] = byte(i + 1)
	}
	out := make([]byte, 0, len(body)/4*3+3) //nolint:mnd // 4 文字で 3 バイト
	bits, count := 0, 0
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c == '%' {
			if c = percent(body[i+1:]); c == 0 {
				return nil, false
			}
			i += len("ff")
		}
		if isSpace(c) {
			continue
		}
		// 終わりの = は省けることになっているので、数は見ない
		if c == '=' {
			return out, strings.Trim(body[i:], spaces+"=%3Dd") == ""
		}
		if table[c] == 0 {
			return nil, false
		}
		bits = bits<<digitBits | int(table[c]-1)
		if count += digitBits; count >= byteBits {
			count -= byteBits
			out = append(out, byte(bits>>count&math.MaxUint8))
			bits &= 1<<count - 1
		}
	}
	return out, true
}

// % の後ろの 2 桁が表す文字。正しくなければ 0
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
