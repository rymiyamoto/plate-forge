package svg_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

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
