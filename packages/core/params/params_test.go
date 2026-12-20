package params_test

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

	"github.com/rymiyamoto/plate-forge/packages/core/params"
)

func TestValidate(t *testing.T) {
	t.Parallel()
	nan, inf := math.NaN(), math.Inf(1)
	below := func(v float64) float64 { return math.Nextafter(v, math.Inf(-1)) }
	above := func(v float64) float64 { return math.Nextafter(v, math.Inf(1)) }
	// 定数を少しでも動かしたら落ちるよう、境界はリテラルで書き、すぐ隣の float64 も試す
	tests := []struct {
		name     string
		mod      func(*params.Params)
		wantErr  bool
		wantWarn []string
	}{
		{name: "default", mod: func(*params.Params) {}},
		{name: "zero width", mod: func(p *params.Params) { p.WidthMM = 0 }, wantErr: true},
		{name: "negative height", mod: func(p *params.Params) { p.HeightMM = -1 }, wantErr: true},
		{name: "NaN width", mod: func(p *params.Params) { p.WidthMM = nan }, wantErr: true},
		{name: "Inf height", mod: func(p *params.Params) { p.HeightMM = inf }, wantErr: true},
		{name: "huge width", mod: func(p *params.Params) { p.WidthMM = 1e39 }, wantErr: true},
		{name: "tiny width", mod: func(p *params.Params) { p.WidthMM = 1e-50 }, wantErr: true},
		{name: "width below min", mod: func(p *params.Params) { p.WidthMM = below(0.1) }, wantErr: true},
		{name: "width at min", mod: func(p *params.Params) { p.WidthMM = 0.1 }},
		{name: "width in middle", mod: func(p *params.Params) { p.WidthMM = 500 }, wantWarn: []string{params.WarnExceedsBed}},
		{name: "width at max", mod: func(p *params.Params) { p.WidthMM = 1000 }, wantWarn: []string{params.WarnExceedsBed}},
		{name: "width above max", mod: func(p *params.Params) { p.WidthMM = above(1000) }, wantErr: true},
		{name: "height below min", mod: func(p *params.Params) { p.HeightMM = below(0.1) }, wantErr: true},
		{name: "height at min", mod: func(p *params.Params) { p.HeightMM = 0.1 }},
		{
			name:     "height in middle",
			mod:      func(p *params.Params) { p.HeightMM = 500 },
			wantWarn: []string{params.WarnExceedsBed},
		},
		{name: "height at max", mod: func(p *params.Params) { p.HeightMM = 1000 }, wantWarn: []string{params.WarnExceedsBed}},
		{name: "height above max", mod: func(p *params.Params) { p.HeightMM = above(1000) }, wantErr: true},
		{name: "zero base", mod: func(p *params.Params) { p.BaseMM = 0 }, wantErr: true},
		{name: "NaN base", mod: func(p *params.Params) { p.BaseMM = nan }, wantErr: true},
		{name: "huge base", mod: func(p *params.Params) { p.BaseMM = 1e39 }, wantErr: true},
		{name: "base below min dim", mod: func(p *params.Params) { p.BaseMM = below(0.1) }, wantErr: true},
		{name: "base at min dim", mod: func(p *params.Params) { p.BaseMM = 0.1 }, wantWarn: []string{params.WarnBaseTooThin}},
		{
			name:     "base in middle of dims",
			mod:      func(p *params.Params) { p.BaseMM = 500 },
			wantWarn: []string{params.WarnBaseTooThick},
		},
		{
			name:     "base at max dim",
			mod:      func(p *params.Params) { p.BaseMM = 1000 },
			wantWarn: []string{params.WarnBaseTooThick},
		},
		{name: "base above max dim", mod: func(p *params.Params) { p.BaseMM = above(1000) }, wantErr: true},
		{name: "negative raise", mod: func(p *params.Params) { p.RaiseMM = -1 }, wantErr: true},
		{name: "raise just below zero", mod: func(p *params.Params) { p.RaiseMM = below(0) }, wantErr: true},
		{name: "NaN raise", mod: func(p *params.Params) { p.RaiseMM = nan }, wantErr: true},
		{name: "Inf raise", mod: func(p *params.Params) { p.RaiseMM = inf }, wantErr: true},
		{name: "zero raise", mod: func(p *params.Params) { p.RaiseMM = 0 }},
		{name: "smallest positive raise", mod: func(p *params.Params) { p.RaiseMM = above(0) }, wantErr: true},
		{name: "tiny raise", mod: func(p *params.Params) { p.RaiseMM = 1e-300 }, wantErr: true},
		{name: "raise below min", mod: func(p *params.Params) { p.RaiseMM = below(0.1) }, wantErr: true},
		{name: "raise at min", mod: func(p *params.Params) { p.RaiseMM = 0.1 }},
		{name: "raise in middle", mod: func(p *params.Params) { p.RaiseMM = 500 }},
		{name: "raise at max", mod: func(p *params.Params) { p.RaiseMM = 1000 }},
		{name: "raise above max", mod: func(p *params.Params) { p.RaiseMM = above(1000) }, wantErr: true},
		{name: "fits bed exactly", mod: func(p *params.Params) { p.WidthMM, p.HeightMM = 180, 180 }},
		{name: "fits bed with room", mod: func(p *params.Params) { p.WidthMM, p.HeightMM = 90, 90 }},
		{
			name:     "width exceeds bed",
			mod:      func(p *params.Params) { p.WidthMM = above(180) },
			wantWarn: []string{params.WarnExceedsBed},
		},
		{
			name:     "height exceeds bed",
			mod:      func(p *params.Params) { p.HeightMM = above(180) },
			wantWarn: []string{params.WarnExceedsBed},
		},
		{name: "base at min", mod: func(p *params.Params) { p.BaseMM = 2.4 }},
		{name: "base in middle", mod: func(p *params.Params) { p.BaseMM = 2.7 }},
		{
			name:     "base below min",
			mod:      func(p *params.Params) { p.BaseMM = below(2.4) },
			wantWarn: []string{params.WarnBaseTooThin},
		},
		{name: "base at max", mod: func(p *params.Params) { p.BaseMM = 3.0 }},
		{
			name:     "base above max",
			mod:      func(p *params.Params) { p.BaseMM = above(3.0) },
			wantWarn: []string{params.WarnBaseTooThick},
		},
		{
			name:     "several warnings",
			mod:      func(p *params.Params) { p.WidthMM, p.BaseMM = 200, 1 },
			wantWarn: []string{params.WarnExceedsBed, params.WarnBaseTooThin},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			tt.mod(&p)
			warns, err := p.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("%+v.Validate() error = %v, wantErr %v", p, err, tt.wantErr)
			}
			if !slices.Equal(warns, tt.wantWarn) {
				t.Errorf("%+v.Validate() warnings = %v, want %v", p, warns, tt.wantWarn)
			}
		})
	}
}

// 画面がこの文言を出すので固定する
func TestValidateErrorMessages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		p    params.Params
		want string
	}{
		{
			name: "width",
			p:    params.Params{WidthMM: 0, HeightMM: 1, BaseMM: 1},
			want: "widthMm must be between 0.1 and 1000 mm: 0",
		},
		{
			name: "height",
			p:    params.Params{WidthMM: 1, HeightMM: 1001, BaseMM: 1},
			want: "heightMm must be between 0.1 and 1000 mm: 1001",
		},
		{
			name: "base",
			p:    params.Params{WidthMM: 1, HeightMM: 1, BaseMM: 0.05},
			want: "baseMm must be between 0.1 and 1000 mm: 0.05",
		},
		{
			name: "raise",
			p:    params.Params{WidthMM: 1, HeightMM: 1, BaseMM: 1, RaiseMM: -1},
			want: "raiseMm must be 0 or between 0.1 and 1000 mm: -1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.p.Validate()
			if err == nil || err.Error() != tt.want {
				t.Errorf("%+v.Validate() error = %v, want %q", tt.p, err, tt.want)
			}
		})
	}
}

// 画面の初期値と警告の文言の対応がこの値に依存するので固定する
func TestContractValues(t *testing.T) {
	t.Parallel()
	want := params.Params{WidthMM: 170, HeightMM: 100, BaseMM: 2.6, RaiseMM: 1.6}
	if got := params.Default(); got != want {
		t.Errorf("Default() = %+v, want %+v", got, want)
	}
	tests := []struct{ name, got, want string }{
		{name: "exceeds bed", got: params.WarnExceedsBed, want: "exceeds_bed"},
		{name: "base too thin", got: params.WarnBaseTooThin, want: "base_too_thin"},
		{name: "base too thick", got: params.WarnBaseTooThick, want: "base_too_thick"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	def := params.Default()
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
			want: params.Params{WidthMM: 9, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: def.RaiseMM},
		},
		{
			name: "space after comma",
			in:   `{"widthMm":1, "heightMm":2}`,
			want: params.Params{WidthMM: 1, HeightMM: 2, BaseMM: def.BaseMM, RaiseMM: def.RaiseMM},
		},
		{
			name: "largest float64",
			in:   `{"widthMm":1.7976931348623157e308}`,
			want: params.Params{WidthMM: math.MaxFloat64, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: def.RaiseMM},
		},
		{
			name: "small normal number",
			in:   `{"raiseMm":1e-300}`,
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: 1e-300},
		},
		{
			name: "half of size limit",
			in:   `{"baseMm":2}` + strings.Repeat(" ", 2048-len(`{"baseMm":2}`)),
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2, RaiseMM: def.RaiseMM},
		},
		{
			name: "one byte under size limit",
			in:   `{"baseMm":2}` + strings.Repeat(" ", 4095-len(`{"baseMm":2}`)),
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2, RaiseMM: def.RaiseMM},
		},
		{
			name: "one key",
			in:   `{"widthMm":120}`,
			want: params.Params{WidthMM: 120, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: def.RaiseMM},
		},
		{
			name: "all keys",
			in:   `{"widthMm":1,"heightMm":2,"baseMm":3,"raiseMm":0}`,
			want: params.Params{WidthMM: 1, HeightMM: 2, BaseMM: 3, RaiseMM: 0},
		},
		{
			name: "exponent and trailing newline",
			in:   "{\"baseMm\": 2.5e0}\n",
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2.5, RaiseMM: def.RaiseMM},
		},
		{
			name: "plus sign in exponent",
			in:   `{"baseMm":0.25e+1}`,
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2.5, RaiseMM: def.RaiseMM},
		},
		{
			name: "negative fraction",
			in:   `{"baseMm":-0.5}`,
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: -0.5, RaiseMM: def.RaiseMM},
		},
		{
			name: "whitespace everywhere",
			in:   "\t{\r\n\"raiseMm\"\t:\n0 ,\"baseMm\":-0.5E-1}\r\n",
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: -0.05, RaiseMM: 0},
		},
		{
			name: "tab after number",
			in:   "{\"baseMm\":2\t}",
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2, RaiseMM: def.RaiseMM},
		},
		{
			name: "newline after number",
			in:   "{\"baseMm\":2\n}",
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2, RaiseMM: def.RaiseMM},
		},
		{
			name: "CR before comma",
			in:   "{\"baseMm\":2\r,\"raiseMm\":0 }",
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2, RaiseMM: 0},
		},
		{
			name: "zero mantissa with huge negative exponent",
			in:   `{"raiseMm":0e-400}`,
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: 0},
		},
		{
			name: "negative zero with huge negative exponent",
			in:   `{"raiseMm":-0.000e-999}`,
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: 0},
		},
		{
			name: "smallest subnormal",
			in:   `{"raiseMm":5e-324}`,
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: 5e-324},
		},
		{
			name: "exactly at size limit",
			in:   `{"baseMm":2}` + strings.Repeat(" ", 4096-len(`{"baseMm":2}`)),
			want: params.Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2, RaiseMM: def.RaiseMM},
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
			got, err := params.Parse([]byte(tt.in))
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
		{name: "space after null", in: `{"widthMm":null }`, want: "widthMm must be a number, got null"},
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
			_, err := params.Parse([]byte(tt.in))
			if err == nil {
				t.Fatalf("Parse(%.64q) error = nil, want %q", tt.in, tt.want)
			}
			if got := err.Error(); got != tt.want {
				t.Errorf("Parse(%.64q) error = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		`{}`,
		`{"widthMm":120,"heightMm":80,"baseMm":2.6,"raiseMm":0}`,
		`{"widthMm":1e39}`,
		`{"widthMm":-0}`,
		`{"raiseMm":1e-300}`,
		`{"raiseMm":1e-400}`,
		`{"raiseMm":0e-400}`,
		`{"widthMm":1,"widthMm":2}`,
		`{"widthMm":null}`,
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
		p, err := params.Parse(data)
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
// 逆向きは、エスケープしたキーを受け付けない分だけ狭いので、\ を含まない入力に限って比べる
func checkAgainstEncodingJSON(t *testing.T, data []byte, p params.Params, err error) {
	t.Helper()
	want, wantErr := parseWithEncodingJSON(data)
	if err == nil && (wantErr != nil || !sameBits(p, want)) {
		t.Fatalf("Parse(%q) = %+v, encoding/json: %+v, %v", data, p, want, wantErr)
	}
	if err != nil && wantErr == nil && !bytes.Contains(data, []byte(`\`)) {
		t.Fatalf("Parse(%q): %v, encoding/json accepted %+v", data, err, want)
	}
}

func checkRoundTrip(t *testing.T, p params.Params) {
	t.Helper()
	b, err := json.Marshal(map[string]float64{
		"widthMm": p.WidthMM, "heightMm": p.HeightMM, "baseMm": p.BaseMM, "raiseMm": p.RaiseMM,
	})
	if err != nil {
		t.Fatalf("marshal %+v: %v", p, err)
	}
	if q, qErr := params.Parse(b); qErr != nil || q != p {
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
	if exceeds := p.WidthMM > 180 || p.HeightMM > 180; exceeds != slices.Contains(warns, params.WarnExceedsBed) {
		t.Fatalf("exceeds_bed = %v for %+v", !exceeds, p)
	}
}

// 境界は Validate の定数を使わず、リテラルで書き直す
func acceptable(p params.Params) bool {
	inRange := func(v float64) bool { return v >= 0.1 && v <= 1000 }
	return inRange(p.WidthMM) && inRange(p.HeightMM) && inRange(p.BaseMM) && (p.RaiseMM == 0 || inRange(p.RaiseMM))
}

func sameBits(a, b params.Params) bool {
	return math.Float64bits(a.WidthMM) == math.Float64bits(b.WidthMM) &&
		math.Float64bits(a.HeightMM) == math.Float64bits(b.HeightMM) &&
		math.Float64bits(a.BaseMM) == math.Float64bits(b.BaseMM) &&
		math.Float64bits(a.RaiseMM) == math.Float64bits(b.RaiseMM)
}

func parseWithEncodingJSON(data []byte) (params.Params, error) {
	if len(data) > 4096 {
		return params.Params{}, errors.New("too large")
	}
	p := params.Default()
	fields := map[string]*float64{
		"widthMm":  &p.WidthMM,
		"heightMm": &p.HeightMM,
		"baseMm":   &p.BaseMM,
		"raiseMm":  &p.RaiseMM,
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

func decodeMember(dec *json.Decoder, fields map[string]*float64, seen map[string]bool) error {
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
	mantissa, _, _ := bytes.Cut(bytes.ToLower(raw), []byte("e"))
	if *dst == 0 && bytes.ContainsAny(mantissa, "123456789") {
		return errors.New("underflow")
	}
	return nil
}
