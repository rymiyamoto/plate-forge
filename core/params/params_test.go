package params

import (
	"math"
	"slices"
	"testing"
)

func TestValidate(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	below := func(v float64) float64 { return math.Nextafter(v, math.Inf(-1)) }
	above := func(v float64) float64 { return math.Nextafter(v, math.Inf(1)) }
	// 境界は定数を使わずリテラルで書き、境界ちょうどとそのすぐ隣の float64 を試す。
	// 定数を少しでも動かすと、どちらかの側が落ちる
	tests := []struct {
		name     string
		mod      func(*Params)
		wantErr  bool
		wantWarn []string
	}{
		{name: "default", mod: func(*Params) {}},
		{name: "zero width", mod: func(p *Params) { p.WidthMM = 0 }, wantErr: true},
		{name: "negative height", mod: func(p *Params) { p.HeightMM = -1 }, wantErr: true},
		{name: "NaN width", mod: func(p *Params) { p.WidthMM = nan }, wantErr: true},
		{name: "Inf height", mod: func(p *Params) { p.HeightMM = inf }, wantErr: true},
		{name: "huge width", mod: func(p *Params) { p.WidthMM = 1e39 }, wantErr: true},
		{name: "tiny width", mod: func(p *Params) { p.WidthMM = 1e-50 }, wantErr: true},
		{name: "width below min", mod: func(p *Params) { p.WidthMM = below(0.1) }, wantErr: true},
		{name: "width at min", mod: func(p *Params) { p.WidthMM = 0.1 }},
		{name: "height at max", mod: func(p *Params) { p.HeightMM = 1000 }, wantWarn: []string{WarnExceedsBed}},
		{name: "height above max", mod: func(p *Params) { p.HeightMM = above(1000) }, wantErr: true},
		{name: "zero base", mod: func(p *Params) { p.BaseMM = 0 }, wantErr: true},
		{name: "NaN base", mod: func(p *Params) { p.BaseMM = nan }, wantErr: true},
		{name: "huge base", mod: func(p *Params) { p.BaseMM = 1e39 }, wantErr: true},
		{name: "base below min dim", mod: func(p *Params) { p.BaseMM = below(0.1) }, wantErr: true},
		{name: "base above max dim", mod: func(p *Params) { p.BaseMM = above(1000) }, wantErr: true},
		{name: "negative raise", mod: func(p *Params) { p.RaiseMM = -1 }, wantErr: true},
		{name: "NaN raise", mod: func(p *Params) { p.RaiseMM = nan }, wantErr: true},
		{name: "Inf raise", mod: func(p *Params) { p.RaiseMM = inf }, wantErr: true},
		{name: "zero raise", mod: func(p *Params) { p.RaiseMM = 0 }},
		{name: "smallest positive raise", mod: func(p *Params) { p.RaiseMM = above(0) }, wantErr: true},
		{name: "tiny raise", mod: func(p *Params) { p.RaiseMM = 1e-300 }, wantErr: true},
		{name: "raise below min", mod: func(p *Params) { p.RaiseMM = below(0.1) }, wantErr: true},
		{name: "raise at min", mod: func(p *Params) { p.RaiseMM = 0.1 }},
		{name: "raise at max", mod: func(p *Params) { p.RaiseMM = 1000 }},
		{name: "raise above max", mod: func(p *Params) { p.RaiseMM = above(1000) }, wantErr: true},
		{name: "fits bed exactly", mod: func(p *Params) { p.WidthMM, p.HeightMM = 180, 180 }},
		{name: "width exceeds bed", mod: func(p *Params) { p.WidthMM = above(180) }, wantWarn: []string{WarnExceedsBed}},
		{name: "height exceeds bed", mod: func(p *Params) { p.HeightMM = above(180) }, wantWarn: []string{WarnExceedsBed}},
		{name: "base at min", mod: func(p *Params) { p.BaseMM = 2.4 }},
		{name: "base below min", mod: func(p *Params) { p.BaseMM = below(2.4) }, wantWarn: []string{WarnBaseTooThin}},
		{name: "base at max", mod: func(p *Params) { p.BaseMM = 3.0 }},
		{name: "base above max", mod: func(p *Params) { p.BaseMM = above(3.0) }, wantWarn: []string{WarnBaseTooThick}},
		{
			name:     "several warnings",
			mod:      func(p *Params) { p.WidthMM, p.BaseMM = 200, 1 },
			wantWarn: []string{WarnExceedsBed, WarnBaseTooThin},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := DefaultParams()
			tt.mod(&p)
			warns, err := p.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(warns, tt.wantWarn) {
				t.Fatalf("warnings = %v, want %v", warns, tt.wantWarn)
			}
		})
	}
}

func TestParseParams(t *testing.T) {
	def := DefaultParams()
	ok := []struct {
		in   string
		want Params
	}{
		{`{}`, def},
		{` { } `, def},
		{`{"widthMm":120}`, Params{WidthMM: 120, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: def.RaiseMM}},
		{`{"widthMm":1,"heightMm":2,"baseMm":3,"raiseMm":0}`, Params{WidthMM: 1, HeightMM: 2, BaseMM: 3, RaiseMM: 0}},
		{"{\"baseMm\": 2.5e0}\n", Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2.5, RaiseMM: def.RaiseMM}},
	}
	for _, tt := range ok {
		got, err := ParseParams([]byte(tt.in))
		if err != nil {
			t.Errorf("ParseParams(%s): %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseParams(%s) = %+v, want %+v", tt.in, got, tt.want)
		}
	}

	for _, in := range []string{
		``,
		`null`,
		`[]`,
		`1`,
		`"x"`,
		`{`,
		`{"widthMm":}`,
		`{"width":10}`,
		`{"WIDTHMM":10}`,
		`{"widthmm":10}`,
		`{"widthMm":1,"widthMm":2}`,
		`{"widthMm":null}`,
		`{"widthMm":"10"}`,
		`{"widthMm":[10]}`,
		`{"widthMm":1e400}`,
		`{} {}`,
		`{}x`,
		`{}]`,
	} {
		if p, err := ParseParams([]byte(in)); err == nil {
			t.Errorf("ParseParams(%s) = %+v, want error", in, p)
		}
	}
}
