package svg_test

import (
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func TestParseTransform(t *testing.T) {
	t.Parallel()
	const s = `<path d="M0 0H2V1Z"/>`
	tests := []struct {
		name      string
		transform string
		want      outline.Ring
	}{
		{"none", "none", ring(0, 0, 2, 0, 2, 1)},
		{"empty", " ", ring(0, 0, 2, 0, 2, 1)},
		{"translate", "translate(3 4)", ring(3, 4, 5, 4, 5, 5)},
		{"translate x only", "translate(3)", ring(3, 0, 5, 0, 5, 1)},
		{"scale", "scale(2,3)", ring(0, 0, 4, 0, 4, 3)},
		{"scale both", "scale(-2)", ring(0, 0, -4, 0, -4, -2)},
		{"rotate", "rotate(90)", ring(0, 0, 0, 2, -1, 2)},
		{"rotate around a point", "rotate(90, 2, 0)", ring(2, -2, 2, 0, 1, 0)},
		{"skewX", "skewX(45)", ring(0, 0, 2, 0, 3, 1)},
		{"skewY", "skewY(45)", ring(0, 0, 2, 2, 2, 3)},
		{"matrix", "matrix(1 2 3 4 5 6)", ring(5, 6, 7, 10, 10, 14)},
		{"list applies right to left", " translate(1 0) , scale( 2 )rotate (90)", ring(1, 0, 1, 4, -1, 4)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for where, in := range map[string]string{
				"on the group": wrap(`<g transform="` + tt.transform + `">` + s + `</g>`),
				"on the shape": wrap(strings.Replace(s, "<path", `<path transform="`+tt.transform+`"`, 1)),
			} {
				got, err := svg.Parse([]byte(in))
				if err != nil {
					t.Fatal(where, err)
				}
				checkRings(t, rings(got), []outline.Ring{tt.want})
			}
		})
	}
}

func TestParseNestedSVGTransform(t *testing.T) {
	t.Parallel()
	got, err := svg.Parse([]byte(wrap(`<svg transform="translate(3 4)"><path d="M0 0H2V1Z"/></svg>`)))
	if err != nil {
		t.Fatal(err)
	}
	checkRings(t, rings(got), []outline.Ring{ring(3, 4, 5, 4, 5, 5)})
}

func TestParseNestedTransform(t *testing.T) {
	t.Parallel()
	in := wrap(`<g transform="translate(10 0)"><a transform="scale(2)">` +
		`<path transform="translate(1 1)" d="M0 0H2V1Z"/></a><path d="M0 0H2V1Z"/></g><switch><path d="M0 0H2V1Z"/></switch>`)
	got, err := svg.Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	checkRings(t, rings(got), []outline.Ring{
		ring(12, 2, 16, 2, 16, 4), ring(10, 0, 12, 0, 12, 1), ring(0, 0, 2, 0, 2, 1),
	})
}
