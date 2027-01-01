package svg_test

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

func TestParseDataURI(t *testing.T) {
	t.Parallel()
	const kind = "data:image/png;base64,"
	raw := pixels("#.", "##")
	// 末尾の = が 0〜2 個になるよう、読まれないバイトを後ろに足す
	encode := func(data []byte) string { return base64.StdEncoding.EncodeToString(data) }
	padded := map[int]string{}
	for n := range 3 {
		data := encode(append(slices.Clone(raw), make([]byte, n)...))
		padded[strings.Count(data, "=")] = data
	}
	good, one := padded[0], padded[1]
	var escaped strings.Builder
	for _, c := range []byte(padded[2]) {
		fmt.Fprintf(&escaped, "%%%02x", c)
	}
	tests := []struct {
		name string
		href string
		want bool
	}{
		{"empty", "", false},
		{"scheme only", "data:", false},
		{"web address", "https://example.com/a.png", false},
		{"file name", "a.png", false},
		{"no data", kind, false},
		{"no comma", kind[:len(kind)-1], false},
		{"not base64", "data:image/png," + good, false},
		{"base64 in the middle", "data:image/png;base64;a=b," + good, false},
		{"other scheme before data", "cata" + kind[len("data"):] + good, false},
		{"other scheme after data", "date" + kind[len("data"):] + good, false},
		{"upper case", strings.ToUpper(kind) + good, true},
		{"wrong type name", "data:image/jpeg;base64," + good, true},
		{"no type name", "data:;base64," + good, true},
		{"spaces around the type name", "data: image/png;base64 ," + good, true},
		{"no padding", kind + good, true},
		{"one padding", kind + one, true},
		{"two paddings", kind + padded[2], true},
		{"padding left out", kind + strings.TrimRight(one, "="), true},
		{"paddings left out", kind + strings.TrimRight(padded[2], "="), true},
		{"half of the paddings", kind + padded[2][:len(padded[2])-1], true},
		{"line breaks", kind + "\n" + good[:9] + "\n " + good[9:] + "\r\n", true},
		{"line breaks around the padding", kind + strings.TrimRight(one, "=") + "\n=\n", true},
		{"escaped line break", kind + good[:9] + "%0a" + good[9:], true},
		{"escaped padding", kind + strings.ReplaceAll(padded[2], "=", "%3D"), true},
		{"escaped padding in lower case", kind + strings.ReplaceAll(one, "=", "%3d"), true},
		{"every letter escaped", kind + escaped.String(), true},
		{"broken escape", kind + good[:9] + "%zz" + good[9:], false},
		{"escaped NUL", kind + good[:9] + "%00" + good[9:], false},
		{"escaped letter over the last character", kind + good[:9] + "%c3" + good[9:], false},
		{"escape without digits", kind + good + "%", false},
		{"escape with one digit", kind + good + "%0", false},
		{"other letter", kind + good[:9] + "*" + good[9:], false},
		{"letter of the other alphabet", kind + good[:9] + "-" + good[9:], false},
		{"data after the padding", kind + one + "A", false},
		{"padding in the middle", kind + good[:8] + "=" + good[8:], false},
		{"letter missing", kind + good[:9] + good[10:], false},
	}
	cases := make([]warningCase, len(tests))
	for i, tt := range tests {
		body := `<path d="M0 0H10V10H0Z"/><image width="20" height="20" href="` + tt.href + `"/>`
		cases[i] = warningCase{tt.name, body, "#", []string{svg.WarnImage}}
		if tt.want {
			cases[i].want, cases[i].warn = "#/##", nil
		}
	}
	checkWarnings(t, cases)
}
