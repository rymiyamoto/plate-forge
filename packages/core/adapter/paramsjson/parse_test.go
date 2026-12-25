package paramsjson_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/paramsjson"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

func TestParse(t *testing.T) {
	t.Parallel()
	def := params.Default()
	with := func(mod func(*params.Params)) params.Params {
		p := def
		mod(&p)
		return p
	}
	tests := []struct {
		name    string
		in      string
		want    params.Params
		wantErr bool
	}{
		{name: "empty object", in: `{}`, want: def},
		{name: "spaces around empty object", in: ` { } `, want: def},
		{
			name: "leading digit 9",
			in:   `{"widthMm":9}`,
			want: with(func(p *params.Params) { p.WidthMM = 9 }),
		},
		{
			name: "space after comma",
			in:   `{"widthMm":1, "heightMm":2}`,
			want: with(func(p *params.Params) { p.WidthMM, p.HeightMM = 1, 2 }),
		},
		{
			name: "largest float64",
			in:   `{"widthMm":1.7976931348623157e308}`,
			want: with(func(p *params.Params) { p.WidthMM = math.MaxFloat64 }),
		},
		{
			name: "small normal number",
			in:   `{"raiseMm":1e-300}`,
			want: with(func(p *params.Params) { p.RaiseMM = 1e-300 }),
		},
		{
			name: "half of size limit",
			in:   `{"baseMm":2}` + strings.Repeat(" ", 2048-len(`{"baseMm":2}`)),
			want: with(func(p *params.Params) { p.BaseMM = 2 }),
		},
		{
			name: "one byte under size limit",
			in:   `{"baseMm":2}` + strings.Repeat(" ", 4095-len(`{"baseMm":2}`)),
			want: with(func(p *params.Params) { p.BaseMM = 2 }),
		},
		{
			name: "one key",
			in:   `{"widthMm":120}`,
			want: with(func(p *params.Params) { p.WidthMM = 120 }),
		},
		{
			name: "all keys",
			in: `{"widthMm":1,"heightMm":2,"baseMm":3,"raiseMm":0,"layerMm":4,"firstLayerMm":5,"tab":true,` +
				`"text":"a","textMm":6,"logoArea":"dark"}`,
			want: params.Params{
				WidthMM: 1, HeightMM: 2, BaseMM: 3, RaiseMM: 0, LayerMM: 4, FirstLayerMM: 5, Tab: true, Text: "a", TextMM: 6,
				LogoArea: params.LogoDark,
			},
		},
		{name: "text size", in: `{"textMm":6.5}`, want: with(func(p *params.Params) { p.TextMM = 6.5 })},
		{
			name: "logo area", in: `{"logoArea":"different"}`,
			want: with(func(p *params.Params) { p.LogoArea = params.LogoDifferent }),
		},
		{name: "logo area that is not a string", in: `{"logoArea":1}`, wantErr: true},
		{name: "tab", in: `{"tab":true}`, want: with(func(p *params.Params) { p.Tab = true })},
		{name: "no tab", in: `{"tab":false}`, want: def},
		{
			name: "whitespace around tab",
			in:   "{\"tab\" :\ttrue\n, \"baseMm\":2}",
			want: with(func(p *params.Params) { p.Tab, p.BaseMM = true, 2 }),
		},
		{
			name: "exponent and trailing newline",
			in:   "{\"baseMm\": 2.5e0}\n",
			want: with(func(p *params.Params) { p.BaseMM = 2.5 }),
		},
		{
			name: "plus sign in exponent",
			in:   `{"baseMm":0.25e+1}`,
			want: with(func(p *params.Params) { p.BaseMM = 2.5 }),
		},
		{
			name: "negative fraction",
			in:   `{"baseMm":-0.5}`,
			want: with(func(p *params.Params) { p.BaseMM = -0.5 }),
		},
		{
			name: "whitespace everywhere",
			in:   "\t{\r\n\"raiseMm\"\t:\n0 ,\"baseMm\":-0.5E-1}\r\n",
			want: with(func(p *params.Params) { p.BaseMM, p.RaiseMM = -0.05, 0 }),
		},
		{
			name: "tab after number",
			in:   "{\"baseMm\":2\t}",
			want: with(func(p *params.Params) { p.BaseMM = 2 }),
		},
		{
			name: "newline after number",
			in:   "{\"baseMm\":2\n}",
			want: with(func(p *params.Params) { p.BaseMM = 2 }),
		},
		{
			name: "CR before comma",
			in:   "{\"baseMm\":2\r,\"raiseMm\":0 }",
			want: with(func(p *params.Params) { p.BaseMM, p.RaiseMM = 2, 0 }),
		},
		{
			name: "zero mantissa with huge negative exponent",
			in:   `{"raiseMm":0e-400}`,
			want: with(func(p *params.Params) { p.RaiseMM = 0 }),
		},
		{
			name: "negative zero with huge negative exponent",
			in:   `{"raiseMm":-0.000e-999}`,
			want: with(func(p *params.Params) { p.RaiseMM = 0 }),
		},
		{
			name: "smallest subnormal",
			in:   `{"raiseMm":5e-324}`,
			want: with(func(p *params.Params) { p.RaiseMM = 5e-324 }),
		},
		{
			name: "exactly at size limit",
			in:   `{"baseMm":2}` + strings.Repeat(" ", 4096-len(`{"baseMm":2}`)),
			want: with(func(p *params.Params) { p.BaseMM = 2 }),
		},
		{name: "empty input", in: ``, wantErr: true},
		{name: "null", in: `null`, wantErr: true},
		{name: "array", in: `[]`, wantErr: true},
		{name: "number", in: `1`, wantErr: true},
		{name: "string", in: `"x"`, wantErr: true},
		{name: "unterminated object", in: `{`, wantErr: true},
		{name: "missing value", in: `{"widthMm":}`, wantErr: true},
		{name: "unknown key", in: `{"width":10}`, wantErr: true},
		{name: "key in upper case", in: `{"WIDTHMM":10}`, wantErr: true},
		{name: "key in lower case", in: `{"widthmm":10}`, wantErr: true},
		{name: "duplicate key", in: `{"widthMm":1,"widthMm":2}`, wantErr: true},
		{name: "null value", in: `{"widthMm":null}`, wantErr: true},
		{name: "string value", in: `{"widthMm":"10"}`, wantErr: true},
		{name: "array value", in: `{"widthMm":[10]}`, wantErr: true},
		{name: "overflow", in: `{"widthMm":1e400}`, wantErr: true},
		{name: "two objects", in: `{} {}`, wantErr: true},
		{name: "trailing garbage", in: `{}x`, wantErr: true},
		{name: "trailing bracket", in: `{}]`, wantErr: true},
		{name: "trailing comma", in: `{"widthMm":1,}`, wantErr: true},
		{name: "missing closing brace", in: `{"widthMm":1`, wantErr: true},
		{name: "missing closing brace after space", in: `{"widthMm":1 `, wantErr: true},
		{name: "null without closing brace", in: `{"widthMm":null`, wantErr: true},
		{name: "comma only", in: `{,}`, wantErr: true},
		{name: "missing colon", in: `{"widthMm" 1}`, wantErr: true},
		{name: "missing comma", in: `{"widthMm":1 "heightMm":2}`, wantErr: true},
		{name: "single quotes", in: `{'widthMm':1}`, wantErr: true},
		{name: "unquoted key", in: `{widthMm:1}`, wantErr: true},
		{name: "leading zero", in: `{"widthMm":01}`, wantErr: true},
		{name: "plus sign", in: `{"widthMm":+1}`, wantErr: true},
		{name: "no integer part", in: `{"widthMm":.5}`, wantErr: true},
		{name: "no fraction digits", in: `{"widthMm":1.}`, wantErr: true},
		{name: "no exponent digits", in: `{"widthMm":1e}`, wantErr: true},
		{name: "minus only", in: `{"widthMm":-}`, wantErr: true},
		{name: "hex", in: `{"widthMm":0x10}`, wantErr: true},
		{name: "underscore", in: `{"widthMm":1_0}`, wantErr: true},
		{name: "NaN", in: `{"widthMm":NaN}`, wantErr: true},
		{name: "Infinity", in: `{"widthMm":Infinity}`, wantErr: true},
		{name: "boolean", in: `{"widthMm":true}`, wantErr: true},
		{name: "duplicate tab", in: `{"tab":true,"tab":true}`, wantErr: true},
		{name: "tab without closing brace", in: `{"tab":true`, wantErr: true},
		{name: "truncated null", in: `{"widthMm":nul}`, wantErr: true},
		{name: "escaped NUL in key", in: `{"widthMm\u0000":1}`, wantErr: true},
		{name: "escaped letter in key", in: `{"width\u004dm":1}`, wantErr: true},
		{name: "escaped slash in key", in: `{"widthMm\/":1}`, wantErr: true},
		{name: "invalid escape in key", in: `{"width\x4dm":1}`, wantErr: true},
		{name: "short unicode escape", in: `{"width\u004":1}`, wantErr: true},
		{name: "tab in key", in: "{\"width\tMm\":1}", wantErr: true},
		{name: "BOM", in: "\xef\xbb\xbf{}", wantErr: true},
		{name: "NUL after object", in: "{}\x00", wantErr: true},
		{name: "form feed", in: "{\f}", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := paramsjson.Parse([]byte(tt.in))
			if tt.wantErr {
				if err == nil {
					t.Errorf("Parse(%q) = %+v, want error", tt.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q) error = %v, want nil", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("Parse(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
		})
	}
}

// smoke と画面がこの文言を使うので固定する
func TestParseErrorMessages(t *testing.T) {
	t.Parallel()
	key := func(n int) string { return strings.Repeat("a", n) }
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "closing brace only", in: `}`, want: "params must be a JSON object"},
		{name: "null", in: `null`, want: "params must be a JSON object"},
		{name: "array", in: `[]`, want: "params must be a JSON object"},
		{name: "unknown key", in: `{"width":1}`, want: `unknown key "width"`},
		{name: "empty key", in: `{"":1}`, want: `unknown key ""`},
		{name: "space in key", in: `{"a b":1}`, want: `unknown key "a b"`},
		{name: "31 character key", in: `{"` + key(31) + `":1}`, want: `unknown key "` + key(31) + `"`},
		{name: "32 character key", in: `{"` + key(32) + `":1}`, want: `unknown key "` + key(32) + `"`},
		{name: "33 character key is truncated", in: `{"` + key(33) + `":1}`, want: `unknown key "` + key(32) + `"`},
		{name: "duplicate key", in: `{"widthMm":1,"widthMm":2}`, want: `duplicate key "widthMm"`},
		{name: "null value", in: `{"widthMm":null}`, want: "widthMm must be a number, got null"},
		{name: "string value", in: `{"heightMm":"1"}`, want: "heightMm must be a number"},
		{name: "minus only", in: `{"baseMm":-}`, want: "baseMm must be a number"},
		{name: "no fraction digits", in: `{"baseMm":1.}`, want: "baseMm must be a number"},
		{name: "no exponent digits", in: `{"raiseMm":1e}`, want: "raiseMm must be a number"},
		{name: "plus sign before integer", in: `{"baseMm":+1}`, want: "baseMm must be a number"},
		{name: "plus sign before fraction", in: `{"baseMm":+.5}`, want: "baseMm must be a number"},
		{name: "minus sign before fraction", in: `{"baseMm":-.5}`, want: "baseMm must be a number"},
		{name: "fraction without integer part", in: `{"baseMm":.5}`, want: "baseMm must be a number"},
		{name: "exclamation as exponent sign", in: `{"baseMm":1e!5}`, want: "baseMm must be a number"},
		{name: "asterisk as exponent sign", in: `{"baseMm":1e*5}`, want: "baseMm must be a number"},
		{name: "comma as exponent sign", in: `{"baseMm":1e,5}`, want: "baseMm must be a number"},
		{name: "leading zero", in: `{"widthMm":01}`, want: "widthMm must be a number"},
		{name: "negative leading zero", in: `{"widthMm":-01}`, want: "widthMm must be a number"},
		{name: "hex", in: `{"widthMm":0x10}`, want: "widthMm must be a number"},
		{name: "underscore", in: `{"widthMm":1_0}`, want: "widthMm must be a number"},
		{name: "letter after digits", in: `{"widthMm":12a}`, want: "widthMm must be a number"},
		{name: "control character after number", in: "{\"widthMm\":1\x01}", want: "widthMm must be a number"},
		{name: "plus after number", in: `{"widthMm":1+}`, want: "widthMm must be a number"},
		{name: "tilde after number", in: `{"widthMm":1~}`, want: "widthMm must be a number"},
		{name: "two dots", in: `{"widthMm":1.5.5}`, want: "widthMm must be a number"},
		{name: "two exponents", in: `{"widthMm":1e5e5}`, want: "widthMm must be a number"},
		{name: "two numbers", in: `{"widthMm":1 2}`, want: "widthMm must be a number"},
		{name: "bracket after number", in: `{"widthMm":1]`, want: "widthMm must be a number"},
		{name: "letters after null", in: `{"widthMm":nullx}`, want: "widthMm must be a number"},
		{name: "digit after null", in: `{"widthMm":null5}`, want: "widthMm must be a number"},
		{name: "space after null", in: `{"widthMm":null }`, want: "widthMm must be a number, got null"},
		{name: "null tab", in: `{"tab":null}`, want: "tab must be true or false, got null"},
		{name: "letters after null tab", in: `{"tab":nullx}`, want: "tab must be true or false"},
		{name: "zero tab", in: `{"tab":0}`, want: "tab must be true or false"},
		{name: "one tab", in: `{"tab":1}`, want: "tab must be true or false"},
		{name: "string tab", in: `{"tab":"true"}`, want: "tab must be true or false"},
		{name: "upper case tab", in: `{"tab":True}`, want: "tab must be true or false"},
		{name: "truncated true", in: `{"tab":tru}`, want: "tab must be true or false"},
		{name: "letters after true", in: `{"tab":truex}`, want: "tab must be true or false"},
		{name: "letters after false", in: `{"tab":false0}`, want: "tab must be true or false"},
		{name: "false after true", in: `{"tab":truefalse}`, want: "tab must be true or false"},
		{name: "missing tab", in: `{"tab":}`, want: "tab must be true or false"},
		{name: "just above largest float64", in: `{"widthMm":1.8e308}`, want: "widthMm is out of range"},
		{name: "overflow", in: `{"widthMm":1e400}`, want: "widthMm is out of range"},
		{name: "negative overflow", in: `{"widthMm":-1e400}`, want: "widthMm is out of range"},
		{name: "underflow", in: `{"widthMm":1e-400}`, want: "widthMm is out of range"},
		{name: "negative underflow", in: `{"raiseMm":-0.0001e-400}`, want: "raiseMm is out of range"},
		{name: "below smallest subnormal", in: `{"raiseMm":2e-324}`, want: "raiseMm is out of range"},
		{name: "100 character key is truncated", in: `{"` + key(100) + `":1}`, want: `unknown key "` + key(32) + `"`},
		{
			name: "one byte over size limit",
			in:   `{"baseMm":2}` + strings.Repeat(" ", 4097-len(`{"baseMm":2}`)),
			want: "params must be at most 4096 bytes",
		},
		{name: "8 MiB input", in: strings.Repeat("x", 8<<20), want: "params must be at most 4096 bytes"},
		{name: "two objects", in: `{} {}`, want: "unexpected data after the JSON object"},
		{name: "unterminated object", in: `{`, want: "invalid JSON at offset 1: expected a string"},
		{name: "unquoted key", in: `{widthMm:1}`, want: "invalid JSON at offset 1: expected a string"},
		{name: "tilde instead of key", in: `{~}`, want: "invalid JSON at offset 1: expected a string"},
		{name: "byte just below quote before key", in: `{!widthMm":1}`, want: "invalid JSON at offset 1: expected a string"},
		{name: "trailing comma", in: `{"widthMm":1,}`, want: "invalid JSON at offset 13: expected a string"},
		{name: "missing colon", in: `{"widthMm" 1}`, want: "invalid JSON at offset 11: expected ':'"},
		{name: "semicolon instead of colon", in: `{"widthMm";1}`, want: "invalid JSON at offset 10: expected ':'"},
		{name: "missing closing brace", in: `{"widthMm":1`, want: "invalid JSON at offset 12: unexpected end"},
		{name: "space then end", in: `{"widthMm":1 `, want: "invalid JSON at offset 13: unexpected end"},
		{name: "unterminated key", in: `{"widthMm`, want: "invalid JSON at offset 9: unterminated string"},
		{name: "escape in key", in: `{"width\u004dm":1}`, want: "invalid JSON at offset 7: escape in key is not supported"},
		{name: "tab in key", in: "{\"wid\th\":1}", want: "invalid JSON at offset 5: control character in string"},
		{name: "unit separator in key", in: "{\"a\x1fb\":1}", want: "invalid JSON at offset 3: control character in string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := paramsjson.Parse([]byte(tt.in))
			if err == nil {
				t.Fatalf("Parse(%.64q) error = nil, want %q", tt.in, tt.want)
			}
			if got := err.Error(); got != tt.want {
				t.Errorf("Parse(%.64q) error = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
		err  string
	}{
		{name: "empty", in: `""`},
		{name: "letters", in: `"Ab 1"`, want: "Ab 1"},
		{name: "characters that need no escape", in: "\" !#[]~\x7f/\"", want: " !#[]~\x7f/"},
		{name: "two, three and four bytes", in: "\"\u00e9\u3042\U00020bb7\"", want: "\u00e9\u3042\U00020bb7"},
		{name: "every short escape", in: `"\"\\\/\b\f\n\r\t"`, want: "\"\\/\b\f\n\r\t"},
		{name: "between letters", in: `"a\nb\\nc"`, want: "a\nb\\nc"},
		{name: "smallest code point", in: `"\u0000"`, want: "\x00"},
		{name: "letter by its code point", in: `"\u0041b"`, want: "Ab"},
		{name: "lower and upper case hex", in: `"\u3aBc\u3AbC"`, want: "\u3abc\u3abc"},
		{name: "just below the surrogates", in: `"\ud7ff"`, want: "\ud7ff"},
		{name: "just above the surrogates", in: `"\ue000"`, want: "\ue000"},
		{name: "largest without a pair", in: `"\uffff"`, want: "\uffff"},
		{name: "replacement character", in: `"\ufffd"`, want: "\ufffd"},
		{name: "smallest pair", in: `"\ud800\udc00"`, want: "\U00010000"},
		{name: "pair in the middle", in: `"a\ud842\udfb7b"`, want: "a\U00020bb7b"},
		{name: "largest pair", in: `"\udbff\udfff"`, want: "\U0010ffff"},
		{
			name: "200 pairs", in: `"` + strings.Repeat(`\ud83d\ude00`, 200) + `"`,
			want: strings.Repeat("\U0001f600", 200),
		},
		{name: "null", in: `null`, err: "text must be a string, got null"},
		{name: "number", in: `1`, err: "text must be a string"},
		{name: "nothing", in: ``, err: "text must be a string"},
		{name: "two strings", in: `"a""b"`, err: "text must be a string"},
		{name: "letter after the string", in: `"a"b`, err: "text must be a string"},
		{name: "unterminated", in: `"a`, err: "invalid JSON at offset 11: unterminated string"},
		{name: "unterminated after an escape", in: `"\n`, err: "invalid JSON at offset 12: unterminated string"},
		{name: "ends in an escape", in: `"\`, err: "invalid JSON at offset 11: invalid escape in string"},
		{name: "ends in a code point", in: `"\u004`, err: "invalid JSON at offset 12: invalid escape in string"},
		{name: "unknown escape", in: `"\x41"`, err: "invalid JSON at offset 11: invalid escape in string"},
		{name: "upper case escape", in: `"\N"`, err: "invalid JSON at offset 11: invalid escape in string"},
		{name: "escaped single quote", in: `"\'"`, err: "invalid JSON at offset 11: invalid escape in string"},
		{name: "three digits", in: `"\u004"`, err: "invalid JSON at offset 12: invalid escape in string"},
		{name: "digit that is not hex", in: `"\u004g"`, err: "invalid JSON at offset 12: invalid escape in string"},
		{name: "sign in a code point", in: `"\u+041"`, err: "invalid JSON at offset 12: invalid escape in string"},
		{name: "underscore in a code point", in: `"\u0_41"`, err: "invalid JSON at offset 12: invalid escape in string"},
		{name: "high surrogate alone", in: `"\ud800"`, err: "invalid JSON at offset 16: unpaired surrogate in string"},
		{name: "last high surrogate alone", in: `"\udbffa"`, err: "invalid JSON at offset 16: unpaired surrogate in string"},
		{name: "low surrogate alone", in: `"\udc00"`, err: "invalid JSON at offset 16: unpaired surrogate in string"},
		{
			name: "high surrogate before a newline", in: `"\ud800\n"`,
			err: "invalid JSON at offset 17: unpaired surrogate in string",
		},
		{
			name: "high surrogate before a letter", in: `"\ud800\u0041"`,
			err: "invalid JSON at offset 22: unpaired surrogate in string",
		},
		{
			name: "high surrogate before a broken escape", in: `"\ud800\udc0"`,
			err: "invalid JSON at offset 18: unpaired surrogate in string",
		},
		{
			name: "surrogates in the wrong order", in: `"\udc00\ud800"`,
			err: "invalid JSON at offset 22: unpaired surrogate in string",
		},
		{name: "newline", in: "\"a\nb\"", err: "invalid JSON at offset 11: control character in string"},
		{name: "unit separator", in: "\"\x1f\"", err: "invalid JSON at offset 10: control character in string"},
		{name: "invalid UTF-8", in: "\"\xff\"", err: "invalid JSON at offset 11: invalid UTF-8 in string"},
		{name: "cut UTF-8", in: "\"\xe3\x81\"", err: "invalid JSON at offset 12: invalid UTF-8 in string"},
		{name: "surrogate in UTF-8", in: "\"\xed\xa0\x80\"", err: "invalid JSON at offset 13: invalid UTF-8 in string"},
		{
			name: "UTF-8 cut by an escape", in: "\"\xe3\\n\x81\x82\"",
			err: "invalid JSON at offset 11: invalid UTF-8 in string",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			in := `{"text": ` + tt.in + ` }`
			// 途中で切れた文字列では、後ろの } まで文字に入ってしまう
			if strings.HasPrefix(tt.name, "unterminated") || strings.HasPrefix(tt.name, "ends in") {
				in = `{"text": ` + tt.in
			}
			got, err := paramsjson.Parse([]byte(in))
			if tt.err != "" {
				if err == nil || err.Error() != tt.err {
					t.Errorf("Parse(%q) error = %v, want %q", in, err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q) error = %v, want nil", in, err)
			}
			if got.Text != tt.want {
				t.Errorf("Parse(%q) text = %q, want %q", in, got.Text, tt.want)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		`{}`,
		`{"widthMm":120,"heightMm":80,"baseMm":2.6,"raiseMm":0,"layerMm":0.2,"firstLayerMm":0.28}`,
		`{"widthMm":1e39}`,
		`{"widthMm":-0}`,
		`{"raiseMm":1e-300}`,
		`{"raiseMm":1e-400}`,
		`{"raiseMm":0e-400}`,
		`{"widthMm":1,"widthMm":2}`,
		`{"widthMm":null}`,
		`{"tab":true,"heightMm":171}`,
		`{"tab": false }`,
		`{"tab":null}`,
		`{"tab":1}`,
		`{"text":"a\nb \"\\\/\b\f\r\t","textMm":12.5}`,
		`{"text":"\u3042\ud842\udfb7"}`,
		`{"text":"\ud800"}`,
		`{"text":null}`,
		"{\"text\":\"\u3042\xff\"}",
		`{"x":1}`,
		`{"widthMm":120,"x":1}`,
		`{"widthMm":120,"WidthMm":1}`,
		`null`,
		`{} {}`,
		`{"width\u004dm":1}`,
		`{"\ud83d\ude00":1}`,
		`{"widthMm":-0.0e+00}`,
		`{"widthMm":01}`,
		"\t{ \"baseMm\" : 2 }\n",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := paramsjson.Parse(data)
		checkAgainstEncodingJSON(t, data, p, err)
		if err != nil {
			if p != (params.Params{}) {
				t.Fatalf("error %v with non-zero params %+v", err, p)
			}
			return
		}
		checkRoundTrip(t, p)
		checkValidate(t, p)
	})
}

// 受理したものは encoding/json でも同じ値で受理される。
// 逆向きは、エスケープしたキー・対になっていないサロゲート・不正な UTF-8 を受け付けない分だけ狭いので、
// \ を含まない正しい UTF-8 に限って比べる
func checkAgainstEncodingJSON(t *testing.T, data []byte, p params.Params, err error) {
	t.Helper()
	want, wantErr := parseWithEncodingJSON(data)
	if err == nil && (wantErr != nil || !sameBits(p, want)) {
		t.Fatalf("Parse(%q) = %+v, encoding/json: %+v, %v", data, p, want, wantErr)
	}
	if err != nil && wantErr == nil && !bytes.Contains(data, []byte(`\`)) && utf8.Valid(data) {
		t.Fatalf("Parse(%q): %v, encoding/json accepted %+v", data, err, want)
	}
}

func checkRoundTrip(t *testing.T, p params.Params) {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"widthMm": p.WidthMM, "heightMm": p.HeightMM, "baseMm": p.BaseMM, "raiseMm": p.RaiseMM,
		"layerMm": p.LayerMM, "firstLayerMm": p.FirstLayerMM, "tab": p.Tab, "text": p.Text, "textMm": p.TextMM,
	})
	if err != nil {
		t.Fatalf("marshal %+v: %v", p, err)
	}
	if q, qErr := paramsjson.Parse(b); qErr != nil || q != p {
		t.Fatalf("round trip of %+v = %+v, %v", p, q, qErr)
	}
}

func checkValidate(t *testing.T, p params.Params) {
	t.Helper()
	warns, err := p.Validate()
	if err != nil {
		return
	}
	if warns == nil {
		t.Fatal("warnings is nil")
	}
	if !acceptable(p) {
		t.Fatalf("Validate accepted %+v", p)
	}
	maxHeight := 180.0
	if p.Tab {
		maxHeight = 170
	}
	if exceeds := p.WidthMM > 180 || p.HeightMM > maxHeight; exceeds != slices.Contains(warns, params.WarnExceedsBed) {
		t.Fatalf("exceeds_bed = %v for %+v", !exceeds, p)
	}
}

// 境界は Validate の定数を使わず、リテラルで書き直す
func acceptable(p params.Params) bool {
	inRange := func(v float64) bool { return v >= 0.1 && v <= 1000 }
	layer := func(v float64) bool { return v >= 0.05 && v <= 1 }
	return inRange(p.WidthMM) && inRange(p.HeightMM) && inRange(p.BaseMM) && (p.RaiseMM == 0 || inRange(p.RaiseMM)) &&
		layer(p.LayerMM) && layer(p.FirstLayerMM)
}

func sameBits(a, b params.Params) bool {
	return a.Tab == b.Tab && a.Text == b.Text && a.LogoArea == b.LogoArea &&
		math.Float64bits(a.TextMM) == math.Float64bits(b.TextMM) &&
		math.Float64bits(a.WidthMM) == math.Float64bits(b.WidthMM) &&
		math.Float64bits(a.HeightMM) == math.Float64bits(b.HeightMM) &&
		math.Float64bits(a.BaseMM) == math.Float64bits(b.BaseMM) &&
		math.Float64bits(a.RaiseMM) == math.Float64bits(b.RaiseMM) &&
		math.Float64bits(a.LayerMM) == math.Float64bits(b.LayerMM) &&
		math.Float64bits(a.FirstLayerMM) == math.Float64bits(b.FirstLayerMM)
}

func parseWithEncodingJSON(data []byte) (params.Params, error) {
	if len(data) > 4096 {
		return params.Params{}, errors.New("too large")
	}
	p := params.Default()
	fields := map[string]any{
		"tab":  &p.Tab,
		"text": &p.Text,

		"logoArea": &p.LogoArea,

		"widthMm":  &p.WidthMM,
		"heightMm": &p.HeightMM,
		"baseMm":   &p.BaseMM,
		"raiseMm":  &p.RaiseMM,

		"layerMm":      &p.LayerMM,
		"firstLayerMm": &p.FirstLayerMM,

		"textMm": &p.TextMM,
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return params.Params{}, fmt.Errorf("read the opening brace: %w", err)
	}
	if tok != json.Delim('{') {
		return params.Params{}, errors.New("not an object")
	}
	seen := map[string]bool{}
	for dec.More() {
		if err := decodeMember(dec, fields, seen); err != nil {
			return params.Params{}, err
		}
	}
	if _, err := dec.Token(); err != nil {
		return params.Params{}, fmt.Errorf("read the closing brace: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return params.Params{}, errors.New("trailing data")
	}
	return p, nil
}

func decodeMember(dec *json.Decoder, fields map[string]any, seen map[string]bool) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("read a key: %w", err)
	}
	// オブジェクトの中で More が真なら、次のトークンはキーの文字列になる
	key, ok := tok.(string)
	if !ok {
		return fmt.Errorf("key is %T, want string", tok)
	}
	dst, ok := fields[key]
	if !ok || seen[key] {
		return fmt.Errorf("unknown or duplicate key %q", key)
	}
	seen[key] = true
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return fmt.Errorf("read the value of %q: %w", key, err)
	}
	if string(raw) == "null" {
		return errors.New("null")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode the value of %q: %w", key, err)
	}
	if underflows(dst, raw) {
		return errors.New("underflow")
	}
	return nil
}

func underflows(dst any, raw []byte) bool {
	v, ok := dst.(*float64)
	mantissa, _, _ := bytes.Cut(bytes.ToLower(raw), []byte("e"))
	return ok && *v == 0 && bytes.ContainsAny(mantissa, "123456789")
}
