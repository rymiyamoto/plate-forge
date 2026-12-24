package params_test

import (
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

func TestColorChange(t *testing.T) {
	t.Parallel()
	const (
		off   = params.WarnBaseOffLayers
		below = params.WarnBaseBelowFirstLayer
		thin  = params.WarnRaiseBelowLayer
	)
	tests := []struct {
		name                      string
		base, first, layer, raise float64
		wantTop, wantPitch        int64
		wantWarn                  []string
	}{
		{name: "default", base: 2.6, first: 0.2, layer: 0.2, raise: 1.6, wantTop: 2800, wantPitch: 200},
		{name: "thicker first layer", base: 2.68, first: 0.28, layer: 0.2, raise: 1.6, wantTop: 2880, wantPitch: 200},
		{name: "thinner first layer", base: 2.6, first: 0.2, layer: 0.3, raise: 1.6, wantTop: 2900, wantPitch: 300},
		{name: "odd pitch", base: 0.35, first: 0.1, layer: 0.125, raise: 1.6, wantTop: 475, wantPitch: 125},
		{name: "smallest layers", base: 0.1, first: 0.05, layer: 0.05, raise: 0.1, wantTop: 150, wantPitch: 50},
		{name: "largest", base: 1000, first: 1, layer: 1, raise: 1000, wantTop: 1_001_000, wantPitch: 1000},
		// 切り捨てると 2.01 が 2009 µm になる
		{name: "rounded to a micrometre", base: 2.01, first: 0.21, layer: 0.2, raise: 1.6, wantTop: 2210, wantPitch: 200},
		{
			name: "just below the middle of a layer", base: 2.499, first: 0.2, layer: 0.2, raise: 1.6,
			wantTop: 2600, wantPitch: 200, wantWarn: []string{off},
		},
		// 中央の高さがちょうど土台の厚さの層は、まだ土台とみなす
		{
			name: "at the middle of a layer", base: 2.5, first: 0.2, layer: 0.2, raise: 1.6,
			wantTop: 2800, wantPitch: 200, wantWarn: []string{off},
		},
		{
			name: "just above the middle of a layer", base: 2.501, first: 0.2, layer: 0.2, raise: 1.6,
			wantTop: 2800, wantPitch: 200, wantWarn: []string{off},
		},
		{
			name: "just below a layer", base: 2.599, first: 0.2, layer: 0.2, raise: 1.6,
			wantTop: 2800, wantPitch: 200, wantWarn: []string{off},
		},
		{
			name: "just above a layer", base: 2.601, first: 0.2, layer: 0.2, raise: 1.6,
			wantTop: 2800, wantPitch: 200, wantWarn: []string{off},
		},
		{
			name: "just below the first layer", base: 0.199, first: 0.2, layer: 0.2, raise: 1.6,
			wantTop: 400, wantPitch: 200, wantWarn: []string{below},
		},
		{name: "only the first layer", base: 0.2, first: 0.2, layer: 0.2, raise: 1.6, wantTop: 400, wantPitch: 200},
		{
			name: "just above the first layer", base: 0.201, first: 0.2, layer: 0.2, raise: 1.6,
			wantTop: 400, wantPitch: 200, wantWarn: []string{off},
		},
		// 初層は 2 色目にしない
		{
			name: "far below the first layer", base: 0.1, first: 1, layer: 0.05, raise: 1.6,
			wantTop: 1050, wantPitch: 50, wantWarn: []string{below},
		},
		{
			name: "raise just below a layer", base: 2.6, first: 0.2, layer: 0.2, raise: 0.199,
			wantTop: 2800, wantPitch: 200, wantWarn: []string{thin},
		},
		{name: "raise of one layer", base: 2.6, first: 0.2, layer: 0.2, raise: 0.2, wantTop: 2800, wantPitch: 200},
		{name: "raise just above a layer", base: 2.6, first: 0.2, layer: 0.2, raise: 0.201, wantTop: 2800, wantPitch: 200},
		{
			name: "both", base: 2.7, first: 0.2, layer: 0.2, raise: 0.1,
			wantTop: 3000, wantPitch: 200, wantWarn: []string{off, thin},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.BaseMM, p.FirstLayerMM, p.LayerMM, p.RaiseMM = tt.base, tt.first, tt.layer, tt.raise
			got, warns := p.ColorChange()
			if want := (params.ColorChange{TopUM: tt.wantTop, PitchUM: tt.wantPitch}); got != want {
				t.Errorf("ColorChange() = %+v, want %+v", got, want)
			}
			if !slices.Equal(warns, tt.wantWarn) {
				t.Errorf("ColorChange() warnings = %v, want %v", warns, tt.wantWarn)
			}
		})
	}
}

func TestTopMM(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		top  int64
		want float64
	}{
		{name: "smallest", top: 1, want: 0.001},
		{name: "default", top: 2800, want: 2.8},
		{name: "whole", top: 3000, want: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := (params.ColorChange{TopUM: tt.top}).TopMM(); got != tt.want {
				t.Errorf("TopMM() = %g, want %g", got, tt.want)
			}
		})
	}
}
