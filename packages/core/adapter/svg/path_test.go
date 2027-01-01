package svg_test

import (
	"errors"
	"math"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 値の範囲の端。落ちずに、座標が有限のままであることだけを見る
func TestParseExtremeNumbers(t *testing.T) {
	t.Parallel()
	for _, d := range []string{
		"M0 0A1e9 1e9 0 1 1 1e-300 0V1",
		"M0 0A1e-300 1e-300 0 1 1 1 0V1",
		"M0 0A1e-3 1e5 45 1 0 1e-3 1V1",
		"M0 0A1 1 1e9 0 1 5e-324 5e-324V1H1",
		"M0 0C1e-320 1e-320 0 1e-320 1e-320 0V1e-320",
		"M0 0C0 0 0 0 0 0C0 0 0 0 0 0Z",
		"M0 0C5e-324 0 1e-323 0 1.5e-323 0V5e-324H0",
		"M0 0C0 5e-324 5e-324 1e-323 5e-324 1.5e-323H0",
	} {
		got, err := svg.Parse([]byte(path(d)))
		if err != nil && !errors.Is(err, svg.ErrNoShapes) {
			t.Errorf("%s: %v", d, err)
		}
		checkDrawing(t, got)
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
