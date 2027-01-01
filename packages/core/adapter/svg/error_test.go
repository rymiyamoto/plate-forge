package svg_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

func TestParseErrors(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkErrors(t, []errorCase{
		{"path without M", path("L1 1"), `<path>: d: offset 0: path must start with M, found "L1 1"`},
		{"path with an unknown command", path("M0 0 X1"), `<path>: d: offset 5: expected a path command, found "X1"`},
		{"path without numbers", path("M"), `<path>: d: offset 1: expected a number, found end of data`},
		{"path with half a point", path("M0 0L1"), `<path>: d: offset 6: expected a number, found end of data`},
		{"path with half a repeated point", path("M0 0L1 1 2Z"), `<path>: d: offset 10: expected a number, found "Z"`},
		{"path with two commas", path("M0,,0"), `<path>: d: offset 3: expected a number, found ",0"`},
		{"path with a trailing comma", path("M0 0,"), `<path>: d: offset 5: expected a number, found end of data`},
		{
			"path with a comma before a command",
			path("M0 0,L1 1"),
			`<path>: d: offset 5: expected a number, found "L1 1"`,
		},
		{"path with numbers after close", path("M0 0Z1 1"), `<path>: d: offset 5: expected a path command, found "1 1"`},
		{
			"path with a bad flag",
			path("M0 0A1 1 0 2 0 1 1"),
			`<path>: d: offset 11: expected an arc flag 0 or 1, found "2 0 1 1"`,
		},
		{
			"path with a missing flag",
			path("M0 0A1 1 0 0"),
			`<path>: d: offset 12: expected an arc flag 0 or 1, found end of data`,
		},
		{"path with a sign only", path("M0 -"), `<path>: d: offset 3: expected a number, found "-"`},
		{"path with a dot only", path("M0 .e1"), `<path>: d: offset 3: expected a number, found ".e1"`},
		{"path with two signs", path("M0 +-1"), `<path>: d: offset 3: expected a number, found "+-1"`},
		{
			"path with an exponent without digits",
			path("M0 1e"),
			`<path>: d: offset 4: expected a path command, found "e"`,
		},
		{"path with NaN", path("M0 NaN"), `<path>: d: offset 3: expected a number, found "NaN"`},
		{"path with Inf", path("M0 inf"), `<path>: d: offset 3: expected a number, found "inf"`},
		{"path with an infinite exponent", path("M0 1e999"), `<path>: d: offset 3: number out of range, found "1e999"`},
		{
			"path going out of range by steps",
			path("m1e9 0L0 0 1e9 0l1 0"),
			`<path>: d: offset 17: coordinate out of range, found "1 0"`,
		},
		{
			"long rest is cut",
			path("M0 0x23456789abcdefgh"),
			`<path>: d: offset 4: expected a path command, found "x23456789abcdefg"`,
		},

		{
			"points with an odd count",
			wrap(`<polygon points="0 0 1"/>`),
			`<polygon>: points: offset 5: expected a number, found end of data`,
		},
		{
			"points with garbage",
			wrap(`<polyline points="0 0 1 1 a"/>`),
			`<polyline>: points: offset 8: expected a number, found "a"`,
		},
		{
			"points with leading garbage",
			wrap(`<polyline points="a"/>`),
			`<polyline>: points: offset 0: expected a number, found "a"`,
		},
		{
			"points with a trailing comma",
			wrap(`<polyline points="0 0,"/>`),
			`<polyline>: points: offset 4: expected a number, found end of data`,
		},
		{
			"points out of range",
			wrap(`<g transform="scale(2)"><polygon points="0 0 6e8 0"/></g>`),
			`<polygon>: points: coordinate out of range`,
		},

		{
			"length with an unknown unit",
			wrap(`<rect width="1em"/>`),
			`<rect>: width: offset 1: unsupported unit, found "em"`,
		},
		{"length with garbage", wrap(`<rect height="a"/>`), `<rect>: height: offset 0: expected a number, found "a"`},
		{"length with two values", wrap(`<rect x="1 2"/>`), `<rect>: x: offset 1: unsupported unit, found " 2"`},
		{"percent and more", wrap(`<rect x="1% 2"/>`), `<rect>: x: offset 1: unsupported unit, found "% 2"`},
		{
			"percent without a viewBox",
			`<svg width="100%" height="9"><circle r="1%"/></svg>`,
			`<circle>: r: % needs a viewBox`,
		},
		{"percent without a height", `<svg width="9"><circle r="1%"/></svg>`, `<circle>: r: % needs a viewBox`},
		{"percent without a width", `<svg height="9"><circle r="1%"/></svg>`, `<circle>: r: % needs a viewBox`},
		{
			"percent with a negative width", `<svg width="-9" height="9"><circle r="1%"/></svg>`,
			`<circle>: r: % needs a viewBox`,
		},
		{
			"percent with a negative height", `<svg width="9" height="-9"><circle r="1%"/></svg>`,
			`<circle>: r: % needs a viewBox`,
		},
		{
			"ellipse with a bad radius",
			wrap(`<ellipse rx="a"/>`),
			`<ellipse>: rx: offset 0: expected a number, found "a"`,
		},
		{"line with a bad end", wrap(`<line x2="a"/>`), `<line>: x2: offset 0: expected a number, found "a"`},
		{"rect out of range", wrap(`<rect x="1e9" width="1" height="1"/>`), `<rect>: coordinate out of range`},
		{"circle out of range", wrap(`<circle cy="1e9" r="1"/>`), `<circle>: coordinate out of range`},
		{"line out of range", wrap(`<line x1="1in" x2="1e9in"/>`), `<line>: coordinate out of range`},

		{
			"unknown transform",
			wrap(`<g transform="turn(1)"/>`),
			`<g>: transform: offset 0: malformed transform, found "turn(1)"`,
		},
		{
			"transform with too few numbers",
			wrap(`<g transform="scale(1) matrix(1 2 3)"/>`),
			`<g>: transform: offset 9: malformed transform, found "matrix(1 2 3)"`,
		},
		{
			"rotate with two numbers",
			wrap(`<g transform="rotate(1 2)"/>`),
			`<g>: transform: offset 0: malformed transform, found "rotate(1 2)"`,
		},
		{
			"translate with three numbers",
			wrap(`<g transform="translate(1 2 3)"/>`),
			`<g>: transform: offset 0: malformed transform, found "translate(1 2 3)"`,
		},
		{
			"scale with six numbers",
			wrap(`<g transform="scale(1 2 3 4 5 6)"/>`),
			`<g>: transform: offset 0: malformed transform, found "scale(1 2 3 4 5 "`,
		},
		{
			"transform without numbers",
			wrap(`<g transform="scale()"/>`),
			`<g>: transform: offset 0: malformed transform, found "scale()"`,
		},
		{
			"matrix with seven numbers",
			wrap(`<g transform="matrix(1 2 3 4 5 6 7)"/>`),
			`<g>: transform: offset 19: too many numbers, found "7)"`,
		},
		{
			"transform without parentheses",
			wrap(`<g transform="scale 1"/>`),
			`<g>: transform: offset 6: expected (, found "1"`,
		},
		{
			"unclosed transform",
			wrap(`<path transform="scale(1" d=""/>`),
			`<path>: transform: offset 7: expected ), found end of data`,
		},
		{
			"transform with a trailing comma",
			wrap(`<g transform="scale(1,)"/>`),
			`<g>: transform: offset 8: expected a number, found ")"`,
		},
		{
			"transform with a huge number",
			wrap(`<g transform="scale(1e10)"/>`),
			`<g>: transform: offset 6: number out of range, found "1e10)"`,
		},
		{
			"transforms overflowing",
			wrap(strings.Repeat(`<g transform="scale(1e9)">`, 40) + shape + strings.Repeat(`</g>`, 40)),
			`<path>: d: offset 5: coordinate out of range, found "1V1Z"`,
		},
		{
			"root with a bad transform",
			`<svg transform="a"/>`,
			`<svg>: transform: offset 1: expected (, found end of data`,
		},
		{
			"nested svg with a bad transform",
			wrap(`<svg transform="a"/>`),
			`<svg>: transform: offset 1: expected (, found end of data`,
		},

		{
			"viewBox with three numbers",
			`<svg viewBox="0 0 1"/>`,
			`<svg>: viewBox: offset 5: expected 4 numbers, found end of data`,
		},
		{
			"viewBox with five numbers",
			`<svg viewBox="0 0 1 1 1"/>`,
			`<svg>: viewBox: offset 8: too many numbers, found "1"`,
		},
		{"viewBox with garbage", `<svg viewBox="0 0 1 1a"/>`, `<svg>: viewBox: offset 7: expected 4 numbers, found "a"`},
		{
			"viewBox with a huge number",
			`<svg viewBox="0 0 1 1e10"/>`,
			`<svg>: viewBox: offset 6: number out of range, found "1e10"`,
		},
		{"viewBox without width", `<svg viewBox="0 0 0 1"/>`, `<svg>: viewBox: width and height must be positive: 0 1`},
		{"viewBox without height", `<svg viewBox="0 0 1 0"/>`, `<svg>: viewBox: width and height must be positive: 1 0`},
		{
			"viewBox with a negative width",
			`<svg viewBox="0 0 -1 1"/>`,
			`<svg>: viewBox: width and height must be positive: -1 1`,
		},
		{
			"viewBox with a negative height",
			`<svg viewBox="0 0 1 -1"/>`,
			`<svg>: viewBox: width and height must be positive: 1 -1`,
		},
	})
}

// 上限のちょうどと、すぐ上
func TestParseLimits(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	const maxBytes, maxPoints = 10 << 20, 60_000
	const complexError = "svg is too complex: more than 60000 points"
	pad := func(n int) string {
		s := wrap(shape + "<!---->")
		return strings.Replace(s, "<!---->", "<!--"+strings.Repeat(" ", n-len(s))+"-->", 1)
	}
	nest := func(n int) string {
		return strings.Replace(wrap(strings.Repeat("<g>", n-2)+shape+"@"), "@", strings.Repeat("</g>", n-2), 1)
	}
	attributes := func(n int) string {
		var b strings.Builder
		for i := range n - 1 {
			fmt.Fprintf(&b, ` a%d=""`, i)
		}
		return strings.Replace(wrap(shape), "/>", b.String()+"/>", 1)
	}
	// 最上位の要素で 2 つ使う
	namespaces := func(n int) string {
		var b strings.Builder
		for i := range n - 2 {
			fmt.Fprintf(&b, `<g xmlns:a%d="">`, i)
		}
		return wrap(b.String() + shape + strings.Repeat("</g>", n-2))
	}
	zigzag := func(n int) string {
		return path("M0 0L" + strings.Repeat("1 1 2 0 ", (n-1)/2) + strings.Repeat("9 9", (n-1)%2))
	}
	// 曲線 1 本が何点になっても、合わせた数で止まる
	curves := func(n int) string { return path("M0 0" + strings.Repeat("c9 9 9-9 0 0", n)) }
	subpaths := func(n int) string { return path(strings.Repeat("M0 0H1", n/2)) + strings.Repeat(" ", n%2) }
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"bytes at the limit", pad(maxBytes), ""},
		{"bytes over the limit", pad(maxBytes + 1), "svg must be at most 10485760 bytes"},
		{"depth below the limit", nest(255), ""},
		{"depth at the limit", nest(256), ""},
		{"depth over the limit", nest(257), "line 1: elements are nested more than 256 deep"},
		{"attributes at the limit", attributes(128), ""},
		{"attributes over the limit", attributes(129), "line 1: <path>: more than 128 attributes"},
		{"namespaces at the limit", namespaces(128), ""},
		{"namespaces over the limit", namespaces(129), "line 1: <g>: more than 128 namespaces"},
		{"points below the limit", zigzag(maxPoints - 1), ""},
		{"points at the limit", zigzag(maxPoints), ""},
		{"points over the limit", zigzag(maxPoints + 1), complexError},
		{"huge curve across the viewBox is not made coarse", path("M1e9 1e9C-1e9-1e9 1e9-1e9-1e9 1e9Z"), complexError},
		{"few curves", curves(100), ""},
		{"curves over the limit", curves(10_000), complexError},
		{"lines at the limit have no area", subpaths(maxPoints), svg.ErrNoShapes.Error()},
		{"lines over the limit", subpaths(maxPoints + 2), complexError},
		{"coordinate at the limit", path("M0 0H1e9V-1000000000Z"), ""},
		{"coordinate over the limit", path("M0 0H1000000001"), "number out of range"},
		{"coordinate below the limit", path("M0 0H1V-1000000001"), "number out of range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := svg.Parse([]byte(tt.in))
			got := ""
			if err != nil {
				got = err.Error()
			}
			if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
				t.Errorf("err = %q, want %q", got, tt.want)
			}
		})
	}
}
