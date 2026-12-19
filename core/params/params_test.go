package params

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	below := func(v float64) float64 { return math.Nextafter(v, math.Inf(-1)) }
	above := func(v float64) float64 { return math.Nextafter(v, math.Inf(1)) }
	// 定数を少しでも動かしたら落ちるよう、境界はリテラルで書き、すぐ隣の float64 も試す
	tests := []struct {
		name     string
		mod      func(*Params)
		wantErr  bool
		wantWarn []string
	}{
		{name: "default", mod: func(*Params) {}},
		{name: "zero width", mod: func(p *Params) { p.WidthMM = 0 }, wantErr: true},
		{name: "negative height", mod: func(p *Params) { p.HeightMM = -1 }, wantErr: true},
		{name: "NaN width", mod: func(p *Params) { p.WidthMM = nan }, wantErr: true},
		{name: "Inf height", mod: func(p *Params) { p.HeightMM = inf }, wantErr: true},
		{name: "huge width", mod: func(p *Params) { p.WidthMM = 1e39 }, wantErr: true},
		{name: "tiny width", mod: func(p *Params) { p.WidthMM = 1e-50 }, wantErr: true},
		{name: "width below min", mod: func(p *Params) { p.WidthMM = below(0.1) }, wantErr: true},
		{name: "width at min", mod: func(p *Params) { p.WidthMM = 0.1 }},
		{name: "height at max", mod: func(p *Params) { p.HeightMM = 1000 }, wantWarn: []string{WarnExceedsBed}},
		{name: "height above max", mod: func(p *Params) { p.HeightMM = above(1000) }, wantErr: true},
		{name: "zero base", mod: func(p *Params) { p.BaseMM = 0 }, wantErr: true},
		{name: "NaN base", mod: func(p *Params) { p.BaseMM = nan }, wantErr: true},
		{name: "huge base", mod: func(p *Params) { p.BaseMM = 1e39 }, wantErr: true},
		{name: "base below min dim", mod: func(p *Params) { p.BaseMM = below(0.1) }, wantErr: true},
		{name: "base above max dim", mod: func(p *Params) { p.BaseMM = above(1000) }, wantErr: true},
		{name: "negative raise", mod: func(p *Params) { p.RaiseMM = -1 }, wantErr: true},
		{name: "NaN raise", mod: func(p *Params) { p.RaiseMM = nan }, wantErr: true},
		{name: "Inf raise", mod: func(p *Params) { p.RaiseMM = inf }, wantErr: true},
		{name: "zero raise", mod: func(p *Params) { p.RaiseMM = 0 }},
		{name: "smallest positive raise", mod: func(p *Params) { p.RaiseMM = above(0) }, wantErr: true},
		{name: "tiny raise", mod: func(p *Params) { p.RaiseMM = 1e-300 }, wantErr: true},
		{name: "raise below min", mod: func(p *Params) { p.RaiseMM = below(0.1) }, wantErr: true},
		{name: "raise at min", mod: func(p *Params) { p.RaiseMM = 0.1 }},
		{name: "raise at max", mod: func(p *Params) { p.RaiseMM = 1000 }},
		{name: "raise above max", mod: func(p *Params) { p.RaiseMM = above(1000) }, wantErr: true},
		{name: "fits bed exactly", mod: func(p *Params) { p.WidthMM, p.HeightMM = 180, 180 }},
		{name: "width exceeds bed", mod: func(p *Params) { p.WidthMM = above(180) }, wantWarn: []string{WarnExceedsBed}},
		{name: "height exceeds bed", mod: func(p *Params) { p.HeightMM = above(180) }, wantWarn: []string{WarnExceedsBed}},
		{name: "base at min", mod: func(p *Params) { p.BaseMM = 2.4 }},
		{name: "base below min", mod: func(p *Params) { p.BaseMM = below(2.4) }, wantWarn: []string{WarnBaseTooThin}},
		{name: "base at max", mod: func(p *Params) { p.BaseMM = 3.0 }},
		{name: "base above max", mod: func(p *Params) { p.BaseMM = above(3.0) }, wantWarn: []string{WarnBaseTooThick}},
		{
			name:     "several warnings",
			mod:      func(p *Params) { p.WidthMM, p.BaseMM = 200, 1 },
			wantWarn: []string{WarnExceedsBed, WarnBaseTooThin},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Default()
			tt.mod(&p)
			warns, err := p.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(warns, tt.wantWarn) {
				t.Fatalf("warnings = %v, want %v", warns, tt.wantWarn)
			}
		})
	}
}

func TestParse(t *testing.T) {
	def := Default()
	ok := []struct {
		in   string
		want Params
	}{
		{`{}`, def},
		{` { } `, def},
		{`{"widthMm":120}`, Params{WidthMM: 120, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: def.RaiseMM}},
		{`{"widthMm":1,"heightMm":2,"baseMm":3,"raiseMm":0}`, Params{WidthMM: 1, HeightMM: 2, BaseMM: 3, RaiseMM: 0}},
		{"{\"baseMm\": 2.5e0}\n", Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2.5, RaiseMM: def.RaiseMM}},
		{"\t{\r\n\"raiseMm\"\t:\n0 ,\"baseMm\":-0.5E-1}\r\n", Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: -0.05, RaiseMM: 0}},
		{"{\"baseMm\":2\t}", Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2, RaiseMM: def.RaiseMM}},
		{"{\"baseMm\":2\n}", Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2, RaiseMM: def.RaiseMM}},
		{"{\"baseMm\":2\r,\"raiseMm\":0 }", Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2, RaiseMM: 0}},
		{`{"raiseMm":0e-400}`, Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: 0}},
		{`{"raiseMm":-0.000e-999}`, Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: 0}},
		{`{"raiseMm":5e-324}`, Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: 5e-324}},
		{`{"baseMm":2}` + strings.Repeat(" ", 4096-len(`{"baseMm":2}`)), Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2, RaiseMM: def.RaiseMM}},
	}
	for _, tt := range ok {
		got, err := Parse([]byte(tt.in))
		if err != nil {
			t.Errorf("Parse(%s): %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Parse(%s) = %+v, want %+v", tt.in, got, tt.want)
		}
	}

	for _, in := range []string{
		``,
		`null`,
		`[]`,
		`1`,
		`"x"`,
		`{`,
		`{"widthMm":}`,
		`{"width":10}`,
		`{"WIDTHMM":10}`,
		`{"widthmm":10}`,
		`{"widthMm":1,"widthMm":2}`,
		`{"widthMm":null}`,
		`{"widthMm":"10"}`,
		`{"widthMm":[10]}`,
		`{"widthMm":1e400}`,
		`{} {}`,
		`{}x`,
		`{}]`,
		`{"widthMm":1,}`,
		`{"widthMm":1`,
		`{"widthMm":1 `,
		`{"widthMm":null`,
		`{,}`,
		`{"widthMm" 1}`,
		`{"widthMm":1 "heightMm":2}`,
		`{'widthMm':1}`,
		`{widthMm:1}`,
		`{"widthMm":01}`,
		`{"widthMm":+1}`,
		`{"widthMm":.5}`,
		`{"widthMm":1.}`,
		`{"widthMm":1e}`,
		`{"widthMm":-}`,
		`{"widthMm":0x10}`,
		`{"widthMm":1_0}`,
		`{"widthMm":NaN}`,
		`{"widthMm":Infinity}`,
		`{"widthMm":true}`,
		`{"widthMm":nul}`,
		`{"widthMm\u0000":1}`,
		`{"width\u004dm":1}`,
		`{"widthMm\/":1}`,
		`{"width\x4dm":1}`,
		`{"width\u004":1}`,
		"{\"width\tMm\":1}",
		"\xef\xbb\xbf{}",
		"{}\x00",
		"{\f}",
	} {
		if p, err := Parse([]byte(in)); err == nil {
			t.Errorf("Parse(%s) = %+v, want error", in, p)
		}
	}
}

// smoke と画面がこの文言を使うので固定する。オフセット付きの構文エラーは接頭辞 invalid JSON だけを固定する
func TestParseErrorMessages(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{`null`, "params must be a JSON object"},
		{`[]`, "params must be a JSON object"},
		{`{"width":1}`, `unknown key "width"`},
		{`{"widthMm":1,"widthMm":2}`, `duplicate key "widthMm"`},
		{`{"widthMm":null}`, "widthMm must be a number, got null"},
		{`{"heightMm":"1"}`, "heightMm must be a number"},
		{`{"baseMm":-}`, "baseMm must be a number"},
		{`{"baseMm":1.}`, "baseMm must be a number"},
		{`{"raiseMm":1e}`, "raiseMm must be a number"},
		{`{"widthMm":01}`, "widthMm must be a number"},
		{`{"widthMm":-01}`, "widthMm must be a number"},
		{`{"widthMm":0x10}`, "widthMm must be a number"},
		{`{"widthMm":1_0}`, "widthMm must be a number"},
		{`{"widthMm":12a}`, "widthMm must be a number"},
		{`{"widthMm":1.5.5}`, "widthMm must be a number"},
		{`{"widthMm":1e5e5}`, "widthMm must be a number"},
		{`{"widthMm":1 2}`, "widthMm must be a number"},
		{`{"widthMm":1]`, "widthMm must be a number"},
		{`{"widthMm":nullx}`, "widthMm must be a number"},
		{`{"widthMm":null }`, "widthMm must be a number, got null"},
		{`{"widthMm":1e400}`, "widthMm is out of range"},
		{`{"widthMm":-1e400}`, "widthMm is out of range"},
		{`{"widthMm":1e-400}`, "widthMm is out of range"},
		{`{"raiseMm":-0.0001e-400}`, "raiseMm is out of range"},
		{`{"raiseMm":2e-324}`, "raiseMm is out of range"},
		{`{"` + strings.Repeat("a", 100) + `":1}`, `unknown key "` + strings.Repeat("a", 32) + `"`},
		{`{"baseMm":2}` + strings.Repeat(" ", 4097-len(`{"baseMm":2}`)), "params must be at most 4096 bytes"},
		{strings.Repeat("x", 8<<20), "params must be at most 4096 bytes"},
		{`{} {}`, "unexpected data after the JSON object"},
	} {
		_, err := Parse([]byte(tt.in))
		if err == nil || err.Error() != tt.want {
			t.Errorf("Parse(%s): err = %v, want %q", tt.in, err, tt.want)
		}
	}

	for _, in := range []string{`{`, `{"widthMm" 1}`, `{"widthMm":1,}`, `{"wid\th":1}`} {
		_, err := Parse([]byte(in))
		if err == nil || !strings.HasPrefix(err.Error(), "invalid JSON") {
			t.Errorf("Parse(%s): err = %v, want invalid JSON …", in, err)
		}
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
		p, err := Parse(data)

		// 受理したものは encoding/json でも同じ値で受理される。
		// 逆向きは、エスケープしたキーを受け付けない分だけ狭いので、\ を含まない入力に限って比べる
		want, wantErr := parseWithEncodingJSON(data)
		if err == nil && (wantErr != nil || !sameBits(p, want)) {
			t.Fatalf("Parse(%q) = %+v, encoding/json: %+v, %v", data, p, want, wantErr)
		}
		if err != nil && wantErr == nil && !bytes.Contains(data, []byte(`\`)) {
			t.Fatalf("Parse(%q): %v, encoding/json accepted %+v", data, err, want)
		}

		if err != nil {
			if p != (Params{}) {
				t.Fatalf("error %v with non-zero params %+v", err, p)
			}
			return
		}

		b, err := json.Marshal(map[string]float64{
			"widthMm": p.WidthMM, "heightMm": p.HeightMM, "baseMm": p.BaseMM, "raiseMm": p.RaiseMM,
		})
		if err != nil {
			t.Fatalf("marshal %+v: %v", p, err)
		}
		if q, err := Parse(b); err != nil || q != p {
			t.Fatalf("round trip of %+v = %+v, %v", p, q, err)
		}

		warns, err := p.Validate()
		if err != nil {
			return
		}
		if warns == nil {
			t.Fatal("warnings is nil")
		}
		for _, v := range []float64{p.WidthMM, p.HeightMM, p.BaseMM} {
			if !(v >= 0.1 && v <= 1000) {
				t.Fatalf("Validate accepted %+v", p)
			}
		}
		if !(p.RaiseMM == 0 || (p.RaiseMM >= 0.1 && p.RaiseMM <= 1000)) {
			t.Fatalf("Validate accepted raiseMm %g", p.RaiseMM)
		}
		if exceeds := p.WidthMM > 180 || p.HeightMM > 180; exceeds != slices.Contains(warns, WarnExceedsBed) {
			t.Fatalf("exceeds_bed = %v for %+v", !exceeds, p)
		}
	})
}

func sameBits(a, b Params) bool {
	return math.Float64bits(a.WidthMM) == math.Float64bits(b.WidthMM) &&
		math.Float64bits(a.HeightMM) == math.Float64bits(b.HeightMM) &&
		math.Float64bits(a.BaseMM) == math.Float64bits(b.BaseMM) &&
		math.Float64bits(a.RaiseMM) == math.Float64bits(b.RaiseMM)
}

// parseWithEncodingJSON は差分のファズの基準
func parseWithEncodingJSON(data []byte) (Params, error) {
	if len(data) > 4096 {
		return Params{}, fmt.Errorf("too large")
	}
	p := Default()
	fields := map[string]*float64{
		"widthMm":  &p.WidthMM,
		"heightMm": &p.HeightMM,
		"baseMm":   &p.BaseMM,
		"raiseMm":  &p.RaiseMM,
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil {
		return Params{}, err
	} else if tok != json.Delim('{') {
		return Params{}, fmt.Errorf("not an object")
	}
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return Params{}, err
		}
		key, _ := tok.(string)
		dst, ok := fields[key]
		if !ok || seen[key] {
			return Params{}, fmt.Errorf("unknown or duplicate key %q", key)
		}
		seen[key] = true
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return Params{}, err
		}
		if string(raw) == "null" {
			return Params{}, fmt.Errorf("null")
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return Params{}, err
		}
		mantissa, _, _ := bytes.Cut(bytes.ToLower(raw), []byte("e"))
		if *dst == 0 && bytes.ContainsAny(mantissa, "123456789") {
			return Params{}, fmt.Errorf("underflow")
		}
	}
	if _, err := dec.Token(); err != nil {
		return Params{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return Params{}, fmt.Errorf("trailing data")
	}
	return p, nil
}
