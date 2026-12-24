package svg

import (
	"slices"
	"strconv"
	"strings"
)

// 要素と属性の両方の名前
const styleName = "style"

type property int

const (
	propFill property = iota
	propFillOpacity
	propFillRule
	propColor
	propStroke
	propStrokeOpacity
	propStrokeWidth
	propVisibility
	// ここから下は子に引き継がない
	propDisplay
	propOpacity
	propClipPath
	propMask
	propCount
)

const (
	valueZero    = "0"
	valueNonZero = "1"
	valueVisible = "visible"
	valueHidden  = "hidden"
	valueInline  = "inline"
	ruleNonZero  = "nonzero"
	ruleEvenOdd  = "evenodd"
)

type propertyRule struct {
	name    string
	initial string
	// 比べるのに要る分だけに縮める。正しくない値は偽で、書かれていないのと同じに扱う
	normalize func(string) (string, bool)
}

func propertyRules() [propCount]propertyRule {
	return [propCount]propertyRule{
		propFill:          {"fill", colorBlack, normalizePaint},
		propFillOpacity:   {"fill-opacity", valueNonZero, normalizeOpacity},
		propFillRule:      {"fill-rule", ruleNonZero, normalizeFillRule},
		propColor:         {"color", colorBlack, normalizeColor},
		propStroke:        {"stroke", paintNone, normalizePaint},
		propStrokeOpacity: {"stroke-opacity", valueNonZero, normalizeOpacity},
		propStrokeWidth:   {"stroke-width", valueNonZero, normalizeWidth},
		propVisibility:    {"visibility", valueVisible, normalizeVisibility},
		propDisplay:       {"display", valueInline, normalizeDisplay},
		propOpacity:       {"opacity", valueNonZero, normalizeOpacity},
		propClipPath:      {"clip-path", paintNone, normalizeReference},
		propMask:          {"mask", paintNone, normalizeReference},
	}
}

func zeroOrNot(v float64) string {
	if v <= 0 {
		return valueZero
	}
	return valueNonZero
}

func normalizeOpacity(v string) (string, bool) {
	s, ok := parseScalar(v)
	return formatOpacity(s.value), ok
}

func formatOpacity(v float64) string {
	const bits = 64
	return strconv.FormatFloat(clampUnit(v), 'g', -1, bits)
}

// v は formatOpacity が返したもの
func parseOpacity(v string) float64 {
	const bits = 64
	f, _ := strconv.ParseFloat(v, bits)
	return f
}

func normalizeWidth(v string) (string, bool) {
	c := scanner{s: v}
	f, err := c.number()
	return zeroOrNot(f), err == nil
}

func normalizeFillRule(v string) (string, bool) {
	v = lower(v)
	return v, v == ruleNonZero || v == ruleEvenOdd
}

func normalizeVisibility(v string) (string, bool) {
	v = lower(v)
	if v == "collapse" {
		v = valueHidden
	}
	return v, v == valueVisible || v == valueHidden
}

func normalizeDisplay(v string) (string, bool) {
	if lower(v) == paintNone {
		return paintNone, true
	}
	return valueInline, v != ""
}

func normalizeReference(v string) (string, bool) {
	if lower(v) == paintNone {
		return paintNone, true
	}
	return paintURL, v != ""
}

// 整えた後の値
type style [propCount]string

func initialStyle(rules *[propCount]propertyRule) style {
	var s style
	for i, r := range rules {
		s[i] = r.initial
	}
	return s
}

func (s *style) child(rules *[propCount]propertyRule, attrs []attribute) style {
	inherited := *s
	for p := propDisplay; p < propCount; p++ {
		inherited[p] = rules[p].initial
	}
	out := inherited
	apply := func(name, value string) {
		for i, r := range rules {
			if r.name == name {
				out.set(property(i), r, inherited[i], strings.Trim(value, spaces))
				return
			}
		}
	}
	for _, a := range attrs {
		apply(a.name, a.value)
	}
	// style 属性は、書かれた順によらず個別の属性に勝つ
	if css, ok := findAttribute(attrs, styleName); ok {
		eachDeclaration(css, apply)
	}
	return out
}

// 実体で書かれた見た目は読めず、書かれていないのと同じになる
func unresolvedStyle(rules *[propCount]propertyRule, attrs []attribute) bool {
	return slices.ContainsFunc(attrs, func(a attribute) bool {
		return a.unresolved && (a.name == styleName ||
			slices.ContainsFunc(rules[:], func(r propertyRule) bool { return r.name == a.name }))
	})
}

func (s *style) set(p property, r propertyRule, inherited, value string) {
	switch lower(value) {
	case "inherit", "unset", "revert", "revert-layer":
		s[p] = inherited
	case "initial":
		s[p] = r.initial
	default:
		if v, ok := r.normalize(value); ok {
			s[p] = v
		}
	}
}

// 不透明度は、塗りの色と fill-opacity を合わせたもの
func (s *style) fill() (string, float64) {
	return s.visibleColor(propFill, propFillOpacity)
}

// 見えなければ none
func (s *style) strokeColor() string {
	if s[propStrokeWidth] == valueZero {
		return paintNone
	}
	color, _ := s.visibleColor(propStroke, propStrokeOpacity)
	return color
}

func (s *style) visibleColor(paint, opacity property) (string, float64) {
	if s[opacity] == valueZero || s[propVisibility] == valueHidden {
		return paintNone, 0
	}
	v := s[paint]
	if v == paintCurrent {
		v = s[propColor]
	}
	color, alpha := splitPaint(v)
	return color, alpha * parseOpacity(s[opacity])
}

func eachDeclaration(css string, apply func(name, value string)) {
	css = stripComments(css)
	for css != "" {
		n := declarationEnd(css)
		name, value, ok := strings.Cut(css[:n], ":")
		if ok {
			value, _, _ = strings.Cut(value, "!") // !important
			apply(lower(strings.Trim(name, spaces)), value)
		}
		css = css[min(n+1, len(css)):]
	}
}

// 引用符とかっこの中の ; は区切りでない（url(data:image/png;base64,...) など）
func declarationEnd(css string) int {
	depth := 0
	for i := 0; i < len(css); i++ {
		switch c := css[i]; c {
		case '"', '\'':
			n := strings.IndexByte(css[i+1:], c)
			if n < 0 {
				return len(css)
			}
			i += n + 1
		case '(':
			depth++
		case ')':
			depth--
		case ';':
			if depth <= 0 {
				return i
			}
		default:
		}
	}
	return len(css)
}

func stripComments(css string) string {
	if !strings.Contains(css, "/*") {
		return css
	}
	var out []byte
	for {
		before, rest, found := strings.Cut(css, "/*")
		out = append(out, before...)
		if !found {
			return string(out)
		}
		_, css, _ = strings.Cut(rest, "*/")
	}
}
