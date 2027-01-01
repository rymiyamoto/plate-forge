package svg_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

func TestParseXMLErrors(t *testing.T) {
	t.Parallel()
	checkErrors(t, []errorCase{
		{"empty", "", "line 1: not an SVG: no element found"},
		{"only a comment", "<!-- a -->\n", "line 2: not an SVG: no element found"},
		{"text", "hello", "line 1: not an SVG: text outside the root element"},
		{"png", "\x89PNG\r\n\x1a\n<", "line 1: not an SVG: text outside the root element"},
		{"utf-16", "\xff\xfe<\x00s\x00", "line 1: not an SVG: text outside the root element"},
		{"html", "<!DOCTYPE html>\n<html></html>", "line 2: <html>: not an SVG: the root element is <html>"},
		{"text element", "<text/>", "line 1: <text>: not an SVG: the root element is <text>"},
		{"unclosed root", "<svg>\n", "line 2: <svg> is not closed"},
		{"unclosed child", "<svg><g></svg>", "line 1: unexpected </svg>"},
		{"unclosed child after svg in the alphabet", "<svg><use></svg>", "line 1: unexpected </svg>"},
		{"end without start", "</svg>", "line 1: unexpected </svg>"},
		{"two roots", "<svg/>\n<svg/>", "line 2: more than one root element"},
		{"text after the root", "<svg/>a", "line 1: not an SVG: text outside the root element"},
		{"CDATA outside the root", "<![CDATA[]]><svg/>", "line 1: unexpected <!"},
		{"DOCTYPE inside the root", "<svg><!DOCTYPE a></svg>", "line 1: unexpected <!"},
		{"unknown declaration", "<svg><!a></svg>", "line 1: unexpected <!"},
		{"unclosed comment", "<svg>\n<!--></svg>", "line 2: <!-- is not closed"},
		{"unclosed CDATA", "<svg><![CDATA[</svg>", "line 1: <![CDATA[ is not closed"},
		{"unclosed instruction", "<?xml><svg/>", "line 1: <? is not closed"},
		{"unclosed DOCTYPE", "<!DOCTYPE svg [ <!ENTITY a 'b'> ><svg/>", "line 1: <!DOCTYPE is not closed"},
		{"unclosed quote in DOCTYPE", "<!DOCTYPE svg \"><svg/>", "line 1: \" is not closed"},
		{"tag without a name", "<svg>< g/></svg>", "line 1: malformed tag"},
		{"name starting with a digit", "<svg><1/></svg>", "line 1: malformed tag"},
		{"end tag without a name", "<svg></>", "line 1: malformed end tag"},
		{"end tag with attributes", "<svg></svg a>", "line 1: malformed end tag"},
		{"unclosed tag", "<svg", "line 1: <svg>: malformed tag"},
		{"slash in a tag", "<svg / >", "line 1: <svg>: malformed attribute"},
		{"attributes without space", `<svg a=""b=""/>`, "line 1: <svg>: malformed tag"},
		{"attribute without a name", `<svg ="1"/>`, "line 1: <svg>: malformed attribute"},
		{"attribute with a brace in the name", `<svg a{="1"/>`, "line 1: <svg>: malformed attribute"},
		{"attribute without value", `<svg a/>`, "line 1: <svg>: malformed attribute"},
		{"attribute without quotes", `<svg a=1/>`, "line 1: <svg>: malformed value of a"},
		{"attribute between exclamation marks", `<svg a=!1!/>`, "line 1: <svg>: malformed value of a"},
		{"attribute between percent signs", `<svg a=%1%/>`, "line 1: <svg>: malformed value of a"},
		{"attribute between parentheses", `<svg a=(1(/>`, "line 1: <svg>: malformed value of a"},
		{"attribute at the end", `<svg a=`, "line 1: <svg>: malformed value of a"},
		{"unclosed attribute", `<svg a="1/>`, "line 1: <svg>: malformed value of a"},
		{"tag in an attribute", `<svg a="<"/>`, "line 1: <svg>: malformed value of a"},
		{"duplicate attribute", `<svg a="1" a="2"/>`, "line 1: <svg>: duplicate attribute a"},
		{"bare ampersand", `<svg a="1&2"/>`, "line 1: <svg>: malformed & reference in a"},
		{"empty reference", `<svg a="&;"/>`, "line 1: <svg>: malformed & reference in a"},
		{"malformed reference", `<svg a="& b;"/>`, "line 1: <svg>: malformed & reference in a"},
		{"reference to NUL", `<svg a="&#0;"/>`, "line 1: <svg>: malformed & reference in a"},
		{"reference to a surrogate", `<svg a="&#xD800;"/>`, "line 1: <svg>: malformed & reference in a"},
		{"reference over the last character", `<svg a="&#x110000;"/>`, "line 1: <svg>: malformed & reference in a"},
		{"reference without digits", `<svg a="&#x;"/>`, "line 1: <svg>: malformed & reference in a"},
	})
}

func TestParseXML(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	tests := []struct {
		name string
		in   string
	}{
		{"BOM", "\ufeff<svg>" + shape + "</svg>"},
		{
			"declaration and spaces",
			"\n<?xml version='1.0' encoding=\"Shift_JIS\"?>\r\n<svg>\x83\x5c" + shape + "</svg>\n<!-- a --> <?a?>\n",
		},
		{"DOCTYPE", `<!DOCTYPE svg PUBLIC "a>[" 'b>'>` + "<svg>" + shape + "</svg>"},
		{
			"DOCTYPE with a subset",
			`<!DOCTYPE svg [<!ENTITY a "]>"><!-- "]> --><?a "]>?><!ELEMENT a (b)>] ><svg>` + shape + "</svg>",
		},
		{"CDATA and comments", "<svg><![CDATA[</svg><a]]><!--</svg>-->a &b; ]]>" + shape + "</svg>"},
		{"empty markup", "<svg><!----><??><![CDATA[]]>" + shape + "</svg>"},
		{"spaces in tags", "<svg\n><path\td = 'M0 0H1V1Z' ></path ></svg\n>"},
		{
			"references",
			`<svg><path d="&#77;0&#x20;0&#x48;1V1Z" a="&amp;&lt;&gt;&quot;&apos;&#1;&#x10FFFF;&#12354;&b-1.c;"/></svg>`,
		},
		{"names", `<svg><_a:b-c.1 é="" é2=""/><path a1="" d="M0 0H1V1Z"/></svg>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Fills) != 1 {
				t.Errorf("fills = %v, want 1", got.Fills)
			}
		})
	}
}

// 参照を解いた値が属性に効くか
func TestParseReferenceValues(t *testing.T) {
	t.Parallel()
	for ref, char := range map[string]string{
		"&amp;": "&", "&lt;": "<", "&gt;": ">", "&quot;": `\"`, "&apos;": "'", "&a;": "&a;",
	} {
		_, err := svg.Parse([]byte(path("M" + ref)))
		if want := `line 1: <path>: d: offset 1: expected a number, found "` + char + `"`; err == nil || err.Error() != want {
			t.Errorf("err = %v, want %s", err, want)
		}
	}
}

func TestParseEntityWarnings(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	checkCodes(t, []codeCase{
		{"entity in style", `<path style="&amp;a;&st0;" d="M0 0H1V1Z"/>`, []string{svg.WarnEntity}},
		{"entity in fill", `<path fill="&c;" d="M0 0H1V1Z"/>`, []string{svg.WarnEntity}},
		{"entity of a group", `<g style="&st0;">` + shape + `</g>` + shape, []string{svg.WarnEntity}},
		{"entity of an unfilled shape", `<path fill="none" style="&st0;" d="M0 0H1V1Z"/>` + shape, []string{svg.WarnEntity}},
		{"entity in other attributes", `<path id="&c;" class="&st0;" d="M0 0H1V1Z"/>`, nil},
		{"entity of an empty group", `<g style="&st0;"/>` + shape, nil},
		{"entity in defs", `<defs style="&st0;"><path style="&st0;" d="M0 0H1V1Z"/></defs>` + shape, nil},
		{"entity of hidden shapes", `<g style="&st0;"><path visibility="hidden"/><path display="none"/></g>` + shape, nil},
		{"entity as content", `<g>a &lt; &#38; & b &shape;</g>` + shape, []string{svg.WarnEntity}},
		{"entity before a comment", `&shape;<!-- a -->` + shape, []string{svg.WarnEntity}},
		{"references in content", `<g>&amp;&lt;&gt;&quot;&apos;&#65;&#x41; &; & a; &a</g>` + shape, nil},
		{"entity in CDATA", `<![CDATA[&a;]]>` + shape, nil},
		{
			"entity in undrawn content",
			`<title>&a;</title><defs>&a;<g>&a;</g></defs><g display="none">&a;</g><path>&a;</path>` + shape, nil,
		},
		{"entity in text", `<text>&a;</text>` + shape, []string{svg.WarnText}},
		{"escaped ampersand is not an entity", `<path style="&amp;st0;" d="M0 0H1V1Z"/>`, nil},
	})
}

// 上限のちょうどと、すぐ上
func TestParseXMLLimits(t *testing.T) {
	t.Parallel()
	const shape = `<path d="M0 0H1V1Z"/>`
	nest := func(n int) string {
		return strings.Replace(wrap(strings.Repeat("<g>", n-2)+shape+"@"), "@", strings.Repeat("</g>", n-2), 1)
	}
	attributes := func(n int) string {
		var b strings.Builder
		for i := range n - 1 {
			fmt.Fprintf(&b, ` a%d=""`, i)
		}
		return strings.Replace(wrap(shape), "/>", b.String()+"/>", 1)
	}
	// 最上位の要素で 2 つ使う
	namespaces := func(n int) string {
		var b strings.Builder
		for i := range n - 2 {
			fmt.Fprintf(&b, `<g xmlns:a%d="">`, i)
		}
		return wrap(b.String() + shape + strings.Repeat("</g>", n-2))
	}
	checkLimits(t, []limitCase{
		{"depth below the limit", nest(255), ""},
		{"depth at the limit", nest(256), ""},
		{"depth over the limit", nest(257), "line 1: elements are nested more than 256 deep"},
		{"attributes at the limit", attributes(128), ""},
		{"attributes over the limit", attributes(129), "line 1: <path>: more than 128 attributes"},
		{"namespaces at the limit", namespaces(128), ""},
		{"namespaces over the limit", namespaces(129), "line 1: <g>: more than 128 namespaces"},
	})
}
