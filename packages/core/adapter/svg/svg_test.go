package svg_test

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func wrap(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">` + body + `</svg>`
}

func path(d string) string { return wrap(`<path d="` + d + `"/>`) }

// 期待する輪は SVG と同じ下向きの Y で書く
func ring(xy ...float64) outline.Ring {
	var r outline.Ring
	for p := range slices.Chunk(xy, 2) {
		r = append(r, outline.Point{X: p[0], Y: -p[1]})
	}
	return r
}

func near(a, b outline.Point) bool { return math.Hypot(a.X-b.X, a.Y-b.Y) < 1e-9 }

func rings(d svg.Drawing) []outline.Ring {
	var out []outline.Ring
	for _, f := range d.Fills {
		out = append(out, f.Rings...)
	}
	return out
}

func checkRings(t *testing.T, got, want []outline.Ring) {
	t.Helper()
	same := func(a, b outline.Ring) bool { return slices.EqualFunc(a, b, near) }
	if !slices.EqualFunc(got, want, same) {
		t.Errorf("rings = %v, want %v", got, want)
	}
}

func TestParseRings(t *testing.T) {
	t.Parallel()
	square := ring(1, 2, 11, 2, 11, 12, 1, 12)
	tests := []struct {
		name string
		in   string
		want []outline.Ring
	}{
		{"absolute lines", path("M1 2L11 2L11 12L1 12Z"), []outline.Ring{square}},
		{"relative lines", path("m1 2l10 0l0 10l-10 0z"), []outline.Ring{square}},
		{
			"percent of the smallest size", `<svg width="1" height="1"><rect width="100%" height="100%"/></svg>`,
			[]outline.Ring{ring(0, 0, 1, 0, 1, 1, 0, 1)},
		},
		{"horizontal and vertical", path("M1 2H11V12H1Z"), []outline.Ring{square}},
		{"relative horizontal and vertical", path("m1 2h10v10h-10z"), []outline.Ring{square}},
		{"open subpath is closed", path("M1 2H11V12H1"), []outline.Ring{square}},
		{"explicit return to start", path("M1 2H11V12H1V2Z"), []outline.Ring{square}},
		{"repeated points are merged", path("M1 2L1 2H11H11V12H1V2L1 2Z"), []outline.Ring{square}},
		{"commands are repeated", path("M1 2 11 2 11 12 1 12z"), []outline.Ring{square}},
		{"relative move repeats as line", path("m1 2 10 0 0 10-10 0z"), []outline.Ring{square}},
		{"repeated horizontal", path("M1 2H5 11V7 12H1"), []outline.Ring{ring(1, 2, 5, 2, 11, 2, 11, 7, 11, 12, 1, 12)}},
		{"packed numbers", path("M.5.5 1-2+3.5e0,1E-1Z"), []outline.Ring{ring(.5, .5, 1, -2, 3.5, .1)}},
		{"exponents and trailing dot", path("M1e1 2e+1L3.e1,20 1000e-3 0z"), []outline.Ring{ring(10, 20, 30, 20, 1, 0)}},
		{"all kinds of space", path(" \n\tM\r1\n,\t2 H 11 V 12 H 1 Z \n"), []outline.Ring{square}},
		{
			"line after close starts at the start",
			path("M1 1H2V2ZL5 1V5Z"),
			[]outline.Ring{ring(1, 1, 2, 1, 2, 2), ring(1, 1, 5, 1, 5, 5)},
		},
		{
			"relative move after close",
			path("m1 1h1v1zm5 5h1v1z"),
			[]outline.Ring{ring(1, 1, 2, 1, 2, 2), ring(6, 6, 7, 6, 7, 7)},
		},
		{"rings without area are dropped", path("M0 0H5ZM9 9M1 2H11V12H1ZM7 7"), []outline.Ring{square}},
		{
			"tiny radius arc is a line",
			path("M0 0A0 5 0 0 1 10 0A5 0 0 0 1 10 10A5 5 0 0 1 10 10"),
			[]outline.Ring{ring(0, 0, 10, 0, 10, 10)},
		},
		{"flat cubic", path("M0 0C0 0 9 0 9 0V9"), []outline.Ring{ring(0, 0, 9, 0, 9, 9)}},
		{
			"flat cubic on a slope",
			path("M10 20C15 30 30 60 50 100V20Z"),
			[]outline.Ring{ring(10, 20, 50, 100, 50, 20)},
		},
		{
			"flat cubic shorter than a unit",
			path("M.1 .1C.15 .2 .3 .5 .4 .7V.1Z"),
			[]outline.Ring{ring(.1, .1, .4, .7, .4, .1)},
		},
		{"thin shapes are kept", path("M0 0H100V.001H0ZM0 5L50 5.0001 100 5"), []outline.Ring{
			ring(0, 0, 100, 0, 100, .001, 0, .001), ring(0, 5, 50, 5.0001, 100, 5),
		}},
		{"just thick enough to keep", path("M0 0H100V2e-7Z"), []outline.Ring{ring(0, 0, 100, 0, 100, 2e-7)}},
		{"figure eight is kept", path("M0 0L10 10V0L0 10Z"), []outline.Ring{ring(0, 0, 10, 10, 10, 0, 0, 10)}},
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			checkRings(t, rings(got), tt.want)
		})
	}
}

func TestParseTransform(t *testing.T) {
	t.Parallel()
	const s = `<path d="M0 0H2V1Z"/>`
	tests := []struct {
		name      string
		transform string
		want      outline.Ring
	}{
		{"none", "none", ring(0, 0, 2, 0, 2, 1)},
		{"empty", " ", ring(0, 0, 2, 0, 2, 1)},
		{"translate", "translate(3 4)", ring(3, 4, 5, 4, 5, 5)},
		{"translate x only", "translate(3)", ring(3, 0, 5, 0, 5, 1)},
		{"scale", "scale(2,3)", ring(0, 0, 4, 0, 4, 3)},
		{"scale both", "scale(-2)", ring(0, 0, -4, 0, -4, -2)},
		{"rotate", "rotate(90)", ring(0, 0, 0, 2, -1, 2)},
		{"rotate around a point", "rotate(90, 2, 0)", ring(2, -2, 2, 0, 1, 0)},
		{"skewX", "skewX(45)", ring(0, 0, 2, 0, 3, 1)},
		{"skewY", "skewY(45)", ring(0, 0, 2, 2, 2, 3)},
		{"matrix", "matrix(1 2 3 4 5 6)", ring(5, 6, 7, 10, 10, 14)},
		{"list applies right to left", " translate(1 0) , scale( 2 )rotate (90)", ring(1, 0, 1, 4, -1, 4)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for where, in := range map[string]string{
				"on the group": wrap(`<g transform="` + tt.transform + `">` + s + `</g>`),
				"on the shape": wrap(strings.Replace(s, "<path", `<path transform="`+tt.transform+`"`, 1)),
			} {
				got, err := svg.Parse([]byte(in))
				if err != nil {
					t.Fatal(where, err)
				}
				checkRings(t, rings(got), []outline.Ring{tt.want})
			}
		})
	}
}

func TestParseNestedSVGTransform(t *testing.T) {
	t.Parallel()
	got, err := svg.Parse([]byte(wrap(`<svg transform="translate(3 4)"><path d="M0 0H2V1Z"/></svg>`)))
	if err != nil {
		t.Fatal(err)
	}
	checkRings(t, rings(got), []outline.Ring{ring(3, 4, 5, 4, 5, 5)})
}

// 面積のない図形は、線だけの図形として扱う
func TestParseStraight(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
	}{
		{"horizontal", `<path stroke="red" d="M0 10H50H100"/>`},
		{"back and forth", `<path stroke="red" d="M0 0H5H0H5Z"/>`},
		{"starting in the middle", `<path stroke="red" d="M5 5L0 0 10 10 3 3"/>`},
		{"polyline", `<polyline stroke="red" points="0 0 1 3 2 6 3 9"/>`},
		{"rounded polyline", `<polyline stroke="red" points="0 0 .1 .3 .2 .6 .7 2.1"/>`},
		{"rotated", `<path stroke="red" transform="rotate(33) scale(1.7)" d="M1 1H5H9H2"/>`},
		{"rotated far from the origin", `<path stroke="red" transform="translate(1e8 1e8) rotate(33)" d="M1 1H5H9H2"/>`},
		{"collapsed circle", `<circle stroke="red" cx="50" cy="50" r="9" transform="scale(1,0)"/>`},
		{"collapsed rotated circle", `<circle stroke="red" cx="5" cy="5" r="9" transform="rotate(33) scale(1,0)"/>`},
		{"point", `<circle stroke="red" cx="5" cy="5" r="9" transform="scale(0)"/>`},
		{"too thin to print", `<path stroke="red" d="M0 0H100V1e-8Z"/>`},
		{"straight curve", `<path stroke="red" d="M0 0C-9-9 30 30 20 20"/>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(tt.in)))
			if !errors.Is(err, svg.ErrNoShapes) || len(got.Fills) > 0 {
				t.Errorf("fills = %v, err = %v, want ErrNoShapes", got.Fills, err)
			}
			if want := []string{svg.WarnStrokeOnly}; !slices.Equal(got.Warnings, want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, want)
			}
		})
	}
}

func TestParseRootEntity(t *testing.T) {
	t.Parallel()
	in := `<!DOCTYPE svg [<!ENTITY st0 "fill:none;stroke:#000;">]><svg style="&st0;"><path d="M0 0H2V1Z"/></svg>`
	got, err := svg.Parse([]byte(in))
	if want := []string{svg.WarnEntity}; err != nil || !slices.Equal(got.Warnings, want) {
		t.Errorf("Warnings = %v, err = %v, want %v", got.Warnings, err, want)
	}
}

func TestParseRootTransform(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		attrs string
		want  []string
	}{
		{"rotate", `transform="rotate(90)"`, []string{svg.WarnRootTransform}},
		{"identity", `transform="translate(0) scale(1)"`, nil},
		{"none", `transform="none"`, nil},
		{"hidden", `transform="rotate(90)" display="none"`, nil},
		{"css", `style="transform:rotate(90deg)"`, []string{svg.WarnCSSGeometry}},
		{"css size", `style="width:100%;height:9px;transform-origin:center"`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(`<svg ` + tt.attrs + `><path d="M0 0H2V1Z"/></svg>`))
			if err != nil && !errors.Is(err, svg.ErrNoShapes) {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, tt.want)
			}
		})
	}
}

func TestParseNestedTransform(t *testing.T) {
	t.Parallel()
	in := wrap(`<g transform="translate(10 0)"><a transform="scale(2)">` +
		`<path transform="translate(1 1)" d="M0 0H2V1Z"/></a><path d="M0 0H2V1Z"/></g><switch><path d="M0 0H2V1Z"/></switch>`)
	got, err := svg.Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	checkRings(t, rings(got), []outline.Ring{
		ring(12, 2, 16, 2, 16, 4), ring(10, 0, 12, 0, 12, 1), ring(0, 0, 2, 0, 2, 1),
	})
}

// 点を p からの距離で確かめる曲線
type curve struct {
	name string
	in   string
	// 輪の点 p が曲線からどれだけ離れているか
	off func(p outline.Point) float64
	// 輪の囲む面積
	area float64
}

func area(r outline.Ring) float64 {
	sum := 0.0
	for i, p := range r {
		q := r[(i+1)%len(r)]
		sum += p.X*q.Y - q.X*p.Y
	}
	return math.Abs(sum) / 2
}

// 中心の x が 50 の円
func circleOff(cy, r float64) func(outline.Point) float64 {
	return func(p outline.Point) float64 { return math.Abs(math.Hypot(p.X-50, -p.Y-cy) - r) }
}

func TestParseCurves(t *testing.T) {
	t.Parallel()
	ellipseOff := func(p outline.Point) float64 { return math.Abs(math.Hypot((p.X-50)/40, (-p.Y-50)/20)-1) * 20 }
	half := math.Pi * 40 * 40 / 2
	// 半径 50、弦 50 の弓形
	segment := 50 * 50 * (math.Pi/3 - math.Sin(math.Pi/3)) / 2
	// 30 度に傾けた、半径 40 と 20 の楕円
	tiltedOff := func(p outline.Point) float64 {
		sin, cos := math.Sincos(math.Pi / 6)
		x, y := p.X-50, -p.Y-50
		return math.Abs(math.Hypot((x*cos+y*sin)/40, (y*cos-x*sin)/20)-1) * 20
	}
	// 半径 30 と 10 の角、100×60
	roundedOff := func(p outline.Point) float64 {
		dx, dy := max(math.Abs(p.X-50)-20, 0), max(math.Abs(-p.Y-30)-20, 0)
		return math.Abs(math.Hypot(dx/30, dy/10)-1) * 10
	}
	tests := []curve{
		{
			"arc tilted by 30 degrees",
			path("M15.35898384862245 30A40 20 30 0 1 84.64101615137756 70A40 20 30 0 1 15.35898384862245 30"),
			tiltedOff, half,
		},
		{
			// 同じ楕円の、媒介変数で 0 度から 100 度までの弓形
			"tilted arc shorter than a half",
			path("M84.64101615137756 70A40 20 30 0 1 34.13642085402853 63.58498767519929"),
			tiltedOff, 40 * 20 * (100*math.Pi/180 - math.Sin(100*math.Pi/180)) / 2,
		},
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
		{"two half arcs", path("M10 50A40 40 0 0 1 90 50A40 40 0 0 1 10 50"), circleOff(50, 40), 2 * half},
		{"radius too small grows", path("M10 50A1 1 0 0 1 90 50A2 2 9 1 1 10 50"), circleOff(50, 40), 2 * half},
		{"negative radius", path("M10 50A-40-40 0 0 1 90 50"), circleOff(50, 40), half},
		{"packed flags", path("M10 50a40 40 0 1180 0a40 40 0 11-80 0"), circleOff(50, 40), 2 * half},
		{"small arc", path("M25 0A50 50 0 0 0 75 0"), circleOff(-50*math.Sqrt(3)/2, 50), segment},
		{"small arc, other side", path("M25 0A50 50 0 0 1 75 0"), circleOff(50*math.Sqrt(3)/2, 50), segment},
		{"large arc", path("M25 0A50 50 0 1 0 75 0"), circleOff(50*math.Sqrt(3)/2, 50), math.Pi*2500 - segment},
		{
			"large arc, other side",
			path("M25 0A50 50 0 1 1 75 0"),
			circleOff(-50*math.Sqrt(3)/2, 50),
			math.Pi*2500 - segment,
		},
		{"tilted arc", path("M50 30A20 40 90 0 1 50 70A20 40 90 0 1 50 30"), ellipseOff, half},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			checkCurve(t, rings(got)[0], tt, 100)
		})
	}
}

// size は図形全体の長辺。170 mm に広げて 0.01 mm までを許す
func checkCurve(t *testing.T, r outline.Ring, want curve, size float64) {
	t.Helper()
	tolerance := size * 0.01 / 170
	for i, p := range r {
		if off := want.off(p); off > tolerance {
			t.Errorf("point %d %v is %g off the curve", i, p, off)
		}
		// 弦（最後は直線かもしれない）の中点
		if i+1 < len(r) {
			mid := outline.Point{X: (p.X + r[i+1].X) / 2, Y: (p.Y + r[i+1].Y) / 2}
			if off := want.off(mid); off > tolerance && len(r) > 8 {
				t.Errorf("chord %d is %g off the curve", i, off)
			}
		}
	}
	if a := area(r); math.Abs(a-want.area) > want.area*1e-3 {
		t.Errorf("area = %g, want %g", a, want.area)
	}
	if len(r) > 600 {
		t.Errorf("%d points, too fine", len(r))
	}
}

// 同じ曲線を別の書き方にしたもの
func TestParseSameCurves(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		a, b string
	}{
		{"relative cubic", "M10 10C20 0 30 20 40 10", "m10 10c10-10 20 10 30 0"},
		{"smooth cubic", "M10 10C20 0 30 20 40 10S60 20 70 10", "M10 10C20 0 30 20 40 10C50 0 60 20 70 10"},
		{"smooth after smooth", "M0 0C1 5 5 5 9 0s8 5 9 0 8 5 9 0", "M0 0C1 5 5 5 9 0C13-5 17 5 18 0C19-5 26 5 27 0"},
		{"smooth cubic without cubic", "M10 10L20 10S40 30 50 10", "M10 10L20 10C20 10 40 30 50 10"},
		{"smooth cubic after quadratic", "M0 0Q5 9 9 0S15 9 20 0", "M0 0Q5 9 9 0C9 0 15 9 20 0"},
		{"quadratic as cubic", "M0 0Q30 60 60 0", "M0 0C20 40 40 40 60 0"},
		{"relative quadratic", "M9 9Q30 60 60 9", "m9 9q21 51 51 0"},
		{"smooth quadratic", "M0 0Q10 20 20 0T40 0 60 0", "M0 0Q10 20 20 0Q30-20 40 0Q50 20 60 0"},
		{"relative smooth quadratic", "M0 0Q10 20 20 0T40 0", "M0 0q10 20 20 0t20 0"},
		{"smooth quadratic without quadratic", "M0 0L20 0T40 0V9", "M0 0L20 0Q20 0 40 0V9"},
		{"smooth quadratic after cubic", "M0 0C1 5 5 5 9 0T20 0V9", "M0 0C1 5 5 5 9 0Q9 0 20 0V9"},
		{"smooth after close", "M0 0C1 5 5 5 9 0ZS5 5 9 9V0", "M0 0C1 5 5 5 9 0ZC0 0 5 5 9 9V0"},
		{"relative arc", "M10 10A20 10 30 0 1 40 20V0", "m10 10a20 10 30 01 30 10V0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a, errA := svg.Parse([]byte(path(tt.a)))
			b, errB := svg.Parse([]byte(path(tt.b)))
			if err := errors.Join(errA, errB); err != nil {
				t.Fatal(err)
			}
			checkRings(t, rings(a), rings(b))
		})
	}
}

// 制御点が弦から離れていれば、直線にまとめない
func TestParseCurveExtent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		d    string
		want outline.Rect
	}{
		{"only the second control point is off the chord", "M0 0C0 0 90 90 90 0Z", outline.Rect{MaxX: 90, MinY: -40}},
		{"only the first control point is off the chord", "M0 0C0 90 90 0 90 0Z", outline.Rect{MaxX: 90, MinY: -40}},
		{"beyond the start", "M0 0C-90 0 0 0 0 0V-9Z", outline.Rect{MinX: -40, MaxY: 9}},
		{"beyond the end", "M0 0C0 0 0 0 9 0V-9ZM0 0C0 0 99 0 9 0V-9", outline.Rect{MaxX: 46.79, MaxY: 9}},
		{"slightly beyond the end", "M0 0C0 0 15 0 9 0V-9", outline.Rect{MaxX: 10.4167, MaxY: 9}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(path(tt.d)))
			if err != nil {
				t.Fatal(err)
			}
			var box outline.Rect
			for _, p := range slices.Concat(rings(got)...) {
				box.MinX, box.MaxX = min(box.MinX, p.X), max(box.MaxX, p.X)
				box.MinY, box.MaxY = min(box.MinY, p.Y), max(box.MaxY, p.Y)
			}
			off := max(math.Abs(box.MinX-tt.want.MinX), math.Abs(box.MaxX-tt.want.MaxX),
				math.Abs(box.MinY-tt.want.MinY), math.Abs(box.MaxY-tt.want.MaxY))
			if off > 0.02 {
				t.Errorf("box = %v, want %v", box, tt.want)
			}
		})
	}
}

// viewBox で切り取って広げるので、外の図形で粗くしない
func TestParseFlatnessInViewBox(t *testing.T) {
	t.Parallel()
	const circle = `<circle cx="50" cy="50" r="40"/>`
	inView := func(p outline.Point) float64 {
		if -p.Y > 100 {
			return math.Inf(1)
		}
		return circleOff(1050, 1000)(p)
	}
	tests := []struct {
		name string
		in   string
		off  func(outline.Point) float64
		size float64
	}{
		{"far neighbor", wrap(circle + `<path d="M9000 0h1v1z"/>`), circleOff(50, 40), 100},
		{"far neighbor above", wrap(circle + `<path d="M0 -9000h1v1z"/>`), circleOff(50, 40), 100},
		{
			"neighbor beyond a corner of the viewBox",
			`<svg viewBox="0 0 1000 1000"><path d="M-50 -50h1v1z"/><circle cx="50" cy="500" r="10"/></svg>`,
			circleOff(500, 10), 20,
		},
		{
			"neighbor subpath beyond a corner",
			`<svg viewBox="0 0 1000 1000"><path d="M-50 -50h1v1zM40 500a10 10 0 0 1 20 0a10 10 0 0 1-20 0"/></svg>`,
			circleOff(500, 10), 20,
		},
		{
			"two shapes in the viewBox",
			`<svg viewBox="0 0 1000 1000"><path d="M0 0h1v1z"/><circle cx="50" cy="500" r="10"/></svg>`,
			circleOff(500, 10), 510,
		},
		{"large curve across the viewBox", wrap(`<circle cx="50" cy="1050" r="1000"/>`), inView, 100},
		{"below the viewBox", wrap(circle + `<circle cx="50" cy="9000" r="40"/>`), circleOff(9000, 40), 9030},
		{
			"left of the viewBox",
			`<svg viewBox="9000 0 100 100">` + circle + `<circle cx="9050" cy="50" r="40"/></svg>`,
			circleOff(50, 40), 9080,
		},
		{"nothing in the viewBox", wrap(`<circle cx="50" cy="9000" r="1000"/>`), circleOff(9000, 1000), 2000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			worst := 0.0
			for _, r := range rings(got) {
				worst = max(worst, chordOff(r, tt.off))
			}
			// 1/9 より細かければ、要らない点を足している
			if limit := tt.size * 0.01 / 170; worst > limit || worst < limit/9 {
				t.Errorf("chords are %g off, want about %g", worst, limit)
			}
		})
	}
}

// 円の近くを通る弦の、円からのずれの最大
func chordOff(r outline.Ring, off func(outline.Point) float64) float64 {
	worst := 0.0
	for i, p := range r {
		q := r[(i+1)%len(r)]
		if off(p) < 1e-2 && off(q) < 1e-2 {
			worst = max(worst, off(outline.Point{X: (p.X + q.X) / 2, Y: (p.Y + q.Y) / 2}))
		}
	}
	return worst
}

// 細かさは viewBox でなく、図形全体の大きさに合わせる
func TestParseFlatness(t *testing.T) {
	t.Parallel()
	const (
		small       = `<circle cx="5" cy="5" r="1"/>`
		square      = `<rect width="90" height="90"/>`
		whiteSquare = `<rect width="90" height="90" fill="#fff"/>`
	)
	// 図形より大きいタイルなので、図形の形で切り取る
	tiled := func(top, bottom, d string) string {
		return `<pattern id="p" patternUnits="userSpaceOnUse" x="-5" y="-5" width="100" height="100">` +
			`<image x="-5" y="-5" width="100" height="100" href="` + uri(pixels(top, bottom)) + `"/></pattern>` +
			`<path fill="url(#p)" d="` + d + `"/>`
	}
	count := func(in string) int {
		got, err := svg.Parse([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		most := 0
		for _, r := range rings(got) {
			most = max(most, len(r))
		}
		return most
	}
	want := count(wrap(`<circle cx="50" cy="50" r="40"/>`))
	tests := []struct {
		name string
		in   string
		same bool
	}{
		{"small part of the viewBox", wrap(small), true},
		{"scaled up", wrap(`<g transform="scale(1000)">` + small + `</g>`), true},
		{"moves without lines do not count", wrap(small + `<path d="M900 900M5 5h.1v.1M900 900"/>`), true},
		{"invisible shapes do not count", wrap(small + `<rect width="900" height="900" fill="none"/>`), true},
		{"white neighbor does not count", wrap(whiteSquare + small), true},
		{"white neighbor without a viewBox", `<svg>` + whiteSquare + small + `</svg>`, true},
		{"shape under a white background", wrap(square + whiteSquare + small), true},
		{"shape under a white path", wrap(square + `<path fill="#fff" d="M0 0H9H90V90H0Z"/>` + small), true},
		{"shape under a counterclockwise white path", wrap(square + `<path fill="#fff" d="M0 0V90H90V0Z"/>` + small), true},
		{
			"shape under white in the viewBox",
			wrap(`<rect width="900" height="900"/><rect width="100" height="100" fill="#fff"/>` + small), true,
		},
		{"shape above a white background", wrap(whiteSquare + square + small), false},
		{"shape larger than white", wrap(square + `<rect width="89" height="90" fill="#fff"/>` + small), false},
		{"shape under faint white", wrap(square + `<rect width="90" height="90" fill="#fff" opacity=".4"/>` + small), false},
		{"shape under a color", wrap(square + `<rect width="90" height="90" fill="red"/>` + small), false},
		{"tiny shape and white", wrap(whiteSquare + `<g transform="scale(.4)">` + small + `</g>`), true},
		{"shape under a cut white image", wrap(square + tiled("..", "..", "M0 0H90V90H0Z") + small), true},
		{"shape under a white image cut by a triangle", wrap(square + tiled("..", "..", "M0 0H90V90Z") + small), false},
		{
			"shape under a white image cut by two squares",
			wrap(square + tiled("..", "..", "M0 0H90V90H0ZM0 0H90V90H0Z") + small), false,
		},
		{"shape under a cut white image with a notch", wrap(square + tiled(". ", "..", "M0 0H90V90H0Z") + small), false},
		{"shape under a white triangle", wrap(square + `<path fill="#fff" d="M0 0H90V90Z"/>` + small), false},
		{
			"shape under white with a hole",
			wrap(square + `<path fill="#fff" d="M0 0H90V90H0ZM20 20V80H80V20Z"/>` + small), false,
		},
		{"shape under a white curve", wrap(square + `<path fill="#fff" d="M0 0H90V90C80 80 10 80 0 90Z"/>` + small), false},
		{"line and white", wrap(`<path d="M0 9H90"/><g fill="#fff">` + small + `</g>`), true},
		{"slanted line and white", wrap(`<path d="M0 0L90 90"/><g fill="#fff">` + small + `</g>`), true},
		{"straight curve and white", wrap(`<path d="M0 0C10 10 20 20 90 90"/><g fill="#fff">` + small + `</g>`), true},
		{"white line and white", wrap(`<g fill="#fff"><path d="M0 0L90 90"/>` + small + `</g>`), true},
		{
			"shape touching the viewBox and white",
			wrap(`<rect x="100" width="9" height="90"/><g fill="#fff">` + small + `</g>`), true,
		},
		{
			"shape touching below the viewBox and white",
			wrap(`<rect y="100" width="90" height="9"/><g fill="#fff">` + small + `</g>`), true,
		},
		{"line without white", wrap(`<path d="M0 9H90"/>` + small), false},
		{
			"white neighbor of white outside the viewBox",
			wrap(`<g fill="#fff">` + small + `<rect x="200" width="900" height="900"/></g>`), true,
		},
		{"white neighbor of white", wrap(`<g fill="#fff">` + small + `<rect width="900" height="900"/></g>`), false},
		{
			"white neighbor of shapes outside the viewBox",
			wrap(`<g fill="#fff">` + small + `<rect width="90" height="90"/></g><rect x="200" width="1" height="1"/>`), false,
		},
		{"larger neighbor", wrap(small + `<rect width="900" height="900"/>`), false},
		{"taller neighbor", wrap(small + `<rect y="-900" width="1" height="900"/>`), false},
		{"neighbor with a far first control point", wrap(small + `<path d="M5 5C900 5 5 5.5 5 5.5"/>`), false},
		{"neighbor with a far second control point", wrap(small + `<path d="M5 5C5 5 900 5 5 5.5"/>`), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := count(tt.in); (got == want) != tt.same {
				t.Errorf("%d points, circle alone has %d", got, want)
			}
		})
	}
}

func TestParseVisibility(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	with := func(attrs string) string { return wrap(`<path d="M0 0H1V1Z" ` + attrs + `/>`) }
	group := func(attrs, inner string) string { return wrap(`<g ` + attrs + `>` + inner + `</g>`) }
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"default fill", with(``), true},
		{"fill none", with(`fill="none"`), false},
		{"fill none with spaces", with(`fill=" None "`), false},
		{"transparent", with(`fill="transparent"`), false},
		{"hex alpha zero", with(`fill="#1230"`), false},
		{"long hex alpha zero", with(`fill="#12345600"`), false},
		{"hex alpha", with(`fill="#12345601"`), true},
		{"rgba alpha zero", with(`fill="rgba(1, 2, 3, 0)"`), false},
		{"rgba alpha zero with an invalid channel", with(`fill="rgba(1, 2, x, 0)"`), false},
		{"rgba alpha", with(`fill="rgba(1, 2, 3, .1)"`), true},
		{"rgb slash alpha zero", with(`fill="rgb(1 2 3 / 0%)"`), false},
		{"hsla alpha zero", with(`fill="hsla(1, 2%, 3%, 0)"`), false},
		{"display-p3 black", with(`fill="color(display-p3 0 0 0)"`), true},
		{"invalid fill is ignored", with(`fill="#12"`), true},
		{"unclosed function is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1,2,3"/>`), false},
		{"invalid name is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="a1"/>`), false},
		{"name with a hyphen", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="a-b"/>`), true},
		{"invalid channel is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1,2,x)"/>`), false},
		{"invalid alpha is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1 2 3 / x)"/>`), false},
		{"invalid alpha is not transparent", with(`fill="rgb(1 2 3 / x)"`), true},
		{"missing alpha is not transparent", with(`fill="rgb(1 2 3 /)"`), true},
		{"negative alpha", with(`fill="rgb(1 2 3 / -1)"`), false},
		{"four channels are ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1 2 3 4 / 1)"/>`), false},
		{"hex with other letters is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="#ggg"/>`), false},
		{"hex with five digits is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="#12345"/>`), false},
		{"hex with nine digits is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="#123456789"/>`), false},
		{"invalid fill inherits", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1,2)"/>`), false},
		{"empty fill inherits", group(`fill="none"`, `<path d="M0 0H1V1Z" fill=""/>`), false},
		{"inherited none", group(`fill="none"`, shape), false},
		{"overridden none", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="red"/>`), true},
		{"explicit inherit", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="inherit"/>`), false},
		{"unset inherits", group(`fill="none"`, `<path d="M0 0H1V1Z" style="fill:unset"/>`), false},
		{"revert-layer inherits", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="Revert-Layer"/>`), false},
		{"longer than a keyword", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="revert-layerX"/>`), true},
		{"revert inherits", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="revert"/>`), false},
		{
			"inherit in style beats attribute",
			group(`fill="none"`, `<path d="M0 0H1V1Z" fill="red" style="fill:inherit"/>`),
			false,
		},
		{"initial does not inherit", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="initial"/>`), true},
		{"root fill", `<svg fill="none">` + shape + `</svg>`, false},
		{"style beats attribute", with(`style="fill:none" fill="red"`), false},
		{"attribute loses to style", with(`fill="none" style="fill:red"`), true},
		{"style ignores invalid values", with(`fill="none" style="fill:#zz"`), false},
		{"last declaration wins", with(`style="fill:red;fill:none"`), false},
		{"important", with(`style="fill:none !important"`), false},
		{"upper case property", with(`style=" FILL : none ;"`), false},
		{"style with comments", with(`style="/* fill:red; */fill:none/* ; */;"`), false},
		{"unclosed comment", with(`style="fill:none;/*fill:red"`), false},
		{"semicolon in url", with(`style="font:url(a;fill:none;b)"`), true},
		{"semicolon in quotes", with(`style="font:'a;fill:none;';stroke:red"`), true},
		{"declaration after quotes", with(`style="font:'a;(';fill:none"`), false},
		{"unclosed quote", with(`style="fill:none;font:'a;fill:red"`), false},
		{"declaration without colon", with(`style=";;x;fill:none"`), false},
		{"declaration after a stray parenthesis", with(`style="font:a);fill:none"`), false},
		{"fill-opacity zero", with(`fill-opacity="0"`), false},
		{"fill-opacity zero percent", with(`fill-opacity="0%"`), false},
		{"fill-opacity", with(`fill-opacity="0.01"`), true},
		{"fill-opacity garbage", with(`fill-opacity="0x"`), true},
		{"fill-opacity is inherited", group(`fill-opacity="0"`, shape), false},
		{"opacity zero", with(`opacity="0"`), false},
		{"negative opacity", with(`opacity="-1"`), false},
		{"opacity", with(`opacity=".5"`), true},
		{"opacity zero of a group", group(`opacity="0"`, `<g opacity="1">`+shape+`</g>`), false},
		{"display none", with(`display="none"`), false},
		{"display none of a group", group(`style="display:None"`, `<g display="inline">`+shape+`</g>`), false},
		{"display block", with(`display="block"`), true},
		{"display table", with(`display="table"`), true},
		{"display in style beats attribute", with(`display="none" style="display:block"`), true},
		{"empty display is ignored", with(`display="none" style="display:"`), false},
		{"visibility hidden", with(`visibility="hidden"`), false},
		{"visibility collapse", with(`visibility="collapse"`), false},
		{"visibility in upper case", with(`visibility="HIDDEN"`), false},
		{"auto visibility inherits", group(`visibility="hidden"`, `<path d="M0 0H1V1Z" visibility="auto"/>`), false},
		{"zero visibility inherits", group(`visibility="hidden"`, `<path d="M0 0H1V1Z" visibility="zero"/>`), false},
		{"visibility is inherited", group(`visibility="hidden"`, shape), false},
		{"visible in hidden group", group(`visibility="hidden"`, `<path d="M0 0H1V1Z" visibility="visible"/>`), true},
		{"currentColor", with(`fill="currentColor"`), true},
		{"transparent currentColor", group(`color="transparent"`, `<path d="M0 0H1V1Z" fill="currentColor"/>`), false},
		{
			"color cannot be a reference",
			group(`color="transparent"`, `<g color="url(#a)" fill="currentColor">`+shape+`</g>`),
			false,
		},
		{
			"invalid color inherits",
			group(`color="transparent"`, `<g color="#12" fill="currentColor">`+shape+`</g>`),
			false,
		},
		{
			"color cannot be currentColor",
			group(`color="transparent"`, `<g color="currentColor" fill="currentColor">`+shape+`</g>`),
			false,
		},
		{"defs", wrap(`<defs>` + shape + `<g>` + shape + `</g></defs>`), false},
		{"symbol", wrap(`<symbol>` + shape + `</symbol>`), false},
		{"clipPath", wrap(`<clipPath>` + shape + `</clipPath>`), false},
		{"metadata", wrap(`<title>a</title><desc>` + shape + `</desc><metadata>` + shape + `</metadata>`), false},
		{"inside a shape", wrap(`<path>` + shape + `</path>`), false},
		{"foreign namespace", wrap(`<x:g xmlns:x="urn:x">` + shape + `</x:g>`), false},
		{"foreign default namespace", wrap(`<g xmlns="urn:x">` + shape + `</g>`), false},
		{"foreign namespace before svg in the alphabet", wrap(`<g xmlns="a">` + shape + `</g>`), false},
		{
			"prefix declared without a colon",
			wrap(`<g xmlnsx="http://www.w3.org/2000/svg"><x:path d="M0 0H1V1Z"/></g>`), false,
		},
		{"undeclared prefix", wrap(`<x:path d="M0 0H1V1Z"/>`), false},
		{"after a foreign element", wrap(`<x xmlns="urn:x"/>` + shape), true},
		{
			"another prefix for svg",
			wrap(`<x:g xmlns:x="http://www.w3.org/2000/svg">` + strings.Replace(shape, "path", "x:path", 1) + `</x:g>`),
			true,
		},
		{"prefixed root", `<svg:svg xmlns:svg="http://www.w3.org/2000/svg"><svg:path d="M0 0H1V1Z"/></svg:svg>`, true},
		{
			"unprefixed child of prefixed root",
			`<svg:svg xmlns:svg="http://www.w3.org/2000/svg">` + shape + `</svg:svg>`,
			false,
		},
		{"unrelated attribute like xmlns", wrap(`<g xmlnsx="urn:x" xmlns.y="urn:y">` + shape + `</g>`), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var wantErr error
			if !tt.want {
				wantErr = svg.ErrNoShapes
			}
			got, err := svg.Parse([]byte(tt.in))
			if !errors.Is(err, wantErr) {
				t.Errorf("err = %v, want %v", err, wantErr)
			}
			if got.Warnings == nil {
				t.Error("Warnings = nil, want an empty slice")
			}
		})
	}
}

func TestParseFillRule(t *testing.T) {
	t.Parallel()
	const ring2 = `d="M0 0H9V9H0ZM3 3H6V6H3Z"`
	tests := []struct {
		name string
		in   string
		want outline.FillRule
	}{
		{"default", `<path ` + ring2 + `/>`, outline.NonZero},
		{"evenodd", `<path fill-rule="evenodd" ` + ring2 + `/>`, outline.EvenOdd},
		{"style", `<path fill-rule="nonzero" style="fill-rule:EvenOdd" ` + ring2 + `/>`, outline.EvenOdd},
		{"inherited", `<g fill-rule="evenodd"><path ` + ring2 + `/></g>`, outline.EvenOdd},
		{"overridden", `<g fill-rule="evenodd"><path fill-rule="nonzero" ` + ring2 + `/></g>`, outline.NonZero},
		{"invalid", `<g fill-rule="evenodd"><path fill-rule="odd" ` + ring2 + `/></g>`, outline.EvenOdd},
		{"alternate is invalid", `<g fill-rule="evenodd"><path fill-rule="alternate" ` + ring2 + `/></g>`, outline.EvenOdd},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(tt.in)))
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Fills) != 1 || len(got.Fills[0].Rings) != 2 || got.Fills[0].Rule != tt.want {
				t.Errorf("fills = %v, want one fill with two rings and rule %d", got.Fills, tt.want)
			}
		})
	}
}

func TestParseViewBox(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	tests := []struct {
		name string
		in   string
		want *outline.Rect
	}{
		{"missing", `<svg width="10" height="10">` + shape + `</svg>`, nil},
		{
			"at the origin",
			`<svg viewBox="0 0 20 10">` + shape + `</svg>`,
			&outline.Rect{MinX: 0, MinY: -10, MaxX: 20, MaxY: 0},
		},
		{
			"moved",
			`<svg viewBox=" -1, 2,3 4 ">` + shape + `</svg>`,
			&outline.Rect{MinX: -1, MinY: -6, MaxX: 2, MaxY: -2},
		},
		{"no shapes", `<svg viewBox="0 0 2 1"/>`, &outline.Rect{MinX: 0, MinY: -1, MaxX: 2, MaxY: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(tt.in))
			if err != nil && !errors.Is(err, svg.ErrNoShapes) {
				t.Fatal(err)
			}
			if (got.ViewBox == nil) != (tt.want == nil) || (tt.want != nil && *got.ViewBox != *tt.want) {
				t.Errorf("ViewBox = %v, want %v", got.ViewBox, tt.want)
			}
		})
	}
}

func TestParseWarnings(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	geometry := []string{svg.WarnCSSGeometry}
	css := func(style string) string { return `<path style="` + style + `" d="M0 0H1V1Z"/>` }
	rotated := func(attrs string) string { return `<path transform="rotate(9)" ` + attrs + ` d="M0 0H1V1Z"/>` }
	fills := func(colors ...string) string {
		const start, end = `<path d="M0 0H1V1Z" fill="`, `"/>`
		return start + strings.Join(colors, end+start) + end
	}
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"nothing", shape, nil},
		{
			"same color",
			fills("#000", "black", "#000000", "rgb(0,0,0)", "RGB(0% 0% 0%)", "#000f") +
				fills("#00000080", "rgba(0,0,0,.5)", "#000 icc-color(a)"),
			nil,
		},
		{"same rounded color", fills("#ff8000", "rgb(255, 127.6, -3)", "rgb(300 50.2% 0)"), nil},
		{"same small channel", fills("#0f1000", "rgb(15,16,0)"), nil},
		{"same named color", fills("grey", "gray", "#808080"), nil},
		{"same default color", shape + fills("black", "currentColor"), nil},
		{"same unknown color", fills("tomato", "Tomato"), nil},
		{"same unknown color in upper case", fills("azure", "AZURE"), nil},
		{"same opaque hex", fills("#fff", "#ffffffff"), nil},
		{"same function color", fills("hsl(1, 2%, 3%)", "HSL(1 2% 3%)"), nil},
		{"two colors", fills("#000", "#0f0"), []string{svg.WarnMultipleColors}},
		{"white and a color", fills("#fff", "#000", "#fff", "#000"), nil},
		{"white only", fills("#fff", "#fefefe"), nil},
		{"white and two colors", fills("#fff", "#000", "#fff", "red"), []string{svg.WarnMultipleColors}},
		{"white and a gradient", fills("#fff", "url(#a)"), []string{svg.WarnPaintServer}},
		{"clipped white", `<g clip-path="url(#a)">` + fills("#fff") + `</g>`, []string{svg.WarnClip}},
		{"two colors, once", fills("#000", "#fff", "#000", "red"), []string{svg.WarnMultipleColors}},
		{"last digit differs", fills("#000000", "#000001"), []string{svg.WarnMultipleColors}},
		{"channels split differently", fills("lab(1 23 4)", "lab(12 3 4)"), []string{svg.WarnMultipleColors}},
		{
			"two function colors",
			fills("color(display-p3 0 0 0)", "color(display-p3 0 0 1)"),
			[]string{svg.WarnMultipleColors},
		},
		{"invisible color", fills("#000", "none", "#fff0") + `<path d="M0 0H9" fill="red"/>`, nil},
		{"style element", `<style>.a{fill:red}</style>` + shape, []string{svg.WarnStyleElement}},
		{"style element in defs", `<defs><style/><style/></defs>` + shape, []string{svg.WarnStyleElement}},
		{"foreign style element", `<x:style xmlns:x="urn:x"/>` + shape, nil},
		{"stroke only", `<path d="M0 0H1V1Z" fill="none" stroke="red"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"gradient stroke only", `<path d="M0 0H1V1Z" fill="none" stroke="url(#a)"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"stroke of an empty path", `<path d="" stroke="red"/>` + shape, nil},
		{"stroke with fill", `<path d="M0 0H1V1Z" stroke="red"/>`, nil},
		{"stroke of white", shape + `<path d="M0 0H1V1Z" fill="#fff" stroke="red"/>`, []string{svg.WarnStrokeOnly}},
		{"stroke of white below", `<path d="M0 0H1V1Z" fill="#fff" stroke="red"/>` + shape, []string{svg.WarnStrokeOnly}},
		{
			"gradient stroke of faint white",
			`<path d="M0 0H1V1Z" fill="#fff" fill-opacity=".1" stroke="url(#a)"/>` + shape, []string{svg.WarnStrokeOnly},
		},
		{"white stroke of white", `<path d="M0 0H1V1Z" fill="#fff" stroke="#f0f0f0"/>` + shape, nil},
		{"gray stroke of white", `<path d="M0 0H1V1Z" fill="#fff" stroke="#efefef"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"no stroke width of white", `<path d="M0 0H1V1Z" fill="#fff" stroke="red" stroke-width="0"/>` + shape, nil},
		{
			"stroke of white and one curve",
			`<path d="M0 0H1V1Z" fill="#fff" stroke="red"/><path d="M0 0C0 9 9 9 9 0"/>`, []string{svg.WarnStrokeOnly},
		},
		{"stroke of white only", `<path d="M0 0H1V1Z" fill="#fff" stroke="red"/>`, nil},
		{"stroke of white and a line", `<path d="M0 0H1V1Z" fill="#fff" stroke="red"/><path d="M0 0L9 9"/>`, nil},
		{
			"stroke of white and a color outside the viewBox",
			`<path d="M0 0H1V1Z" fill="#fff" stroke="red"/><path d="M200 0H201V1Z"/>`, nil,
		},
		{
			"stroke of white over a hidden shape",
			shape + `<rect width="9" height="9" fill="#fff" stroke="red"/>`, []string{svg.WarnStrokeOnly},
		},
		{"line", `<line x1="1" y1="2" x2="3" y2="4" stroke="red"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"line with a gradient stroke", `<path d="M0 0H9" stroke="url(#a)"/>` + shape, []string{svg.WarnStrokeOnly}},
		{"line without stroke", `<line x1="1" y1="2" x2="3" y2="4"/>` + shape, nil},
		{"stroke width zero", `<path d="M0 0H1V1Z" fill="none" stroke="red" stroke-width="0px"/>` + shape, nil},
		{
			"stroke width",
			`<path d="M0 0H1V1Z" fill="none" stroke="red" stroke-width=".1px"/>` + shape,
			[]string{svg.WarnStrokeOnly},
		},
		{"stroke opacity zero", `<path d="M0 0H1V1Z" fill="none" stroke="red" stroke-opacity="0"/>` + shape, nil},
		{"hidden stroke", `<path d="M0 0H1V1Z" fill="none" stroke="red" visibility="hidden"/>` + shape, nil},
		{"use", `<use href="#a"/><use href="#b"/>` + shape, []string{svg.WarnUse}},
		{"text", `<text>a<tspan>b</tspan></text>` + shape, []string{svg.WarnText}},
		{"image", `<image/>` + shape, []string{svg.WarnImage}},
		{
			"hidden use, text and image",
			`<g visibility="hidden"><use/><text/><image/></g><g display="none"><use/><text/><image/></g>` + shape,
			nil,
		},
		{"unused use, text and image", `<defs><use/><text/><image/></defs>` + shape, nil},
		{"clip path", `<path clip-path="url(#a)" d="M0 0H1V1Z"/>`, []string{svg.WarnClip}},
		{"clip path of a group", `<g style="clip-path:url(#a)"><g>` + shape + `</g></g>`, []string{svg.WarnClip}},
		{"mask", `<g mask="url(#a)">` + shape + `</g>`, []string{svg.WarnClip}},
		{"no clip path or mask", `<g mask="none" clip-path="None">` + shape + `</g>`, nil},
		{"clip path by a shape", `<g clip-path="inset(5%)">` + shape + `</g>`, []string{svg.WarnClip}},
		{"clip path canceled in style", `<g clip-path="url(#a)" style="clip-path:none">` + shape + `</g>`, nil},
		{"empty clip path", `<g clip-path="">` + shape + `</g>`, nil},
		{"clip path without shapes", `<g clip-path="url(#a)"/>` + shape, nil},
		{"gradient", fills("URL(#a)"), []string{svg.WarnPaintServer}},
		{"unused gradient", `<defs><linearGradient id="a"><stop/></linearGradient></defs>` + shape, nil},
		{"nested svg", `<svg x="1">` + shape + `</svg>`, []string{svg.WarnNestedSVG}},
		{"entity in style", `<path style="&amp;a;&st0;" d="M0 0H1V1Z"/>`, []string{svg.WarnEntity}},
		{"entity in fill", `<path fill="&c;" d="M0 0H1V1Z"/>`, []string{svg.WarnEntity}},
		{"entity of a group", `<g style="&st0;">` + shape + `</g>` + shape, []string{svg.WarnEntity}},
		{"entity of an unfilled shape", `<path fill="none" style="&st0;" d="M0 0H1V1Z"/>` + shape, []string{svg.WarnEntity}},
		{"entity in other attributes", `<path id="&c;" class="&st0;" d="M0 0H1V1Z"/>`, nil},
		{"entity of an empty group", `<g style="&st0;"/>` + shape, nil},
		{"entity in defs", `<defs style="&st0;"><path style="&st0;" d="M0 0H1V1Z"/></defs>` + shape, nil},
		{"entity of hidden shapes", `<g style="&st0;"><path visibility="hidden"/><path display="none"/></g>` + shape, nil},
		{"entity as content", `<g>a &lt; &#38; & b &shape;</g>` + shape, []string{svg.WarnEntity}},
		{"entity before a comment", `&shape;<!-- a -->` + shape, []string{svg.WarnEntity}},
		{"references in content", `<g>&amp;&lt;&gt;&quot;&apos;&#65;&#x41; &; & a; &a</g>` + shape, nil},
		{"entity in CDATA", `<![CDATA[&a;]]>` + shape, nil},
		{
			"entity in undrawn content",
			`<title>&a;</title><defs>&a;<g>&a;</g></defs><g display="none">&a;</g><path>&a;</path>` + shape, nil,
		},
		{"entity in text", `<text>&a;</text>` + shape, []string{svg.WarnText}},
		{"escaped ampersand is not an entity", `<path style="&amp;st0;" d="M0 0H1V1Z"/>`, nil},
		{"css transform", css("transform:translate(5px,5px)"), geometry},
		{"css transform of a group", `<g style="Rotate:9deg">` + shape + `</g>` + shape, geometry},
		{"css transform of a nested group", `<g style="scale:2"><g>` + shape + `</g></g>`, geometry},
		{"css translate", css("translate:5px"), geometry},
		{"css transform cancels the attribute", rotated(`style="transform:none"`), geometry},
		{"css transform none", css("transform:rotate(9deg);transform: None;translate:none;rotate:none;scale:none"), nil},
		{"last css transform wins", css("transform:none;transform:rotate(9deg)"), geometry},
		{"empty css transform", css("transform:"), nil},
		{"css path", css("d:none"), geometry},
		{"css size without attributes", `<rect style="width:10px;height:10px"/>` + shape, geometry},
		{"css x", `<rect width="1" height="1" style="x:1px"/>`, geometry},
		{"css y and radii of a rect", `<rect width="1" height="1" style="y:1px"/>`, geometry},
		{"css circle", `<circle r="1" style="cx:1px"/>`, geometry},
		{"css circle radius", `<circle style="r:1px"/>` + shape, geometry},
		{"css ellipse", `<ellipse rx="1" ry="1" style="cy:1px"/>`, geometry},
		{"css size of other elements", `<g style="x:1px;width:9px">` + shape + `</g>` + css("width:9px"), nil},
		{"transform-origin", rotated(`transform-origin="50 50"`), geometry},
		{"transform-origin in style", rotated(`transform-origin="0" style="transform-origin:center"`), geometry},
		{
			"transform-origin of a group",
			`<g transform="scale(2)" transform-origin="0 1px">` + shape + `</g>`, geometry,
		},
		{"transform-origin at zero", rotated(`transform-origin="5" style="transform-origin: 0px 0%"`), nil},
		{"transform-origin without transform", `<path transform-origin="5 5" d="M0 0H1V1Z"/>`, nil},
		{"transform-origin of a move", `<path transform="translate(1 2)" transform-origin="5" d="M0 0H1V1Z"/>`, nil},
		{"css transform of an unfilled shape", `<path fill="none" style="scale:2" d="M0 0H1V1Z"/>` + shape, nil},
		{"css transform in defs", `<defs>` + css("scale:2") + `</defs>` + shape, nil},
		{"unknown elements", `<sodipodi:namedview xmlns:sodipodi="urn:x"/><filter/>` + shape, nil},
		{
			"in order of appearance",
			`<image/><text/><use/><style/>` + fills("url(#a)", "red"),
			[]string{
				svg.WarnImage, svg.WarnText, svg.WarnUse, svg.WarnStyleElement, svg.WarnPaintServer, svg.WarnMultipleColors,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(tt.in)))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, tt.want)
			}
		})
	}
}

// 画面が文言に置き換えるときの鍵なので、変えると画面も直すことになる
func TestParseWarningCodes(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	tests := []struct {
		want string
		in   string
	}{
		{"svg_multiple_colors", wrap(shape + `<path d="M0 0H1V1Z" fill="red"/>`)},
		{"svg_style_element", wrap(`<style/>` + shape)},
		{"svg_stroke_only", wrap(`<path d="M0 0H9" stroke="red"/>` + shape)},
		{"svg_use", wrap(`<use/>` + shape)},
		{"svg_clip", wrap(`<g clip-path="url(#a)">` + shape + `</g>`)},
		{"svg_text", wrap(`<text/>` + shape)},
		{"svg_image", wrap(`<image/>` + shape)},
		{"svg_image_too_large", drawImages(shape + `<image href="` + sized(1<<13, 1<<13) + `"/>`)},
		{"svg_image_tones", drawImages(`<image href="` + uri(pixels("oo", "#o")) + `"/>` + shape)},
		{"svg_paint_server", wrap(`<path d="M0 0H1V1Z" fill="url(#a)"/>`)},
		{"svg_nested_svg", wrap(`<svg/>` + shape)},
		{"svg_entity", wrap(`&a;` + shape)},
		{"svg_root_transform", `<svg transform="scale(2)">` + shape + `</svg>`},
		{"svg_css_geometry", wrap(`<g style="scale:2">` + shape + `</g>`)},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{tt.want}; !slices.Equal(got.Warnings, want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, want)
			}
		})
	}
}

// 先に描いた黒を切り抜く塗り（白）になる色。境目は RGB の最小の成分が 240
func TestParseCutout(t *testing.T) {
	t.Parallel()
	tests := []struct {
		color string
		want  bool
	}{
		{"#fff", true},
		{"white", true},
		{"#fefefe", true},
		{"#f8f8f8", true},
		{"#f1f1f1", true},
		{"#f0f0f0", true},
		{"#efefef", false},
		{"#dddddd", false},
		{"#808080", false},
		{"#000", false},
		{"#efffff", false},
		{"#ffefff", false},
		{"#ffffef", false},
		{"#ff0", false},
		{"#ffffff80", true},
		{"#ffffff7f", false},
		{"#ffffff01", false},
		{"rgb(240 240 240)", true},
		{"rgb(239 240 240)", false},
		{"rgba(255, 255, 255, .5)", true},
		{"rgba(255, 255, 255, .49)", false},
		{"rgba(255, 255, 255, .1)", false},
		{"currentColor", false},
		{"url(#a)", false},
		{"tomato", false},
		{"gainsboro", false},
		{"snow", true},
		{"ghostwhite", true},
		{"whitesmoke", true},
		{"mintcream", true},
		{"ivory", true},
		{"floralwhite", true},
		{"lavenderblush", true},
		{"honeydew", true},
		{"azure", true},
		{"aliceblue", true},
		{"color(display-p3 1 1 1)", true},
		{"color(display-p3 1 1 1 / 0.5)", true},
		{"color(srgb 100% 100% 94%)", true},
		// 0.9392 × 255 = 239.496、0.9393 × 255 = 239.52
		{"color(srgb 1 1 0.9393)", true},
		{"color(srgb 1 0.9392 1)", false},
		{"color(srgb 0.9392 1 1)", false},
		{"color(srgb 2 2 2)", true},
		{"color(srgb 1 1)", false},
		{"color(srgb none 1 1)", false},
		{"color(xyz 1 1 1)", false},
		{"color()", false},
		{"lab(100 0 0)", false},
		{"hsl(0, 0%, 100%)", true},
		{"hsla(0, 0%, 100%, 0.5)", true},
		{"hsl(120deg 0 100)", true},
		{"hsl(0 0% 94%)", true},
		{"hsl(0 0% 93%)", false},
		// 最小の成分は 0.97 - s × 0.03
		{"hsl(0 100% 97%)", true},
		{"hsl(0 100% 96%)", false},
		{"hsl(0 0% 96%)", true},
		{"hsl(0 100% 50%)", false},
		{"hsl(0 100% 10%)", false},
		// 彩度と明度は 0〜100% に丸める
		{"hsl(0 -50% 90%)", false},
		{"hsl(0 -50% 95%)", true},
		{"hsl(0 200% 97%)", true},
		{"hsl(0 200% 96%)", false},
		{"hsl(0 100% 150%)", true},
		{"hsl(0 -100% -100%)", false},
		{"hsl(0 none 100%)", false},
		{"hsl(0 0% none)", false},
	}
	for _, tt := range tests {
		t.Run(tt.color, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(`<path d="M0 0H9V9Z"/><path d="M0 0H1V1Z" fill="` + tt.color + `"/>`)))
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Fills) != 2 || got.Fills[1].Cutout != tt.want {
				t.Errorf("fills = %v, want two and Cutout %t for the last", got.Fills, tt.want)
			}
		})
	}
}

func TestParseTolerance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body string
		curved     bool
	}{
		{"lines", `<path d="M0 0H85V9Z"/>`, false},
		{"curve in the last part", `<path d="M0 0H85V9ZM0 0H85V9C85 9 0 9 0 0"/>`, true},
		{"circle", `<circle cx="50" cy="50" r="42.5"/>`, true},
		{"next to a curve outside the viewBox", `<circle cx="50" cy="50" r="42.5"/><circle cx="900" cy="50" r="99"/>`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(tt.body)))
			if err != nil {
				t.Fatal(err)
			}
			want := 0.0
			if tt.curved {
				want = 85 * 0.01 / 170
			}
			if len(got.Fills) == 0 || math.Abs(got.Fills[0].Tolerance-want) > 1e-12 {
				t.Errorf("fills = %v, want Tolerance %g for the first", got.Fills, want)
			}
		})
	}
}

// 薄い白は、何も切り抜かないよう最初に描いたことにする
func TestParseFaintWhite(t *testing.T) {
	t.Parallel()
	const black, d = `<path d="M0 0H9V9Z"/>`, ` d="M0 0H1V1Z"/>`
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"opaque", `<path fill="#fff"` + d, false},
		{"fill-opacity at the limit", `<path fill="#fff" fill-opacity=".5"` + d, false},
		{"fill-opacity below the limit", `<path fill="#fff" fill-opacity=".499"` + d, true},
		{"fill-opacity in percent", `<path fill="#fff" fill-opacity="50%"` + d, false},
		{"lower fill-opacity in percent", `<path fill="#fff" fill-opacity="49%"` + d, true},
		{"opacity at the limit", `<path fill="#fff" opacity=".5"` + d, false},
		{"opacity below the limit", `<path fill="#fff" opacity=".499"` + d, true},
		{"product above the limit", `<path fill="#fff" opacity=".71" fill-opacity=".71"` + d, false},
		{"product below the limit", `<path fill="#fff" opacity=".7" fill-opacity=".7"` + d, true},
		{"product with the alpha", `<path fill="rgba(255,255,255,.7)" fill-opacity=".7"` + d, true},
		{"product with the group", `<g opacity=".7"><g><path fill="#fff" opacity=".7"` + d + `</g></g>`, true},
		{"group does not stay", `<g opacity=".1"/><path fill="#fff"` + d, false},
		{"above one", `<path fill="#fff" opacity="3" fill-opacity=".4"` + d, true},
		{"alpha above one", `<path fill="rgba(255,255,255,3)" fill-opacity=".4"` + d, true},
		{"display-p3", `<path fill="color(display-p3 1 1 1 / .4)"` + d, true},
		{"currentColor", `<path color="#ffffff66" fill="currentColor"` + d, true},
		{"not white", `<path fill="#000" opacity=".1"` + d, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(black + tt.in)))
			if err != nil {
				t.Fatal(err)
			}
			// 黒は x が 9 まで、もう一方は 1 まである
			if len(got.Fills) != 2 || (got.Fills[0].Rings[0][1].X == 1) != tt.want || got.Fills[0].Cutout != tt.want {
				t.Errorf("fills = %v, want the small one first: %t", got.Fills, tt.want)
			}
		})
	}
}

func TestParseNamedColors(t *testing.T) {
	t.Parallel()
	for name, hex := range map[string]string{
		"black": "#000", "silver": "#c0c0c0", "gray": "#808080", "grey": "#808080", "white": "#fff", "maroon": "#800000",
		"red": "#f00", "purple": "#800080", "fuchsia": "#f0f", "green": "#008000", "lime": "#0f0", "olive": "#808000",
		"yellow": "#ff0", "navy": "#000080", "blue": "#00f", "teal": "#008080", "aqua": "#0ff", "orange": "#ffa500",
	} {
		in := wrap(`<path d="M0 0H1V1Z" fill="` + hex + `"/><path d="M0 0H1V1Z" fill="` + name + `"/>`)
		got, err := svg.Parse([]byte(in))
		if err != nil || len(got.Warnings) > 0 {
			t.Errorf("%s and %s: warnings = %v, err = %v", name, hex, got.Warnings, err)
		}
	}
}

func TestParseNoShapesKeepsWarnings(t *testing.T) {
	t.Parallel()
	got, err := svg.Parse([]byte(wrap(`<text>a</text><path d="M0 0H9" stroke="red"/>`)))
	if !errors.Is(err, svg.ErrNoShapes) {
		t.Errorf("err = %v, want ErrNoShapes", err)
	}
	if want := []string{svg.WarnText, svg.WarnStrokeOnly}; !slices.Equal(got.Warnings, want) {
		t.Errorf("Warnings = %v, want %v", got.Warnings, want)
	}
	if got.ViewBox == nil {
		t.Error("ViewBox = nil")
	}
}

// 長い色はないものとして扱う
func TestParseLongColor(t *testing.T) {
	t.Parallel()
	color := func(n int) string { return "x(" + strings.Repeat("1", n-len("x()")) + ")" }
	tests := []struct {
		name string
		size int
		want []string
	}{
		{"at the limit", 128, []string{svg.WarnMultipleColors}},
		{"over the limit", 129, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(`<path d="M0 0H1V1Z"/><path d="M0 0H1V1Z" fill="` + color(tt.size) + `"/>`)))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, tt.want)
			}
		})
	}
}

// どこから描き始めても比べられるよう、p から始まる輪にする
func startAt(r outline.Ring, p outline.Point) outline.Ring {
	i := slices.IndexFunc(r, func(q outline.Point) bool { return near(p, q) })
	if i < 0 {
		return r
	}
	return slices.Concat(r[i:], r[:i])
}

// 書き出す道具の癖をまねた自作のもの。どれも同じ「四角に丸い穴」と四角を描く
func TestParseExports(t *testing.T) {
	t.Parallel()
	tests := []struct {
		file string
		want []string
	}{
		{"illustrator.svg", []string{svg.WarnStyleElement}},
		{"inkscape.svg", nil},
		{"figma.svg", []string{svg.WarnClip, svg.WarnMultipleColors}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(filepath.Join("testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			got, err := svg.Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, tt.want)
			}
			if got.ViewBox == nil || *got.ViewBox != (outline.Rect{MinX: 0, MinY: -100, MaxX: 200, MaxY: 0}) {
				t.Errorf("ViewBox = %v", got.ViewBox)
			}
			if len(got.Fills) != 2 || len(got.Fills[0].Rings) != 2 || got.Fills[0].Rule != outline.EvenOdd {
				t.Fatalf("fills = %v, want a holed fill and a plain one", got.Fills)
			}
			checkCurve(t, got.Fills[0].Rings[1], curve{off: circleOff(50, 20), area: math.Pi * 400}, 170)
			plain := ring(120, 30, 180, 30, 180, 70, 120, 70)
			checkRings(t, []outline.Ring{got.Fills[0].Rings[0], startAt(got.Fills[1].Rings[0], plain[0])}, []outline.Ring{
				ring(10, 10, 90, 10, 90, 90, 10, 90), plain,
			})
		})
	}
}
