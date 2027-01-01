package svg_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

func TestParseElementWarnings(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkCodes(t, []codeCase{
		{"style element", `<style>.a{fill:red}</style>` + shape, []string{svg.WarnStyleElement}},
		{"style element in defs", `<defs><style/><style/></defs>` + shape, []string{svg.WarnStyleElement}},
		{"foreign style element", `<x:style xmlns:x="urn:x"/>` + shape, nil},
		{"use", `<use href="#a"/><use href="#b"/>` + shape, []string{svg.WarnUse}},
		{"text", `<text>a<tspan>b</tspan></text>` + shape, []string{svg.WarnText}},
		{"image", `<image/>` + shape, []string{svg.WarnImage}},
		{
			"hidden use, text and image",
			`<g visibility="hidden"><use/><text/><image/></g><g display="none"><use/><text/><image/></g>` + shape,
			nil,
		},
		{"unused use, text and image", `<defs><use/><text/><image/></defs>` + shape, nil},
		{"nested svg", `<svg x="1">` + shape + `</svg>`, []string{svg.WarnNestedSVG}},
		{"unknown elements", `<sodipodi:namedview xmlns:sodipodi="urn:x"/><filter/>` + shape, nil},
	})
}

func TestParseUndrawnElements(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkShown(t, []shownCase{
		{"defs", wrap(`<defs>` + shape + `<g>` + shape + `</g></defs>`), false},
		{"symbol", wrap(`<symbol>` + shape + `</symbol>`), false},
		{"clipPath", wrap(`<clipPath>` + shape + `</clipPath>`), false},
		{"metadata", wrap(`<title>a</title><desc>` + shape + `</desc><metadata>` + shape + `</metadata>`), false},
		{"inside a shape", wrap(`<path>` + shape + `</path>`), false},
	})
}
