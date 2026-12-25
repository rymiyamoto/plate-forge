package outline_test

import (
	"math"
	"reflect"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func TestPlaceUpTo(t *testing.T) {
	t.Parallel()
	// 幅 4、高さ 2
	wide := one(outline.NonZero, rect(1, 1, 5, 3))
	tests := []struct {
		name          string
		fills         []outline.Fill
		scale         float64
		width, height float64
		want          float64
		bounds        [4]int64
	}{
		{
			name: "loose", fills: wide, scale: 5, width: 100, height: 100, want: 5,
			bounds: [4]int64{-10000, -5000, 10000, 5000},
		},
		{
			name: "twice the width", fills: wide, scale: 5, width: 40, height: 1000, want: 5,
			bounds: [4]int64{-10000, -5000, 10000, 5000},
		},
		{
			name: "twice the height", fills: wide, scale: 5, width: 1000, height: 20, want: 5,
			bounds: [4]int64{-10000, -5000, 10000, 5000},
		},
		{
			name: "exact width", fills: wide, scale: 5, width: 20, height: 100, want: 5,
			bounds: [4]int64{-10000, -5000, 10000, 5000},
		},
		{
			name: "exact height", fills: wide, scale: 5, width: 100, height: 10, want: 5,
			bounds: [4]int64{-10000, -5000, 10000, 5000},
		},
		{
			name: "too wide by the smallest step", fills: wide, scale: 5, width: 19.998, height: 100, want: 4.9995,
			bounds: [4]int64{-9999, -5000, 9999, 5000},
		},
		{
			name: "too tall by the smallest step", fills: wide, scale: 5, width: 100, height: 9.998, want: 4.999,
			bounds: [4]int64{-9998, -4999, 9998, 4999},
		},
		{
			name: "half the width", fills: wide, scale: 5, width: 10, height: 9, want: 2.5,
			bounds: [4]int64{-5000, -2500, 5000, 2500},
		},
		{
			name: "half the height", fills: wide, scale: 5, width: 19, height: 5, want: 2.5,
			bounds: [4]int64{-5000, -2500, 5000, 2500},
		},
		{
			name: "far from the origin", scale: 0.01, width: 100, height: 100, want: 0.01,
			fills: one(outline.NonZero, rect(1e6, 1e6, 1e6+1000, 1e6+200)), bounds: [4]int64{-5000, -1000, 5000, 1000},
		},
		{
			name: "with a hole", scale: 1, width: 100, height: 100, want: 1,
			fills: one(outline.EvenOdd, rect(0, 0, 8, 8), rect(1, 1, 7, 7)), bounds: [4]int64{-4000, -4000, 4000, 4000},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, got, err := outline.PlaceUpTo(tt.fills, tt.scale, tt.width, tt.height)
			if err != nil {
				t.Fatal(err)
			}
			checkSeparate(t, region)
			// 縮めていなければ、渡した値そのもの
			if math.Abs(got-tt.want) > 1e-6 || (tt.want == tt.scale && got != tt.scale) {
				t.Errorf("scale = %g, want %g", got, tt.want)
			}
			if b := bounds(region); b != tt.bounds {
				t.Errorf("bounds = %v, want %v", b, tt.bounds)
			}
		})
	}
}

func TestPlaceUpToError(t *testing.T) {
	t.Parallel()
	square := one(outline.NonZero, rect(0, 0, 1, 1))
	tests := []struct {
		name  string
		fills []outline.Fill
		scale float64
		size  float64
		want  string
	}{
		{name: "zero scale", fills: square, scale: 0, size: 1, want: "scale must be positive"},
		{name: "negative scale", fills: square, scale: -1, size: 1, want: "scale must be positive"},
		{name: "NaN scale", fills: square, scale: math.NaN(), size: 1, want: "scale must be positive"},
		{
			name: "no room", fills: square, scale: 1, size: 0,
			want: "size to fit must be positive and at most twice the grid limit",
		},
		{name: "no fills", scale: 1, size: 1, want: outline.ErrNoArea.Error()},
		{name: "smaller than the grid", fills: square, scale: 0.0004, size: 1, want: outline.ErrNoArea.Error()},
		{
			name: "not finite", fills: one(outline.NonZero, rect(0, 0, 1, math.Inf(1))), scale: 1, size: 1,
			want: "outline has a coordinate that is not finite",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region, scale, err := outline.PlaceUpTo(tt.fills, tt.scale, tt.size, tt.size)
			if err == nil || err.Error() != tt.want {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
			if region != nil || scale != 0 {
				t.Errorf("PlaceUpTo() = %v, %g with error, want nothing", region, scale)
			}
		})
	}
}

func TestRegionShiftY(t *testing.T) {
	t.Parallel()
	raised := func(lo, hi, dy int64) []grid {
		return []grid{{X: lo, Y: lo + dy}, {X: hi, Y: lo + dy}, {X: hi, Y: hi + dy}, {X: lo, Y: hi + dy}}
	}
	region := outline.Region{
		{Outer: raised(0, 10, 0), Holes: [][]grid{raised(2, 3, 0), raised(5, 6, 0)}},
		{Outer: raised(-20, -15, 0)},
	}
	tests := []struct {
		name   string
		region outline.Region
		dy     int64
		want   outline.Region
		bounds outline.GridRect
	}{
		{name: "empty", region: outline.Region{}, dy: 5, want: outline.Region{}},
		{
			name: "stay", region: region, dy: 0, want: region,
			bounds: outline.GridRect{Min: grid{X: -20, Y: -20}, Max: grid{X: 10, Y: 10}},
		},
		{
			name: "up", region: region, dy: 7,
			want: outline.Region{
				{Outer: raised(0, 10, 7), Holes: [][]grid{raised(2, 3, 7), raised(5, 6, 7)}},
				{Outer: raised(-20, -15, 7)},
			},
			bounds: outline.GridRect{Min: grid{X: -20, Y: -13}, Max: grid{X: 10, Y: 17}},
		},
		{
			name: "down", region: region[1:], dy: -1, want: outline.Region{{Outer: raised(-20, -15, -1)}},
			bounds: outline.GridRect{Min: grid{X: -20, Y: -21}, Max: grid{X: -15, Y: -16}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := tt.region.ShiftY(tt.dy)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ShiftY(%d) = %v, want %v", tt.dy, got, tt.want)
			}
			if b := got.Bounds(); b != tt.bounds {
				t.Errorf("Bounds() = %v, want %v", b, tt.bounds)
			}
		})
	}
}
