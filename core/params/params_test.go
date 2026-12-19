package params

import (
	"encoding/json"
	"math"
	"slices"
	"testing"
)

func TestValidate(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	below := func(v float64) float64 { return math.Nextafter(v, math.Inf(-1)) }
	above := func(v float64) float64 { return math.Nextafter(v, math.Inf(1)) }
	// 定数を少しでも動かしたら落ちるよう、境界はリテラルで書き、すぐ隣の float64 も試す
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
			p := Default()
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

func TestParse(t *testing.T) {
	def := Default()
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
		got, err := Parse([]byte(tt.in))
		if err != nil {
			t.Errorf("Parse(%s): %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Parse(%s) = %+v, want %+v", tt.in, got, tt.want)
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
		if p, err := Parse([]byte(in)); err == nil {
			t.Errorf("Parse(%s) = %+v, want error", in, p)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		`{}`,
		`{"widthMm":120,"heightMm":80,"baseMm":2.6,"raiseMm":0}`,
		`{"widthMm":1e39}`,
		`{"widthMm":-0}`,
		`{"raiseMm":1e-300}`,
		`{"widthMm":1,"widthMm":2}`,
		`{"widthMm":null}`,
		`{"x":1}`,
		`{"widthMm":120,"x":1}`,
		`{"widthMm":120,"WidthMm":1}`,
		`null`,
		`{} {}`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Parse(data)
		if err != nil {
			if p != (Params{}) {
				t.Fatalf("error %v with non-zero params %+v", err, p)
			}
			return
		}

		// 読めた値は、JSON に戻して読み直しても同じになる
		b, err := json.Marshal(map[string]float64{
			"widthMm": p.WidthMM, "heightMm": p.HeightMM, "baseMm": p.BaseMM, "raiseMm": p.RaiseMM,
		})
		if err != nil {
			t.Fatalf("marshal %+v: %v", p, err)
		}
		if q, err := Parse(b); err != nil || q != p {
			t.Fatalf("round trip of %+v = %+v, %v", p, q, err)
		}

		warns, err := p.Validate()
		if err != nil {
			return
		}
		if warns == nil {
			t.Fatal("warnings is nil")
		}
		for _, v := range []float64{p.WidthMM, p.HeightMM, p.BaseMM} {
			if !(v >= 0.1 && v <= 1000) {
				t.Fatalf("Validate accepted %+v", p)
			}
		}
		if !(p.RaiseMM == 0 || (p.RaiseMM >= 0.1 && p.RaiseMM <= 1000)) {
			t.Fatalf("Validate accepted raiseMm %g", p.RaiseMM)
		}
		if exceeds := p.WidthMM > 180 || p.HeightMM > 180; exceeds != slices.Contains(warns, WarnExceedsBed) {
			t.Fatalf("exceeds_bed = %v for %+v", !exceeds, p)
		}
	})
}
