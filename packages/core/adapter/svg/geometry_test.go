package svg_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

func TestParseIgnoredGeometry(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	geometry := []string{svg.WarnCSSGeometry}
	css := func(style string) string { return `<path style="` + style + `" d="M0 0H1V1Z"/>` }
	rotated := func(attrs string) string { return `<path transform="rotate(9)" ` + attrs + ` d="M0 0H1V1Z"/>` }
	checkCodes(t, []codeCase{
		{"css transform", css("transform:translate(5px,5px)"), geometry},
		{"css transform of a group", `<g style="Rotate:9deg">` + shape + `</g>` + shape, geometry},
		{"css transform of a nested group", `<g style="scale:2"><g>` + shape + `</g></g>`, geometry},
		{"css translate", css("translate:5px"), geometry},
		{"css transform cancels the attribute", rotated(`style="transform:none"`), geometry},
		{"css transform none", css("transform:rotate(9deg);transform: None;translate:none;rotate:none;scale:none"), nil},
		{"last css transform wins", css("transform:none;transform:rotate(9deg)"), geometry},
		{"empty css transform", css("transform:"), nil},
		{"css path", css("d:none"), geometry},
		{"css size without attributes", `<rect style="width:10px;height:10px"/>` + shape, geometry},
		{"css x", `<rect width="1" height="1" style="x:1px"/>`, geometry},
		{"css y and radii of a rect", `<rect width="1" height="1" style="y:1px"/>`, geometry},
		{"css circle", `<circle r="1" style="cx:1px"/>`, geometry},
		{"css circle radius", `<circle style="r:1px"/>` + shape, geometry},
		{"css ellipse", `<ellipse rx="1" ry="1" style="cy:1px"/>`, geometry},
		{"css size of other elements", `<g style="x:1px;width:9px">` + shape + `</g>` + css("width:9px"), nil},
		{"transform-origin", rotated(`transform-origin="50 50"`), geometry},
		{"transform-origin in style", rotated(`transform-origin="0" style="transform-origin:center"`), geometry},
		{
			"transform-origin of a group",
			`<g transform="scale(2)" transform-origin="0 1px">` + shape + `</g>`, geometry,
		},
		{"transform-origin at zero", rotated(`transform-origin="5" style="transform-origin: 0px 0%"`), nil},
		{"transform-origin without transform", `<path transform-origin="5 5" d="M0 0H1V1Z"/>`, nil},
		{"transform-origin of a move", `<path transform="translate(1 2)" transform-origin="5" d="M0 0H1V1Z"/>`, nil},
		{"css transform of an unfilled shape", `<path fill="none" style="scale:2" d="M0 0H1V1Z"/>` + shape, nil},
		{"css transform in defs", `<defs>` + css("scale:2") + `</defs>` + shape, nil},
	})
}
