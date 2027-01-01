package svg_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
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
		// 1e9 の隣の float64 は 1.2e-7 だけ大きい
		{
			"narrow and far from the origin",
			`<svg viewBox="1e9 0 1e-7 1">` + shape + `</svg>`,
			&outline.Rect{MinX: 1e9, MinY: -1, MaxX: 1e9 + 1e-7, MaxY: 0},
		},
		{
			"low and far from the origin",
			`<svg viewBox="0 1e9 1 1e-7">` + shape + `</svg>`,
			&outline.Rect{MinX: 0, MinY: -1e9 - 1e-7, MaxX: 1, MaxY: -1e9},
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

func TestParseRootErrors(t *testing.T) {
	t.Parallel()
	checkErrors(t, []errorCase{
		{
			"root with a bad transform",
			`<svg transform="a"/>`,
			`<svg>: transform: offset 1: expected (, found end of data`,
		},
		{
			"viewBox with three numbers",
			`<svg viewBox="0 0 1"/>`,
			`<svg>: viewBox: offset 5: expected 4 numbers, found end of data`,
		},
		{
			"viewBox with five numbers",
			`<svg viewBox="0 0 1 1 1"/>`,
			`<svg>: viewBox: offset 8: too many numbers, found "1"`,
		},
		{"viewBox with garbage", `<svg viewBox="0 0 1 1a"/>`, `<svg>: viewBox: offset 7: expected 4 numbers, found "a"`},
		{
			"viewBox with a huge number",
			`<svg viewBox="0 0 1 1e10"/>`,
			`<svg>: viewBox: offset 6: number out of range, found "1e10"`,
		},
		{"viewBox without width", `<svg viewBox="0 0 0 1"/>`, `<svg>: viewBox: width and height must be positive: 0 1`},
		{"viewBox without height", `<svg viewBox="0 0 1 0"/>`, `<svg>: viewBox: width and height must be positive: 1 0`},
		{
			"viewBox with a negative width",
			`<svg viewBox="0 0 -1 1"/>`,
			`<svg>: viewBox: width and height must be positive: -1 1`,
		},
		{
			"viewBox with a negative height",
			`<svg viewBox="0 0 1 -1"/>`,
			`<svg>: viewBox: width and height must be positive: 1 -1`,
		},
		{
			"viewBox with a width lost in rounding",
			`<svg viewBox="1e9 0 1e-8 1"/>`,
			`<svg>: viewBox: width and height must be positive: 1e-08 1`,
		},
		{
			"viewBox with a height lost in rounding",
			`<svg viewBox="0 1e9 1 1e-8"/>`,
			`<svg>: viewBox: width and height must be positive: 1 1e-08`,
		},
	})
}

func TestParseNamespaces(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkShown(t, []shownCase{
		{"foreign namespace", wrap(`<x:g xmlns:x="urn:x">` + shape + `</x:g>`), false},
		{"foreign default namespace", wrap(`<g xmlns="urn:x">` + shape + `</g>`), false},
		{"foreign namespace before svg in the alphabet", wrap(`<g xmlns="a">` + shape + `</g>`), false},
		{
			"prefix declared without a colon",
			wrap(`<g xmlnsx="http://www.w3.org/2000/svg"><x:path d="M0 0H1V1Z"/></g>`), false,
		},
		{"undeclared prefix", wrap(`<x:path d="M0 0H1V1Z"/>`), false},
		{"after a foreign element", wrap(`<x xmlns="urn:x"/>` + shape), true},
		{
			"another prefix for svg",
			wrap(`<x:g xmlns:x="http://www.w3.org/2000/svg">` + strings.Replace(shape, "path", "x:path", 1) + `</x:g>`),
			true,
		},
		{"prefixed root", `<svg:svg xmlns:svg="http://www.w3.org/2000/svg"><svg:path d="M0 0H1V1Z"/></svg:svg>`, true},
		{
			"unprefixed child of prefixed root",
			`<svg:svg xmlns:svg="http://www.w3.org/2000/svg">` + shape + `</svg:svg>`,
			false,
		},
		{"unrelated attribute like xmlns", wrap(`<g xmlnsx="urn:x" xmlns.y="urn:y">` + shape + `</g>`), true},
	})
}

// 上限のちょうどと、すぐ上
func TestParseNamespaceLimits(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	// 最上位の要素で 2 つ使う
	namespaces := func(n int) string {
		var b strings.Builder
		for i := range n - 2 {
			fmt.Fprintf(&b, `<g xmlns:a%d="">`, i)
		}
		return wrap(b.String() + shape + strings.Repeat("</g>", n-2))
	}
	checkLimits(t, []limitCase{
		{"namespaces at the limit", namespaces(128), ""},
		{"namespaces over the limit", namespaces(129), "line 1: <g>: more than 128 namespaces"},
	})
}
