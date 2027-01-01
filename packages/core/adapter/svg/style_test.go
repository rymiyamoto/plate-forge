package svg_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func TestParseVisibility(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkShown(t, []shownCase{
		{"default fill", with(``), true},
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
	})
}

func TestParseClipWarnings(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkCodes(t, []codeCase{
		{"clip path", `<path clip-path="url(#a)" d="M0 0H1V1Z"/>`, []string{svg.WarnClip}},
		{"clip path of a group", `<g style="clip-path:url(#a)"><g>` + shape + `</g></g>`, []string{svg.WarnClip}},
		{"mask", `<g mask="url(#a)">` + shape + `</g>`, []string{svg.WarnClip}},
		{"no clip path or mask", `<g mask="none" clip-path="None">` + shape + `</g>`, nil},
		{"clip path by a shape", `<g clip-path="inset(5%)">` + shape + `</g>`, []string{svg.WarnClip}},
		{"clip path canceled in style", `<g clip-path="url(#a)" style="clip-path:none">` + shape + `</g>`, nil},
		{"empty clip path", `<g clip-path="">` + shape + `</g>`, nil},
		{"clip path without shapes", `<g clip-path="url(#a)"/>` + shape, nil},
	})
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
