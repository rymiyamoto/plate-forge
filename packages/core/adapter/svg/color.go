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
	colorWhite   = "#ffffff"
)

const (
	// 見た目は子に引き継がれて図形ごとに比べるので、長い値で比べる手間を膨らませない
	maxColorBytes = 128
	maxIDBytes    = maxColorBytes
)

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c - 'A' + 'a'
		}
	}
	return string(b)
}

// 同じ色かを文字列で比べられる形にする。16 進・rgb()・CSS 2 の 17 色と白に近い色の名前は #rrggbb に、
// 透明は none に、グラデーションなどの参照は url か url#参照先 になる。ほかの色は書き方が同じときだけ同じになる。
// 不透明度のある書き方では、splitPaint で分ける値を後ろに付ける
func normalizePaint(v string) (string, bool) {
	const reference = "url("
	if len(v) >= len(reference) && lower(v[:len(reference)]) == reference {
		return paintURL + referenceID(v[len(reference):]), true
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

// url( の後ろから # で始まる参照先を取り出す。ファイルの中のものでなければ空
func referenceID(v string) string {
	id, _, _ := strings.Cut(v, ")")
	id = strings.Trim(id, spaces+`"'`)
	// alphaMark は不透明度との区切りに使っている
	if !strings.HasPrefix(id, "#") || len(id) > maxIDBytes || strings.Contains(id, alphaMark) {
		return ""
	}
	return id
}

func normalizeColor(v string) (string, bool) {
	c, ok := normalizePaint(v)
	return c, ok && !strings.HasPrefix(c, paintURL) && c != paintCurrent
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
		// 白とみなす明るさの名前。ほかの名前と違い、色の値が要る
		{"snow", "#fffafa"},
		{"ghostwhite", "#f8f8ff"},
		{"whitesmoke", "#f5f5f5"},
		{"mintcream", "#f5fffa"},
		{"ivory", "#fffff0"},
		{"floralwhite", "#fffaf0"},
		{"lavenderblush", "#fff0f5"},
		{"honeydew", "#f0fff0"},
		{"azure", "#f0ffff"},
		{"aliceblue", "#f0f8ff"},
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
	case len(hex) == alpha:
		return withAlpha("#"+hex[:full], lowestHex(hex[full:])), true
	case len(hex) == full:
		return "#" + hex, true
	default:
		return "", false
	}
}

const (
	colorFunction = "color"
	colorChannels = 3
	maxChannel    = 255
)

func functionColor(name, args string) (string, bool) {
	parts, alpha := splitAlpha(name, args)
	v, ok := parseScalar(alpha)
	if !ok {
		return "", false
	}
	color := name + "(" + strings.Join(parts, " ") + ")"
	if v.value > 0 && (name == "rgb" || name == "rgba") {
		color, ok = rgbColor(parts)
	}
	return withAlpha(color, v.value), ok
}

const alphaMark = "/"

func withAlpha(color string, alpha float64) string {
	if alpha <= 0 {
		return paintNone
	}
	return color + alphaMark + formatOpacity(alpha)
}

func splitPaint(paint string) (string, float64) {
	color, alpha, found := strings.Cut(paint, alphaMark)
	if !found {
		return color, 1
	}
	return color, parseOpacity(alpha)
}

// 不透明度は / の後ろか、rgba(0, 0, 0, 0.5) のような 4 つ目。なければ 1
func splitAlpha(name, args string) ([]string, string) {
	colors, alpha, slashed := strings.Cut(args, "/")
	parts := strings.FieldsFunc(colors, func(r rune) bool { return r == ',' || strings.ContainsRune(spaces, r) })
	switch {
	case slashed:
		return parts, alpha
	// color() の 1 つ目は色空間の名前
	case len(parts) == colorChannels+1 && name != colorFunction:
		return parts[:colorChannels], parts[colorChannels]
	default:
		return parts, "1"
	}
}

func rgbColor(parts []string) (string, bool) {
	const digits = "0123456789abcdef"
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
			s.value *= maxChannel
		}
		n := int(math.Round(min(max(s.value, 0), maxChannel)))
		out = append(out, digits[n/len(digits)], digits[n%len(digits)])
	}
	return string(out), true
}

// 土台のままにする白か。色が付くほど小さくなる、RGB の最小の成分で見る。背景によくある #f5f5f5〜#fefefe は含め、
// 図形に使う薄い灰色（#e5e5e5 や、Figma の既定の #d9d9d9 など）は含めない
func white(color string) bool {
	const darkest = 240
	low, ok := lowestChannel(color)
	return ok && math.Round(low*maxChannel) >= darkest
}

// color は normalizePaint が返したもの。結果は 0〜1 で、RGB に直せない書き方なら偽
func lowestChannel(color string) (float64, bool) {
	if hex, ok := strings.CutPrefix(color, "#"); ok {
		return lowestHex(hex), true
	}
	name, args, _ := strings.Cut(strings.TrimSuffix(color, ")"), "(")
	parts := strings.Fields(args)
	if name == colorFunction && len(parts) > 0 {
		name, parts = parts[0], parts[1:]
	}
	if len(parts) != colorChannels {
		return 0, false
	}
	switch name {
	// Figma は fill に、sRGB の色のあとへ同じ色の display-p3 を並べて書く。白の近くでは値がほとんど変わらない
	case "srgb", "display-p3":
		return lowestScalar(parts)
	case "hsl", "hsla":
		return lowestHSL(parts[1], parts[2])
	default:
		return 0, false
	}
}

func lowestHex(hex string) float64 {
	const (
		digits = len("ff")
		base   = 16
		bits   = 8
	)
	low := uint64(maxChannel)
	for i := 0; i < len(hex); i += digits {
		v, _ := strconv.ParseUint(hex[i:i+digits], base, bits)
		low = min(low, v)
	}
	return float64(low) / maxChannel
}

func lowestScalar(parts []string) (float64, bool) {
	low := 1.0
	for _, p := range parts {
		s, ok := parseScalar(p)
		if !ok {
			return 0, false
		}
		low = min(low, s.value)
	}
	return low, true
}

func lowestHSL(saturation, lightness string) (float64, bool) {
	s, okS := parsePercent(saturation)
	l, okL := parsePercent(lightness)
	return l - s*min(l, 1-l), okS && okL
}

// % は省ける。CSS の決まりどおり、範囲の外は 0〜100% に丸める
func parsePercent(v string) (float64, bool) {
	const hundred = 100
	s, ok := parseScalar(v)
	if !s.percent {
		s.value /= hundred
	}
	return clampUnit(s.value), ok
}

func clampUnit(v float64) float64 { return min(max(v, 0), 1) }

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
