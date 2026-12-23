package svg

import (
	"math"
	"strconv"
	"strings"
)

const (
	paintNone    = "none"
	paintURL     = "url"
	paintCurrent = "currentcolor"
	colorBlack   = "#000000"
)

// 見た目は子に引き継がれて図形ごとに比べるので、長い値で比べる手間を膨らませない
const maxColorBytes = 128

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c - 'A' + 'a'
		}
	}
	return string(b)
}

// 同じ色かを文字列で比べられる形にする。16 進・rgb()・CSS 2 の 17 色の名前は #rrggbb に、
// 透明は none に、グラデーションなどの参照は url になる。ほかの色は書き方が同じときだけ同じになる
func normalizePaint(v string) (string, bool) {
	const reference = "url("
	if len(v) >= len(reference) && lower(v[:len(reference)]) == reference {
		return paintURL, true
	}
	if v == "" || len(v) > maxColorBytes {
		return "", false
	}
	v = lower(v)
	if v[0] == '#' {
		// SVG 1.1 では後ろに icc-color(...) が付くことがある
		hex, _, _ := strings.Cut(v[1:], " ")
		return hexColor(hex)
	}
	if name, rest, ok := strings.Cut(v, "("); ok {
		args, closed := strings.CutSuffix(rest, ")")
		if !closed {
			return "", false
		}
		return functionColor(name, args)
	}
	return namedColor(v)
}

func normalizeColor(v string) (string, bool) {
	c, ok := normalizePaint(v)
	return c, ok && c != paintURL && c != paintCurrent
}

func namedColor(v string) (string, bool) {
	for _, c := range [...]struct{ name, hex string }{
		{"transparent", paintNone},
		{"black", colorBlack},
		{"silver", "#c0c0c0"},
		{"gray", "#808080"},
		{"grey", "#808080"},
		{"white", "#ffffff"},
		{"maroon", "#800000"},
		{"red", "#ff0000"},
		{"purple", "#800080"},
		{"fuchsia", "#ff00ff"},
		{"green", "#008000"},
		{"lime", "#00ff00"},
		{"olive", "#808000"},
		{"yellow", "#ffff00"},
		{"navy", "#000080"},
		{"blue", "#0000ff"},
		{"teal", "#008080"},
		{"aqua", "#00ffff"},
		{"orange", "#ffa500"},
	} {
		if c.name == v {
			return c.hex, true
		}
	}
	for i := range len(v) {
		if !isLetter(v[i]) && v[i] != '-' {
			return "", false
		}
	}
	return v, true
}

func hexColor(hex string) (string, bool) {
	const (
		rgb   = len("rgb")
		rgba  = len("rgba")
		full  = len("rrggbb")
		alpha = len("rrggbbaa")
		base  = 16
		bits  = 32
	)
	if _, err := strconv.ParseUint(hex, base, bits); err != nil {
		return "", false
	}
	if len(hex) == rgb || len(hex) == rgba {
		double := make([]byte, 0, alpha)
		for i := range len(hex) {
			double = append(double, hex[i], hex[i])
		}
		hex = string(double)
	}
	switch {
	case len(hex) == alpha && hex[full:] == "00":
		return paintNone, true
	case len(hex) == full, len(hex) == alpha:
		return "#" + hex[:full], true
	default:
		return "", false
	}
}

const colorChannels = 3

func functionColor(name, args string) (string, bool) {
	parts, alpha := splitAlpha(name, args)
	v, ok := parseScalar(alpha)
	if !ok {
		return "", false
	}
	if v.value <= 0 {
		return paintNone, true
	}
	if name == "rgb" || name == "rgba" {
		return rgbColor(parts)
	}
	return name + "(" + strings.Join(parts, " ") + ")", true
}

// 不透明度は / の後ろか、rgba(0, 0, 0, 0.5) のような 4 つ目。なければ 1
func splitAlpha(name, args string) ([]string, string) {
	colors, alpha, slashed := strings.Cut(args, "/")
	parts := strings.FieldsFunc(colors, func(r rune) bool { return r == ',' || strings.ContainsRune(spaces, r) })
	switch {
	case slashed:
		return parts, alpha
	// color() の 1 つ目は色空間の名前
	case len(parts) == colorChannels+1 && name != "color":
		return parts[:colorChannels], parts[colorChannels]
	default:
		return parts, "1"
	}
}

func rgbColor(parts []string) (string, bool) {
	const (
		most   = 255
		digits = "0123456789abcdef"
	)
	if len(parts) != colorChannels {
		return "", false
	}
	out := []byte{'#'}
	for _, p := range parts {
		s, ok := parseScalar(p)
		if !ok {
			return "", false
		}
		if s.percent {
			s.value *= most
		}
		n := int(math.Round(min(max(s.value, 0), most)))
		out = append(out, digits[n/len(digits)], digits[n%len(digits)])
	}
	return string(out), true
}

// 100% は 1 にする
type scalar struct {
	value   float64
	percent bool
}

func parseScalar(s string) (scalar, bool) {
	const hundred = 100
	c := scanner{s: strings.Trim(s, spaces)}
	v, err := c.number()
	if err != nil {
		return scalar{}, false
	}
	percent := c.skipByte('%')
	if percent {
		v /= hundred
	}
	return scalar{value: v, percent: percent}, c.atEnd()
}
