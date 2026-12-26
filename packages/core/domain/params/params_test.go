package params_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

func TestValidate(t *testing.T) {
	t.Parallel()
	nan, inf := math.NaN(), math.Inf(1)
	below := func(v float64) float64 { return math.Nextafter(v, math.Inf(-1)) }
	above := func(v float64) float64 { return math.Nextafter(v, math.Inf(1)) }
	tabbed := func(base, raise float64) func(*params.Params) {
		return func(p *params.Params) { p.Tab, p.BaseMM, p.RaiseMM = true, base, raise }
	}
	// 定数を少しでも動かしたら落ちるよう、境界はリテラルで書き、すぐ隣の float64 も試す
	tests := []struct {
		name     string
		mod      func(*params.Params)
		wantErr  bool
		wantWarn []string
	}{
		{name: "default", mod: func(*params.Params) {}},
		{name: "zero width", mod: func(p *params.Params) { p.WidthMM = 0 }, wantErr: true},
		{name: "negative height", mod: func(p *params.Params) { p.HeightMM = -1 }, wantErr: true},
		{name: "NaN width", mod: func(p *params.Params) { p.WidthMM = nan }, wantErr: true},
		{name: "Inf height", mod: func(p *params.Params) { p.HeightMM = inf }, wantErr: true},
		{name: "huge width", mod: func(p *params.Params) { p.WidthMM = 1e39 }, wantErr: true},
		{name: "tiny width", mod: func(p *params.Params) { p.WidthMM = 1e-50 }, wantErr: true},
		{name: "width below min", mod: func(p *params.Params) { p.WidthMM = below(0.1) }, wantErr: true},
		{name: "width at min", mod: func(p *params.Params) { p.WidthMM = 0.1 }},
		{name: "width in middle", mod: func(p *params.Params) { p.WidthMM = 500 }, wantWarn: []string{params.WarnExceedsBed}},
		{name: "width at max", mod: func(p *params.Params) { p.WidthMM = 1000 }, wantWarn: []string{params.WarnExceedsBed}},
		{name: "width above max", mod: func(p *params.Params) { p.WidthMM = above(1000) }, wantErr: true},
		{name: "height below min", mod: func(p *params.Params) { p.HeightMM = below(0.1) }, wantErr: true},
		{name: "height at min", mod: func(p *params.Params) { p.HeightMM = 0.1 }},
		{
			name:     "height in middle",
			mod:      func(p *params.Params) { p.HeightMM = 500 },
			wantWarn: []string{params.WarnExceedsBed},
		},
		{name: "height at max", mod: func(p *params.Params) { p.HeightMM = 1000 }, wantWarn: []string{params.WarnExceedsBed}},
		{name: "height above max", mod: func(p *params.Params) { p.HeightMM = above(1000) }, wantErr: true},
		{name: "zero base", mod: func(p *params.Params) { p.BaseMM = 0 }, wantErr: true},
		{name: "NaN base", mod: func(p *params.Params) { p.BaseMM = nan }, wantErr: true},
		{name: "huge base", mod: func(p *params.Params) { p.BaseMM = 1e39 }, wantErr: true},
		{name: "base below min dim", mod: func(p *params.Params) { p.BaseMM = below(0.1) }, wantErr: true},
		{name: "base at min dim", mod: func(p *params.Params) { p.BaseMM = 0.1 }, wantWarn: []string{params.WarnBaseTooThin}},
		{
			name:     "base in middle of dims",
			mod:      func(p *params.Params) { p.BaseMM = 500 },
			wantWarn: []string{params.WarnBaseTooThick},
		},
		{
			name:     "base at max dim",
			mod:      func(p *params.Params) { p.BaseMM = 1000 },
			wantWarn: []string{params.WarnBaseTooThick},
		},
		{name: "base above max dim", mod: func(p *params.Params) { p.BaseMM = above(1000) }, wantErr: true},
		{name: "negative raise", mod: func(p *params.Params) { p.RaiseMM = -1 }, wantErr: true},
		{name: "raise just below zero", mod: func(p *params.Params) { p.RaiseMM = below(0) }, wantErr: true},
		{name: "NaN raise", mod: func(p *params.Params) { p.RaiseMM = nan }, wantErr: true},
		{name: "Inf raise", mod: func(p *params.Params) { p.RaiseMM = inf }, wantErr: true},
		{name: "zero raise", mod: func(p *params.Params) { p.RaiseMM = 0 }},
		{name: "smallest positive raise", mod: func(p *params.Params) { p.RaiseMM = above(0) }, wantErr: true},
		{name: "tiny raise", mod: func(p *params.Params) { p.RaiseMM = 1e-300 }, wantErr: true},
		{name: "raise below min", mod: func(p *params.Params) { p.RaiseMM = below(0.1) }, wantErr: true},
		{name: "raise at min", mod: func(p *params.Params) { p.RaiseMM = 0.1 }},
		{name: "raise in middle", mod: func(p *params.Params) { p.RaiseMM = 500 }},
		{name: "raise at max", mod: func(p *params.Params) { p.RaiseMM = 1000 }},
		{name: "raise above max", mod: func(p *params.Params) { p.RaiseMM = above(1000) }, wantErr: true},
		{name: "NaN layer", mod: func(p *params.Params) { p.LayerMM = nan }, wantErr: true},
		{name: "zero layer", mod: func(p *params.Params) { p.LayerMM = 0 }, wantErr: true},
		{name: "layer below min", mod: func(p *params.Params) { p.LayerMM = below(0.05) }, wantErr: true},
		{name: "layer at min", mod: func(p *params.Params) { p.LayerMM = 0.05 }},
		{name: "layer in middle", mod: func(p *params.Params) { p.LayerMM = 0.5 }},
		{name: "layer at max", mod: func(p *params.Params) { p.LayerMM = 1 }},
		{name: "layer above max", mod: func(p *params.Params) { p.LayerMM = above(1) }, wantErr: true},
		{name: "NaN first layer", mod: func(p *params.Params) { p.FirstLayerMM = nan }, wantErr: true},
		{name: "first layer below min", mod: func(p *params.Params) { p.FirstLayerMM = below(0.05) }, wantErr: true},
		{name: "first layer at min", mod: func(p *params.Params) { p.FirstLayerMM = 0.05 }},
		{name: "first layer in middle", mod: func(p *params.Params) { p.FirstLayerMM = 0.5 }},
		{name: "first layer at max", mod: func(p *params.Params) { p.FirstLayerMM = 1 }},
		{name: "first layer above max", mod: func(p *params.Params) { p.FirstLayerMM = above(1) }, wantErr: true},
		{name: "fits bed exactly", mod: func(p *params.Params) { p.WidthMM, p.HeightMM = 180, 180 }},
		{name: "fits bed with room", mod: func(p *params.Params) { p.WidthMM, p.HeightMM = 90, 90 }},
		{
			name:     "width exceeds bed",
			mod:      func(p *params.Params) { p.WidthMM = above(180) },
			wantWarn: []string{params.WarnExceedsBed},
		},
		{
			name:     "height exceeds bed",
			mod:      func(p *params.Params) { p.HeightMM = above(180) },
			wantWarn: []string{params.WarnExceedsBed},
		},
		{name: "base at min", mod: func(p *params.Params) { p.BaseMM = 2.4 }},
		{name: "base in middle", mod: func(p *params.Params) { p.BaseMM = 2.7 }},
		{
			name:     "base below min",
			mod:      func(p *params.Params) { p.BaseMM = below(2.4) },
			wantWarn: []string{params.WarnBaseTooThin},
		},
		{name: "base at max", mod: func(p *params.Params) { p.BaseMM = 3.0 }},
		{
			name:     "base above max",
			mod:      func(p *params.Params) { p.BaseMM = above(3.0) },
			wantWarn: []string{params.WarnBaseTooThick},
		},
		{
			name:     "several warnings",
			mod:      func(p *params.Params) { p.WidthMM, p.BaseMM = 200, 1 },
			wantWarn: []string{params.WarnExceedsBed, params.WarnBaseTooThin},
		},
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
		{name: "height with tab fits bed exactly", mod: func(p *params.Params) { p.Tab, p.HeightMM = true, 170 }},
		{
			name:     "height with tab exceeds bed",
			mod:      func(p *params.Params) { p.Tab, p.HeightMM = true, above(170) },
			wantWarn: []string{params.WarnExceedsBed},
		},
		{
			name:     "height with tab exceeds bed by 0.1 mm",
			mod:      func(p *params.Params) { p.Tab, p.HeightMM = true, 170.1 },
			wantWarn: []string{params.WarnExceedsBed},
		},
		{name: "width with tab fits bed exactly", mod: func(p *params.Params) { p.Tab, p.WidthMM = true, 180 }},
		{
			name:     "width with tab exceeds bed",
			mod:      func(p *params.Params) { p.Tab, p.WidthMM = true, above(180) },
			wantWarn: []string{params.WarnExceedsBed},
		},
		{
			name: "tab warning comes last",
			mod: func(p *params.Params) {
				p.Tab, p.HeightMM, p.BaseMM = true, 180, 2
			},
			wantWarn: []string{params.WarnExceedsBed, params.WarnBaseTooThin, params.WarnTabTooLoose},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			tt.mod(&p)
			warns, err := p.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("%+v.Validate() error = %v, wantErr %v", p, err, tt.wantErr)
			}
			if !slices.Equal(warns, tt.wantWarn) {
				t.Errorf("%+v.Validate() warnings = %v, want %v", p, warns, tt.wantWarn)
			}
		})
	}
}

// 画面がこの文言を出すので固定する
func TestValidateErrorMessages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		p    params.Params
		want string
	}{
		{
			name: "width",
			p:    params.Params{WidthMM: 0, HeightMM: 1, BaseMM: 1},
			want: "widthMm must be between 0.1 and 1000 mm: 0",
		},
		{
			name: "height",
			p:    params.Params{WidthMM: 1, HeightMM: 1001, BaseMM: 1},
			want: "heightMm must be between 0.1 and 1000 mm: 1001",
		},
		{
			name: "base",
			p:    params.Params{WidthMM: 1, HeightMM: 1, BaseMM: 0.05},
			want: "baseMm must be between 0.1 and 1000 mm: 0.05",
		},
		{
			name: "raise",
			p:    params.Params{WidthMM: 1, HeightMM: 1, BaseMM: 1, RaiseMM: -1, LayerMM: 1, FirstLayerMM: 1},
			want: "raiseMm must be 0 or between 0.1 and 1000 mm: -1",
		},
		{
			name: "layer",
			p:    params.Params{WidthMM: 1, HeightMM: 1, BaseMM: 1, LayerMM: 0.04, FirstLayerMM: 1},
			want: "layerMm must be between 0.05 and 1 mm: 0.04",
		},
		{
			name: "first layer",
			p:    params.Params{WidthMM: 1, HeightMM: 1, BaseMM: 1, LayerMM: 1, FirstLayerMM: 1.1},
			want: "firstLayerMm must be between 0.05 and 1 mm: 1.1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.p.Validate()
			if err == nil || err.Error() != tt.want {
				t.Errorf("%+v.Validate() error = %v, want %q", tt.p, err, tt.want)
			}
		})
	}
}

// 画面の初期値と警告の文言の対応がこの値に依存するので固定する
func TestContractValues(t *testing.T) {
	t.Parallel()
	want := params.Params{
		WidthMM: 160, HeightMM: 160, BaseMM: 2.6, RaiseMM: 1.6, LayerMM: 0.2, FirstLayerMM: 0.2, TextMM: 10,
		LogoArea: "auto",
	}
	if got := params.Default(); got != want {
		t.Errorf("Default() = %+v, want %+v", got, want)
	}
	tests := []struct{ name, got, want string }{
		{name: "exceeds bed", got: params.WarnExceedsBed, want: "exceeds_bed"},
		{name: "base too thin", got: params.WarnBaseTooThin, want: "base_too_thin"},
		{name: "base too thick", got: params.WarnBaseTooThick, want: "base_too_thick"},
		{name: "base off layers", got: params.WarnBaseOffLayers, want: "base_off_layers"},
		{name: "base below first layer", got: params.WarnBaseBelowFirstLayer, want: "base_below_first_layer"},
		{name: "tab too thick", got: params.WarnTabTooThick, want: "tab_too_thick"},
		{name: "tab too loose", got: params.WarnTabTooLoose, want: "tab_too_loose"},
		{name: "raise below layer", got: params.WarnRaiseBelowLayer, want: "raise_below_layer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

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

func TestValidateLogoArea(t *testing.T) {
	t.Parallel()
	const message = "logoArea must be auto, dark or different: "
	tests := []struct {
		name string
		area params.LogoArea
		want string
	}{
		{"auto", "auto", ""},
		{"dark", "dark", ""},
		{"different", "different", ""},
		{"empty", "", message + `""`},
		{"upper case", "Dark", message + `"Dark"`},
		{"long", params.LogoArea(strings.Repeat("a", 33)), message + `"` + strings.Repeat("a", 32) + `"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ""
			if err := (params.Params{LogoArea: tt.area}).ValidateLogoArea(); err != nil {
				got = err.Error()
			}
			if got != tt.want {
				t.Errorf("ValidateLogoArea() = %q, want %q", got, tt.want)
			}
		})
	}
}
