package svg_test

import (
	"math"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func TestParseStraightShapes(t *testing.T) {
	t.Parallel()
	square := ring(1, 2, 11, 2, 11, 12, 1, 12)
	checkRingCases(t, []ringCase{
		{
			"percent of the smallest size", `<svg width="1" height="1"><rect width="100%" height="100%"/></svg>`,
			[]outline.Ring{ring(0, 0, 1, 0, 1, 1, 0, 1)},
		},
		{
			"nonsquare rect",
			wrap(`<rect x="1" y="2" width="30" height="10"/>`),
			[]outline.Ring{ring(1, 2, 31, 2, 31, 12, 1, 12)},
		},
		{
			"percent of a nonsquare viewBox",
			`<svg viewBox="0 0 200 100"><rect x="10%" y="10%" width="50%" height="50%"/></svg>`,
			[]outline.Ring{ring(20, 10, 120, 10, 120, 60, 20, 60)},
		},
		{"rect", wrap(`<rect x="1" y="2" width="10" height="10"/>`), []outline.Ring{square}},
		{
			"rect with one zero radius",
			wrap(`<rect x="1" y="2" width="10" height="10" rx="0" ry="3"/>`),
			[]outline.Ring{square},
		},
		{
			"rect with the other zero radius",
			wrap(`<rect x="1" y="2" width="10" height="10" rx="3" ry="0"/>`),
			[]outline.Ring{square},
		},
		{
			"rect with auto radius",
			wrap(`<rect x="1" y="2" width="10" height="10" rx="auto" ry="-1"/>`),
			[]outline.Ring{square},
		},
		{"rect in percent", wrap(`<rect x="1%" y=" 2% " width="10%" height="10%"/>`), []outline.Ring{square}},
		{
			"rect in absolute units",
			wrap(`<rect width="1in" height="2.54cm"/><rect width="25.4mm" height="72pt"/><rect width="6PC" height="96px"/>`),
			[]outline.Ring{ring(0, 0, 96, 0, 96, 96, 0, 96), ring(0, 0, 96, 0, 96, 96, 0, 96), ring(0, 0, 96, 0, 96, 96, 0, 96)},
		},
		{
			"percent of width and height",
			`<svg width="200" height="1in"><rect width="50%" height="50%"/></svg>`,
			[]outline.Ring{ring(0, 0, 100, 0, 100, 48, 0, 48)},
		},
		{"polygon", wrap(`<polygon points="1,2 11,2,11 12 1 12"/>`), []outline.Ring{square}},
		{"polyline", wrap(`<polyline points=" 1 2 11 2 11 12 1 12 "/>`), []outline.Ring{square}},
		{
			"empty shapes are not errors",
			wrap(`<path/><path d=" "/><path d="none"/><polygon/><polygon points=""/><rect/><rect width="1"/>` +
				`<rect height="1"/><rect width="-1" height="1"/><circle/><circle r="-1"/><ellipse rx="0" ry="1"/>` +
				`<ellipse rx="1" ry="0"/><line x2="5"/><rect x="1" y="2" width="10" height="10"/>`),
			[]outline.Ring{square},
		},
	})
}

func TestParseRoundShapes(t *testing.T) {
	t.Parallel()
	half := math.Pi * 40 * 40 / 2
	// 半径 30 と 10 の角、100×60
	roundedOff := func(p outline.Point) float64 {
		dx, dy := max(math.Abs(p.X-50)-20, 0), max(math.Abs(-p.Y-30)-20, 0)
		return math.Abs(math.Hypot(dx/30, dy/10)-1) * 10
	}
	checkCurves(t, []curve{
		{
			"ellipse in percent of a nonsquare viewBox",
			`<svg viewBox="0 0 80 40"><ellipse cx="50" cy="50" rx="50%" ry="50%"/></svg>`, ellipseOff, half,
		},
		{
			"rounded nonsquare rect",
			wrap(`<rect width="100" height="60" rx="30" ry="10"/>`), roundedOff, 6000 - (4-math.Pi)*300,
		},
		{
			"circle in percent of a nonsquare viewBox",
			`<svg viewBox="0 0 100 700"><circle cx="50%" cy="10%" r="8%"/></svg>`, circleOff(70, 40), 2 * half,
		},
		{"circle", wrap(`<circle cx="50" cy="50" r="40"/>`), circleOff(50, 40), 2 * half},
		{"circle without a viewBox", `<svg><circle cx="50" cy="50" r="40"/></svg>`, circleOff(50, 40), 2 * half},
		{"circle in percent", wrap(`<circle cx="50%" cy="50%" r="40%"/>`), circleOff(50, 40), 2 * half},
		{"ellipse", wrap(`<ellipse cx="50" cy="50" rx="40" ry="20"/>`), ellipseOff, half},
		{"ellipse with one radius", wrap(`<ellipse cx="50" cy="50" rx="40"/>`), circleOff(50, 40), 2 * half},
		{"ellipse with the other radius", wrap(`<ellipse cx="50" cy="50" ry="40"/>`), circleOff(50, 40), 2 * half},
		{
			"fully rounded rect",
			wrap(`<rect x="10" y="10" width="80" height="80" rx="99"/>`),
			circleOff(50, 40),
			2 * half,
		},
		{
			"fully rounded rect by ry",
			wrap(`<rect x="10" y="10" width="80" height="80" ry="40"/>`),
			circleOff(50, 40),
			2 * half,
		},
		{"scaled circle", wrap(`<circle cx="5" cy="5" r="4" transform="scale(10)"/>`), circleOff(50, 40), 2 * half},
	})
}

func TestParseShapeErrors(t *testing.T) {
	t.Parallel()
	checkErrors(t, []errorCase{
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
	})
}
