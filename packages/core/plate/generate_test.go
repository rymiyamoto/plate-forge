package plate_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/params"
	"github.com/rymiyamoto/plate-forge/packages/core/plate"
)

func TestGenerateBase(t *testing.T) {
	t.Parallel()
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
			t.Parallel()
			p := tt.p
			res, err := plate.Generate(p, nil)
			if err != nil {
				t.Fatalf("Generate(%+v, nil) error = %v, want nil", p, err)
			}
			if len(res.Parts) != 1 {
				t.Fatalf("Generate(%+v, nil) parts = %+v, want 1 part", p, res.Parts)
			}
			base := res.Parts[0]
			if base.Name != plate.PartBase || base.Filament != 1 {
				t.Errorf("base = %q on filament %d, want %q on filament 1", base.Name, base.Filament, plate.PartBase)
			}
			want := mesh.Box(-p.WidthMM/2, -p.HeightMM/2, 0, p.WidthMM/2, p.HeightMM/2, p.BaseMM)
			if !slices.Equal(base.Positions, want) {
				t.Error("base is not the box centred on the origin with its bottom at z=0")
			}
		})
	}
}

func TestGenerateWarnings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		mod  func(*params.Params)
		svg  []byte
		want []string
	}{
		{name: "nil svg", svg: nil, want: []string{}},
		{name: "empty svg", svg: []byte{}, want: []string{}},
		{name: "one byte svg", svg: []byte("<"), want: []string{plate.WarnSVGNotSupported}},
		{name: "svg is not supported yet", svg: []byte("<svg/>"), want: []string{plate.WarnSVGNotSupported}},
		{
			name: "params warnings come first",
			mod:  func(p *params.Params) { p.WidthMM = 200 },
			svg:  []byte("<svg/>"),
			want: []string{params.WarnExceedsBed, plate.WarnSVGNotSupported},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			if tt.mod != nil {
				tt.mod(&p)
			}
			res, err := plate.Generate(p, tt.svg)
			if err != nil {
				t.Fatalf("Generate(%+v, %q) error = %v, want nil", p, tt.svg, err)
			}
			if res.Warnings == nil || !slices.Equal(res.Warnings, tt.want) {
				t.Errorf("Generate(%+v, %q) warnings = %#v, want %#v", p, tt.svg, res.Warnings, tt.want)
			}
		})
	}
}

// 画面が警告の文言と部品の名前を引くので固定する
func TestContractValues(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, got, want string }{
		{name: "svg not supported", got: plate.WarnSVGNotSupported, want: "svg_not_supported"},
		{name: "base part", got: plate.PartBase, want: "base"},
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

func TestGenerateInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		mod  func(*params.Params)
		want string
	}{
		{
			name: "negative height",
			mod:  func(p *params.Params) { p.HeightMM = -1 },
			want: "heightMm must be between 0.1 and 1000 mm: -1",
		},
		{
			name: "width below min",
			mod:  func(p *params.Params) { p.WidthMM = 0.09 },
			want: "widthMm must be between 0.1 and 1000 mm: 0.09",
		},
		{
			name: "raise above max",
			mod:  func(p *params.Params) { p.RaiseMM = 1001 },
			want: "raiseMm must be 0 or between 0.1 and 1000 mm: 1001",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			tt.mod(&p)
			res, err := plate.Generate(p, nil)
			if want := "invalid params: " + tt.want; err == nil || err.Error() != want {
				t.Fatalf("Generate(%+v, nil) error = %v, want %q", p, err, want)
			}
			if inner := errors.Unwrap(err); inner == nil || inner.Error() != tt.want {
				t.Errorf("errors.Unwrap(%v) = %v, want %q", err, inner, tt.want)
			}
			if res.Parts != nil || res.Warnings != nil {
				t.Errorf("Generate(%+v, nil) = %+v with error, want zero Result", p, res)
			}
		})
	}
}
