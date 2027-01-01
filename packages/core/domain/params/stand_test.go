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

func TestValidateTab(t *testing.T) {
	t.Parallel()
	tabbed := func(base, raise float64) func(*params.Params) {
		return func(p *params.Params) { p.Tab, p.BaseMM, p.RaiseMM = true, base, raise }
	}
	checkValidate(t, []validateCase{
		{name: "tab", mod: func(p *params.Params) { p.Tab = true }},
		{
			name:     "tab too loose by 0.1 mm",
			mod:      tabbed(2.3, 1.6),
			wantWarn: []string{params.WarnBaseTooThin, params.WarnTabTooLoose},
		},
		{
			name:     "tab too loose by 1 µm",
			mod:      tabbed(2.399, 1.6),
			wantWarn: []string{params.WarnBaseTooThin, params.WarnTabTooLoose},
		},
		{
			name:     "tab rounds down to too loose",
			mod:      tabbed(2.3994, 1.6),
			wantWarn: []string{params.WarnBaseTooThin, params.WarnTabTooLoose},
		},
		{
			name:     "tab rounds up to the loosest",
			mod:      tabbed(2.3996, 1.6),
			wantWarn: []string{params.WarnBaseTooThin},
		},
		{name: "loosest tab", mod: tabbed(2.4, 1.6)},
		{name: "tab in middle", mod: tabbed(2.8, 1.6)},
		{name: "tightest tab", mod: tabbed(3.2, 1.6), wantWarn: []string{params.WarnBaseTooThick}},
		{
			name:     "tab rounds down to the tightest",
			mod:      tabbed(3.2004, 1.6),
			wantWarn: []string{params.WarnBaseTooThick},
		},
		{
			name:     "tab rounds up to too thick",
			mod:      tabbed(3.2006, 1.6),
			wantWarn: []string{params.WarnBaseTooThick, params.WarnTabTooThick},
		},
		{
			name:     "tab too thick by 1 µm",
			mod:      tabbed(3.201, 1.6),
			wantWarn: []string{params.WarnBaseTooThick, params.WarnTabTooThick},
		},
		{
			name:     "tab too thick by 0.1 mm",
			mod:      tabbed(3.3, 1.6),
			wantWarn: []string{params.WarnBaseTooThick, params.WarnTabTooThick},
		},
		// 盛り上げはタブの厚さに入らない
		{name: "tab without raise", mod: tabbed(2.4, 0)},
		{name: "tab with the highest raise", mod: tabbed(2.4, 1000)},
		{
			name:     "loose tab with a raise that would fill the slot",
			mod:      tabbed(2.3, 0.5),
			wantWarn: []string{params.WarnBaseTooThin, params.WarnTabTooLoose},
		},
		{
			name:     "thick tab without raise",
			mod:      tabbed(3.3, 0),
			wantWarn: []string{params.WarnBaseTooThick, params.WarnTabTooThick},
		},
	})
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
