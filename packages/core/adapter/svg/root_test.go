package svg_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func TestParseRootEntity(t *testing.T) {
	t.Parallel()
	in := `<!DOCTYPE svg [<!ENTITY st0 "fill:none;stroke:#000;">]><svg style="&st0;"><path d="M0 0H2V1Z"/></svg>`
	got, err := svg.Parse([]byte(in))
	if want := []string{svg.WarnEntity}; err != nil || !slices.Equal(got.Warnings, want) {
		t.Errorf("Warnings = %v, err = %v, want %v", got.Warnings, err, want)
	}
}

func TestParseRootTransform(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		attrs string
		want  []string
	}{
		{"rotate", `transform="rotate(90)"`, []string{svg.WarnRootTransform}},
		{"identity", `transform="translate(0) scale(1)"`, nil},
		{"none", `transform="none"`, nil},
		{"hidden", `transform="rotate(90)" display="none"`, nil},
		{"css", `style="transform:rotate(90deg)"`, []string{svg.WarnCSSGeometry}},
		{"css size", `style="width:100%;height:9px;transform-origin:center"`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(`<svg ` + tt.attrs + `><path d="M0 0H2V1Z"/></svg>`))
			if err != nil && !errors.Is(err, svg.ErrNoShapes) {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, tt.want)
			}
		})
	}
}

func TestParseViewBox(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	tests := []struct {
		name string
		in   string
		want *outline.Rect
	}{
		{"missing", `<svg width="10" height="10">` + shape + `</svg>`, nil},
		{
			"at the origin",
			`<svg viewBox="0 0 20 10">` + shape + `</svg>`,
			&outline.Rect{MinX: 0, MinY: -10, MaxX: 20, MaxY: 0},
		},
		{
			"moved",
			`<svg viewBox=" -1, 2,3 4 ">` + shape + `</svg>`,
			&outline.Rect{MinX: -1, MinY: -6, MaxX: 2, MaxY: -2},
		},
		{"no shapes", `<svg viewBox="0 0 2 1"/>`, &outline.Rect{MinX: 0, MinY: -1, MaxX: 2, MaxY: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(tt.in))
			if err != nil && !errors.Is(err, svg.ErrNoShapes) {
				t.Fatal(err)
			}
			if (got.ViewBox == nil) != (tt.want == nil) || (tt.want != nil && *got.ViewBox != *tt.want) {
				t.Errorf("ViewBox = %v, want %v", got.ViewBox, tt.want)
			}
		})
	}
}
