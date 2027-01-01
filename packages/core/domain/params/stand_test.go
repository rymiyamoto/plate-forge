package params_test

import (
	"math"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

// タブと台座は別々に刷って差すので、片方だけ変わらないように固定する
func TestStandSizes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		got, want float64
	}{
		{name: "tab width", got: params.TabWidthMM, want: 80},
		{name: "tab length", got: params.TabLengthMM, want: 10},
		{name: "slot length", got: params.SlotLengthMM, want: 81},
		{name: "slot width", got: params.SlotWidthMM, want: 3.4},
		{name: "slot depth", got: params.SlotDepthMM, want: 10.2},
		{name: "slot tilt", got: params.SlotTiltDeg, want: 12},
		{name: "stand height", got: params.StandHeightMM, want: 12.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.got != tt.want {
				t.Errorf("got %g, want %g", tt.got, tt.want)
			}
		})
	}
}

func TestStandBack(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		height, want float64
	}{
		{name: "lowest", height: 0.1, want: 28},
		{name: "default", height: 100, want: 28},
		{name: "tallest with the shortest stand", height: 112, want: 28},
		{name: "lowest that lengthens the stand", height: 112.1, want: 28.025},
		{name: "just below the bed limit", height: 169, want: 42.25},
		{name: "tallest that fits the bed", height: 170, want: 42.5},
		{name: "just above the bed limit", height: 171, want: 42.5},
		{name: "tallest", height: 1000, want: 42.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := (params.Params{HeightMM: tt.height}).StandBackMM(); math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("StandBackMM() = %g, want %g", got, tt.want)
			}
		})
	}
}
