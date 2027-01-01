package svg_test

import (
	"math"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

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
