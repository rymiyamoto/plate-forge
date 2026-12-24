package svg

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// 段ごとに見た目と変換を持つので、開くだけのタグの並びでメモリを使い切らせない。書き出しの入れ子は深くても数十段
	maxDepth = 256
	// 同じ名前の属性を総当たりで探すので、数を抑える
	maxAttributes = 128
)

var errNotReported = errors.New("not reported")

const commentStart = "<!--"

type attribute struct {
	name, value string
	// DOCTYPE で決めた実体の参照が、展開されずに残っている
	unresolved bool
}

type event int

const (
	eventEOF event = iota
	eventStart
	eventEnd
)

// encoding/xml は TinyGo の WASM を約 0.1 MB 増やす（0.42.0。これは 0.03 MB）ので、タグと属性だけを読む。
// 文字コードは見ない。タグや座標は ASCII で、Shift_JIS などでも 2 バイト目に < & " ' は現れない
type xmlReader struct {
	s    string
	pos  int
	open []string
	// 最上位の要素を読んだか
	rooted bool
	// <a/> を読んだ後で、次に終わりを返す
	pendingEnd bool

	// 直前の eventStart のもの。次を読むと書き換わる
	tagPos int
	name   string
	attrs  []attribute
	// 読んでいる属性の値に、展開しない参照があった
	unresolved bool
	// 直前の next が読み飛ばした、要素の中身の文字に、展開しない参照があった
	entityText bool
	// エラーを報告しない。行番号は先頭から数えるので、何度も起きると時間がかかる
	quiet bool
}

func (r *xmlReader) errorAt(pos int, msg string) error {
	if r.quiet {
		return errNotReported
	}
	return fmt.Errorf("line %d: %s", 1+strings.Count(r.s[:pos], "\n"), msg)
}

func (r *xmlReader) next() (event, error) {
	r.entityText = false
	if r.pendingEnd {
		r.pendingEnd = false
		r.open = r.open[:len(r.open)-1]
		return eventEnd, nil
	}
	for {
		if err := r.skipText(); err != nil {
			return eventEOF, err
		}
		rest := r.s[r.pos:]
		switch {
		case rest == "":
			return eventEOF, r.checkEnd()
		case strings.HasPrefix(rest, "</"):
			return eventEnd, r.endTag()
		case strings.HasPrefix(rest, "<!"), strings.HasPrefix(rest, "<?"):
			if err := r.skipMarkup(rest); err != nil {
				return eventEOF, err
			}
		default:
			return eventStart, r.startTag()
		}
	}
}

func (r *xmlReader) checkEnd() error {
	if len(r.open) > 0 {
		return r.errorAt(r.pos, fmt.Sprintf("<%.32s> is not closed", r.open[len(r.open)-1]))
	}
	if !r.rooted {
		return r.errorAt(r.pos, "not an SVG: no element found")
	}
	return nil
}

func (r *xmlReader) skipText() error {
	start := r.pos
	if i := strings.IndexByte(r.s[start:], '<'); i >= 0 {
		r.pos += i
	} else {
		r.pos = len(r.s)
	}
	if len(r.open) == 0 && strings.Trim(r.s[start:r.pos], spaces) != "" {
		return r.errorAt(start, "not an SVG: text outside the root element")
	}
	r.entityText = r.entityText || hasEntity(r.s[start:r.pos])
	return nil
}

func hasEntity(text string) bool {
	_, rest, found := strings.Cut(text, "&")
	for found {
		n := xmlReader{s: rest}
		name := n.readName()
		if _, known := predefined(name); !known && name != "" && n.skipByte(';') {
			return true
		}
		_, rest, found = strings.Cut(rest, "&")
	}
	return false
}

func (r *xmlReader) skipMarkup(rest string) error {
	switch {
	case strings.HasPrefix(rest, commentStart):
		return r.skipPast(commentStart, "-->")
	case strings.HasPrefix(rest, "<?"):
		return r.skipPast("<?", "?>")
	case strings.HasPrefix(rest, "<![CDATA[") && len(r.open) > 0:
		return r.skipPast("<![CDATA[", "]]>")
	case strings.HasPrefix(rest, "<!DOCTYPE") && !r.rooted:
		return r.skipDoctype()
	default:
		return r.errorAt(r.pos, "unexpected <!")
	}
}

func (r *xmlReader) skipPast(opening, closing string) error {
	start := r.pos + len(opening)
	i := strings.Index(r.s[start:], closing)
	if i < 0 {
		return r.errorAt(r.pos, opening+" is not closed")
	}
	r.pos = start + i + len(closing)
	return nil
}

// 内部サブセット（[ ] の中）の実体は、膨らむ入力を避けるため展開せずに読み飛ばす
func (r *xmlReader) skipDoctype() error {
	start := r.pos
	subset := false
	r.pos += len("<!DOCTYPE")
	for r.pos < len(r.s) {
		c := r.s[r.pos]
		if c == '>' && !subset {
			r.pos++
			return nil
		}
		if err := r.skipInDoctype(c); err != nil {
			return err
		}
		subset = c == '[' || (subset && c != ']')
	}
	return r.errorAt(start, "<!DOCTYPE is not closed")
}

func (r *xmlReader) skipInDoctype(c byte) error {
	rest := r.s[r.pos:]
	switch {
	case c == '"' || c == '\'':
		return r.skipPast(string(c), string(c))
	case strings.HasPrefix(rest, commentStart), strings.HasPrefix(rest, "<?"):
		return r.skipMarkup(rest)
	default:
		r.pos++
		return nil
	}
}

func (r *xmlReader) endTag() error {
	start := r.pos
	r.pos += len("</")
	name := r.readName()
	r.skipSpace()
	if name == "" || !r.skipByte('>') {
		return r.errorAt(start, "malformed end tag")
	}
	if len(r.open) == 0 || r.open[len(r.open)-1] != name {
		return r.errorAt(start, fmt.Sprintf("unexpected </%.32s>", name))
	}
	r.open = r.open[:len(r.open)-1]
	return nil
}

func (r *xmlReader) startTag() error {
	r.tagPos = r.pos
	r.pos++
	r.name = r.readName()
	if r.name == "" {
		return r.errorAt(r.tagPos, "malformed tag")
	}
	if r.rooted && len(r.open) == 0 {
		return r.errorAt(r.tagPos, "more than one root element")
	}
	if len(r.open) == maxDepth {
		return r.errorAt(r.tagPos, fmt.Sprintf("elements are nested more than %d deep", maxDepth))
	}
	r.rooted = true
	r.open = append(r.open, r.name)
	return r.attributes()
}

// > か /> まで
func (r *xmlReader) attributes() error {
	r.attrs = r.attrs[:0]
	for {
		spaced := r.skipSpace()
		if r.skipByte('>') {
			return nil
		}
		if strings.HasPrefix(r.s[r.pos:], "/>") {
			r.pos += len("/>")
			r.pendingEnd = true
			return nil
		}
		if !spaced {
			return r.tagError("malformed tag")
		}
		if err := r.attribute(); err != nil {
			return err
		}
	}
}

func (r *xmlReader) tagError(msg string) error {
	return r.errorAt(r.tagPos, fmt.Sprintf("<%.32s>: %s", r.name, msg))
}

func (r *xmlReader) attribute() error {
	name := r.readName()
	r.skipSpace()
	if name == "" || !r.skipByte('=') {
		return r.tagError("malformed attribute")
	}
	r.skipSpace()
	raw, ok := r.quoted()
	if !ok {
		return r.tagError(fmt.Sprintf("malformed value of %.32s", name))
	}
	r.unresolved = false
	value, ok := r.unescape(raw)
	if !ok {
		return r.tagError(fmt.Sprintf("malformed & reference in %.32s", name))
	}
	if _, dup := findAttribute(r.attrs, name); dup {
		return r.tagError(fmt.Sprintf("duplicate attribute %.32s", name))
	}
	if len(r.attrs) == maxAttributes {
		return r.tagError(fmt.Sprintf("more than %d attributes", maxAttributes))
	}
	r.attrs = append(r.attrs, attribute{name: name, value: value, unresolved: r.unresolved})
	return nil
}

func findAttribute(attrs []attribute, name string) (string, bool) {
	for _, a := range attrs {
		if a.name == name {
			return a.value, true
		}
	}
	return "", false
}

func (r *xmlReader) quoted() (string, bool) {
	if r.pos == len(r.s) || (r.s[r.pos] != '"' && r.s[r.pos] != '\'') {
		return "", false
	}
	start := r.pos + 1
	n := strings.IndexByte(r.s[start:], r.s[r.pos])
	if n < 0 {
		return "", false
	}
	r.pos = start + n + 1
	raw := r.s[start : start+n]
	return raw, !strings.Contains(raw, "<")
}

func (r *xmlReader) skipSpace() bool {
	start := r.pos
	for r.pos < len(r.s) && isSpace(r.s[r.pos]) {
		r.pos++
	}
	return r.pos > start
}

func (r *xmlReader) skipByte(c byte) bool {
	if r.pos < len(r.s) && r.s[r.pos] == c {
		r.pos++
		return true
	}
	return false
}

func (r *xmlReader) readName() string {
	start := r.pos
	for r.pos < len(r.s) && isNameByte(r.s[r.pos], r.pos == start) {
		r.pos++
	}
	return r.s[start:r.pos]
}

func isNameByte(c byte, first bool) bool {
	if isLetter(c) || c == '_' || c == ':' || c >= utf8.RuneSelf {
		return true
	}
	return !first && (isDigit(c) || c == '-' || c == '.')
}

func (r *xmlReader) unescape(raw string) (string, bool) {
	if !strings.Contains(raw, "&") {
		return raw, true
	}
	var out []byte
	for {
		before, rest, found := strings.Cut(raw, "&")
		out = append(out, before...)
		if !found {
			return string(out), true
		}
		name, after, closed := strings.Cut(rest, ";")
		if !closed {
			return "", false
		}
		text, ok := r.reference(name)
		if !ok {
			return "", false
		}
		out = append(out, text...)
		raw = after
	}
}

// DOCTYPE で決めた実体は展開しないので、参照のまま残す（Illustrator の xmlns="&ns_svg;" など）
func (r *xmlReader) reference(name string) (string, bool) {
	if digits, ok := strings.CutPrefix(name, "#"); ok {
		return characterReference(digits)
	}
	if text, ok := predefined(name); ok {
		return text, true
	}
	r.unresolved = true
	n := xmlReader{s: name}
	return "&" + name + ";", name != "" && n.readName() == name
}

func predefined(name string) (string, bool) {
	switch name {
	case "amp":
		return "&", true
	case "lt":
		return "<", true
	case "gt":
		return ">", true
	case "quot":
		return `"`, true
	case "apos":
		return "'", true
	default:
		return "", false
	}
}

func characterReference(digits string) (string, bool) {
	const (
		decimal = 10
		hex     = 16
		bits    = 31 // rune に収まる
	)
	base := decimal
	if h, ok := strings.CutPrefix(digits, "x"); ok {
		digits, base = h, hex
	}
	n, err := strconv.ParseUint(digits, base, bits)
	if err != nil || n == 0 || n > utf8.MaxRune || !utf8.ValidRune(rune(n)) {
		return "", false
	}
	return string(rune(n)), true
}
