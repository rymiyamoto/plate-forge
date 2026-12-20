package plate

import (
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/core/mesh"
	"github.com/rymiyamoto/plate-forge/core/params"
)

func TestGenerateBase(t *testing.T) {
	tests := []struct {
		name string
		p    params.Params
	}{
		{name: "default", p: params.Default()},
		{name: "narrow and thin", p: params.Params{WidthMM: 1, HeightMM: 179.5, BaseMM: 0.2}},
		{name: "wide and thick", p: params.Params{WidthMM: 300, HeightMM: 0.5, BaseMM: 10, RaiseMM: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.p
			res, err := Generate(p, nil)
			if err != nil {
				t.Fatalf("Generate(%+v, nil) error = %v, want nil", p, err)
			}
			if len(res.Parts) != 1 {
				t.Fatalf("Generate(%+v, nil) parts = %+v, want 1 part", p, res.Parts)
			}
			base := res.Parts[0]
			if base.Name != PartBase || base.Filament != 1 {
				t.Errorf("base = %q on filament %d, want %q on filament 1", base.Name, base.Filament, PartBase)
			}
			want := mesh.Box(-p.WidthMM/2, -p.HeightMM/2, 0, p.WidthMM/2, p.HeightMM/2, p.BaseMM)
			if !slices.Equal(base.Positions, want) {
				t.Error("base is not the box centred on the origin with its bottom at z=0")
			}
		})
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
		{name: "one byte svg", svg: []byte("<"), want: []string{WarnSVGNotSupported}},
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
			p := params.Default()
			if tt.mod != nil {
				tt.mod(&p)
			}
			res, err := Generate(p, tt.svg)
			if err != nil {
				t.Fatalf("Generate(%+v, %q) error = %v, want nil", p, tt.svg, err)
			}
			if res.Warnings == nil || !slices.Equal(res.Warnings, tt.want) {
				t.Errorf("Generate(%+v, %q) warnings = %#v, want %#v", p, tt.svg, res.Warnings, tt.want)
			}
		})
	}
}

// 画面がこの値で色と文言を引くので固定する
func TestContractValues(t *testing.T) {
	tests := []struct{ name, got, want string }{
		{name: "base part", got: PartBase, want: "base"},
		{name: "svg warning", got: WarnSVGNotSupported, want: "svg_not_supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestGenerateInvalid(t *testing.T) {
	p := params.Default()
	p.HeightMM = -1
	res, err := Generate(p, nil)
	if err == nil {
		t.Fatalf("Generate(%+v, nil) error = nil, want error", p)
	}
	if res.Parts != nil || res.Warnings != nil {
		t.Errorf("Generate(%+v, nil) = %+v with error, want zero Result", p, res)
	}
}
