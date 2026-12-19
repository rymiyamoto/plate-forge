package plate

import (
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/core/mesh"
	"github.com/rymiyamoto/plate-forge/core/params"
)

func TestGenerateBase(t *testing.T) {
	for _, p := range []params.Params{
		params.DefaultParams(),
		{WidthMM: 1, HeightMM: 179.5, BaseMM: 0.2},
		{WidthMM: 300, HeightMM: 0.5, BaseMM: 10, RaiseMM: 0},
	} {
		res, err := Generate(p, nil)
		if err != nil {
			t.Fatalf("%+v: %v", p, err)
		}
		if len(res.Parts) != 1 {
			t.Fatalf("%+v: parts = %+v", p, res.Parts)
		}
		base := res.Parts[0]
		if base.Name != PartBase || base.Filament != 1 {
			t.Errorf("%+v: base = %q, filament %d", p, base.Name, base.Filament)
		}
		want := mesh.Box(-p.WidthMM/2, -p.HeightMM/2, 0, p.WidthMM/2, p.HeightMM/2, p.BaseMM)
		if !slices.Equal(base.Positions, want) {
			t.Errorf("%+v: base is not the box centred on the origin with its bottom at z=0", p)
		}
	}
}

func TestGenerateWarnings(t *testing.T) {
	tests := []struct {
		name string
		mod  func(*params.Params)
		svg  []byte
		want []string
	}{
		{name: "nil svg", svg: nil, want: []string{}},
		{name: "empty svg", svg: []byte{}, want: []string{}},
		{name: "svg is not supported yet", svg: []byte("<svg/>"), want: []string{WarnSVGNotSupported}},
		{
			name: "params warnings come first",
			mod:  func(p *params.Params) { p.WidthMM = 200 },
			svg:  []byte("<svg/>"),
			want: []string{params.WarnExceedsBed, WarnSVGNotSupported},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := params.DefaultParams()
			if tt.mod != nil {
				tt.mod(&p)
			}
			res, err := Generate(p, tt.svg)
			if err != nil {
				t.Fatal(err)
			}
			if res.Warnings == nil || !slices.Equal(res.Warnings, tt.want) {
				t.Fatalf("warnings = %#v, want %#v", res.Warnings, tt.want)
			}
		})
	}
}

func TestGenerateInvalid(t *testing.T) {
	p := params.DefaultParams()
	p.HeightMM = -1
	res, err := Generate(p, nil)
	if err == nil {
		t.Fatal("want error")
	}
	if res.Parts != nil || res.Warnings != nil {
		t.Errorf("result with error = %+v", res)
	}
}
