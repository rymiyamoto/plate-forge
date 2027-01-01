package svg_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func TestParseVisibility(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	with := func(attrs string) string { return wrap(`<path d="M0 0H1V1Z" ` + attrs + `/>`) }
	group := func(attrs, inner string) string { return wrap(`<g ` + attrs + `>` + inner + `</g>`) }
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"default fill", with(``), true},
		{"fill none", with(`fill="none"`), false},
		{"fill none with spaces", with(`fill=" None "`), false},
		{"transparent", with(`fill="transparent"`), false},
		{"hex alpha zero", with(`fill="#1230"`), false},
		{"long hex alpha zero", with(`fill="#12345600"`), false},
		{"hex alpha", with(`fill="#12345601"`), true},
		{"rgba alpha zero", with(`fill="rgba(1, 2, 3, 0)"`), false},
		{"rgba alpha zero with an invalid channel", with(`fill="rgba(1, 2, x, 0)"`), false},
		{"rgba alpha", with(`fill="rgba(1, 2, 3, .1)"`), true},
		{"rgb slash alpha zero", with(`fill="rgb(1 2 3 / 0%)"`), false},
		{"hsla alpha zero", with(`fill="hsla(1, 2%, 3%, 0)"`), false},
		{"display-p3 black", with(`fill="color(display-p3 0 0 0)"`), true},
		{"invalid fill is ignored", with(`fill="#12"`), true},
		{"unclosed function is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1,2,3"/>`), false},
		{"invalid name is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="a1"/>`), false},
		{"name with a hyphen", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="a-b"/>`), true},
		{"invalid channel is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1,2,x)"/>`), false},
		{"invalid alpha is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1 2 3 / x)"/>`), false},
		{"invalid alpha is not transparent", with(`fill="rgb(1 2 3 / x)"`), true},
		{"missing alpha is not transparent", with(`fill="rgb(1 2 3 /)"`), true},
		{"negative alpha", with(`fill="rgb(1 2 3 / -1)"`), false},
		{"four channels are ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1 2 3 4 / 1)"/>`), false},
		{"hex with other letters is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="#ggg"/>`), false},
		{"hex with five digits is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="#12345"/>`), false},
		{"hex with nine digits is ignored", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="#123456789"/>`), false},
		{"invalid fill inherits", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="rgb(1,2)"/>`), false},
		{"empty fill inherits", group(`fill="none"`, `<path d="M0 0H1V1Z" fill=""/>`), false},
		{"inherited none", group(`fill="none"`, shape), false},
		{"overridden none", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="red"/>`), true},
		{"explicit inherit", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="inherit"/>`), false},
		{"unset inherits", group(`fill="none"`, `<path d="M0 0H1V1Z" style="fill:unset"/>`), false},
		{"revert-layer inherits", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="Revert-Layer"/>`), false},
		{"longer than a keyword", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="revert-layerX"/>`), true},
		{"revert inherits", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="revert"/>`), false},
		{
			"inherit in style beats attribute",
			group(`fill="none"`, `<path d="M0 0H1V1Z" fill="red" style="fill:inherit"/>`),
			false,
		},
		{"initial does not inherit", group(`fill="none"`, `<path d="M0 0H1V1Z" fill="initial"/>`), true},
		{"root fill", `<svg fill="none">` + shape + `</svg>`, false},
		{"style beats attribute", with(`style="fill:none" fill="red"`), false},
		{"attribute loses to style", with(`fill="none" style="fill:red"`), true},
		{"style ignores invalid values", with(`fill="none" style="fill:#zz"`), false},
		{"last declaration wins", with(`style="fill:red;fill:none"`), false},
		{"important", with(`style="fill:none !important"`), false},
		{"upper case property", with(`style=" FILL : none ;"`), false},
		{"style with comments", with(`style="/* fill:red; */fill:none/* ; */;"`), false},
		{"unclosed comment", with(`style="fill:none;/*fill:red"`), false},
		{"semicolon in url", with(`style="font:url(a;fill:none;b)"`), true},
		{"semicolon in quotes", with(`style="font:'a;fill:none;';stroke:red"`), true},
		{"declaration after quotes", with(`style="font:'a;(';fill:none"`), false},
		{"unclosed quote", with(`style="fill:none;font:'a;fill:red"`), false},
		{"declaration without colon", with(`style=";;x;fill:none"`), false},
		{"declaration after a stray parenthesis", with(`style="font:a);fill:none"`), false},
		{"fill-opacity zero", with(`fill-opacity="0"`), false},
		{"fill-opacity zero percent", with(`fill-opacity="0%"`), false},
		{"fill-opacity", with(`fill-opacity="0.01"`), true},
		{"fill-opacity garbage", with(`fill-opacity="0x"`), true},
		{"fill-opacity is inherited", group(`fill-opacity="0"`, shape), false},
		{"opacity zero", with(`opacity="0"`), false},
		{"negative opacity", with(`opacity="-1"`), false},
		{"opacity", with(`opacity=".5"`), true},
		{"opacity zero of a group", group(`opacity="0"`, `<g opacity="1">`+shape+`</g>`), false},
		{"display none", with(`display="none"`), false},
		{"display none of a group", group(`style="display:None"`, `<g display="inline">`+shape+`</g>`), false},
		{"display block", with(`display="block"`), true},
		{"display table", with(`display="table"`), true},
		{"display in style beats attribute", with(`display="none" style="display:block"`), true},
		{"empty display is ignored", with(`display="none" style="display:"`), false},
		{"visibility hidden", with(`visibility="hidden"`), false},
		{"visibility collapse", with(`visibility="collapse"`), false},
		{"visibility in upper case", with(`visibility="HIDDEN"`), false},
		{"auto visibility inherits", group(`visibility="hidden"`, `<path d="M0 0H1V1Z" visibility="auto"/>`), false},
		{"zero visibility inherits", group(`visibility="hidden"`, `<path d="M0 0H1V1Z" visibility="zero"/>`), false},
		{"visibility is inherited", group(`visibility="hidden"`, shape), false},
		{"visible in hidden group", group(`visibility="hidden"`, `<path d="M0 0H1V1Z" visibility="visible"/>`), true},
		{"currentColor", with(`fill="currentColor"`), true},
		{"transparent currentColor", group(`color="transparent"`, `<path d="M0 0H1V1Z" fill="currentColor"/>`), false},
		{
			"color cannot be a reference",
			group(`color="transparent"`, `<g color="url(#a)" fill="currentColor">`+shape+`</g>`),
			false,
		},
		{
			"invalid color inherits",
			group(`color="transparent"`, `<g color="#12" fill="currentColor">`+shape+`</g>`),
			false,
		},
		{
			"color cannot be currentColor",
			group(`color="transparent"`, `<g color="currentColor" fill="currentColor">`+shape+`</g>`),
			false,
		},
		{"defs", wrap(`<defs>` + shape + `<g>` + shape + `</g></defs>`), false},
		{"symbol", wrap(`<symbol>` + shape + `</symbol>`), false},
		{"clipPath", wrap(`<clipPath>` + shape + `</clipPath>`), false},
		{"metadata", wrap(`<title>a</title><desc>` + shape + `</desc><metadata>` + shape + `</metadata>`), false},
		{"inside a shape", wrap(`<path>` + shape + `</path>`), false},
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var wantErr error
			if !tt.want {
				wantErr = svg.ErrNoShapes
			}
			got, err := svg.Parse([]byte(tt.in))
			if !errors.Is(err, wantErr) {
				t.Errorf("err = %v, want %v", err, wantErr)
			}
			if got.Warnings == nil {
				t.Error("Warnings = nil, want an empty slice")
			}
		})
	}
}

func TestParseFillRule(t *testing.T) {
	t.Parallel()
	const ring2 = `d="M0 0H9V9H0ZM3 3H6V6H3Z"`
	tests := []struct {
		name string
		in   string
		want outline.FillRule
	}{
		{"default", `<path ` + ring2 + `/>`, outline.NonZero},
		{"evenodd", `<path fill-rule="evenodd" ` + ring2 + `/>`, outline.EvenOdd},
		{"style", `<path fill-rule="nonzero" style="fill-rule:EvenOdd" ` + ring2 + `/>`, outline.EvenOdd},
		{"inherited", `<g fill-rule="evenodd"><path ` + ring2 + `/></g>`, outline.EvenOdd},
		{"overridden", `<g fill-rule="evenodd"><path fill-rule="nonzero" ` + ring2 + `/></g>`, outline.NonZero},
		{"invalid", `<g fill-rule="evenodd"><path fill-rule="odd" ` + ring2 + `/></g>`, outline.EvenOdd},
		{"alternate is invalid", `<g fill-rule="evenodd"><path fill-rule="alternate" ` + ring2 + `/></g>`, outline.EvenOdd},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(tt.in)))
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Fills) != 1 || len(got.Fills[0].Rings) != 2 || got.Fills[0].Rule != tt.want {
				t.Errorf("fills = %v, want one fill with two rings and rule %d", got.Fills, tt.want)
			}
		})
	}
}
