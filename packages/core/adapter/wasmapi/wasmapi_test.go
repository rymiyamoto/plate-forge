package wasmapi_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	goimage "image"
	"image/png"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/raster"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/stl"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/threemf"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/wasmapi"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

func TestParseParams(t *testing.T) {
	t.Parallel()
	def := params.Default()
	withWidth := func(w float64) params.Params {
		p := def
		p.WidthMM = w
		return p
	}
	tests := []struct {
		name    string
		in      string
		want    params.Params
		wantErr string
	}{
		{name: "empty object", in: `{}`, want: def},
		{name: "one key", in: `{"widthMm":200}`, want: withWidth(200)},
		{
			name:    "width below min",
			in:      `{"widthMm":0.09999999999999999}`,
			wantErr: "widthMm must be between 0.1 and 1000 mm: 0.09999999999999999",
		},
		{name: "width at min", in: `{"widthMm":0.1}`, want: withWidth(0.1)},
		{name: "width in middle", in: `{"widthMm":500}`, want: withWidth(500)},
		{name: "width at max", in: `{"widthMm":1000}`, want: withWidth(1000)},
		{
			name:    "width above max",
			in:      `{"widthMm":1000.0000000000001}`,
			wantErr: "widthMm must be between 0.1 and 1000 mm: 1000.0000000000001",
		},
		{name: "empty input", in: ``, wantErr: "params must be a JSON object"},
		{name: "unterminated object", in: `{`, wantErr: "invalid JSON at offset 1: expected a string"},
		{name: "null", in: `null`, wantErr: "params must be a JSON object"},
		{name: "unknown key", in: `{"x":1}`, wantErr: `unknown key "x"`},
		{name: "null value", in: `{"widthMm":null}`, wantErr: "widthMm must be a number, got null"},
		{name: "negative height", in: `{"heightMm":-1}`, wantErr: "heightMm must be between 0.1 and 1000 mm: -1"},
		{name: "huge width", in: `{"widthMm":1e39}`, wantErr: "widthMm must be between 0.1 and 1000 mm: 1e+39"},
		{name: "tiny raise", in: `{"raiseMm":1e-300}`, wantErr: "raiseMm must be 0 or between 0.1 and 1000 mm: 1e-300"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := wasmapi.ParseParams(tt.in)
			if tt.wantErr != "" {
				if want := "invalid params: " + tt.wantErr; err == nil || err.Error() != want {
					t.Errorf("ParseParams(%q) error = %v, want %q", tt.in, err, want)
				}
				if got != (params.Params{}) {
					t.Errorf("ParseParams(%q) = %+v with error, want zero Params", tt.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseParams(%q) error = %v, want nil", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("ParseParams(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
		})
	}
}

// 20×20 画素の列を、渡した明るさの順に並べる。渡さなければ透明
func image(t *testing.T, levels ...uint8) string {
	t.Helper()
	const size = 20
	img := goimage.NewNRGBA(goimage.Rect(0, 0, max(len(levels), 1)*size, size))
	if len(levels) > 0 {
		for i := range len(img.Pix) / 4 {
			v := levels[i%img.Rect.Dx()/size]
			copy(img.Pix[i*4:], []uint8{v, v, v, 255})
		}
	}
	var b strings.Builder
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestGenerate(t *testing.T) {
	t.Parallel()
	const (
		square  = `<rect x="10" y="10" width="20" height="20"/>`
		text    = `<text>a</text>`
		outside = `<rect x="200" y="0" width="20" height="20"/>`
		white   = `<rect width="100" height="100" fill="#fff"/>`
		// 白地の 4×4 画素に、黒い 1 画素か 2×2 画素
		dots = `<image width="100" height="100" href="data:image/png;base64,` +
			`iVBORw0KGgoAAAANSUhEUgAAAAQAAAAEAQAAAACBiqPTAAAA`
		speck = dots + `EElEQVR42mP4wLCB4QPDBwANyAOBKOpTvgAAAABJRU5ErkJggg=="/>`
		dot   = dots + `D0lEQVR42mP4wDABCD8AAAwIAwE7zApNAAAAAElFTkSuQmCC"/>`
	)
	const signature = "\x89PNG\r\n\x1a\n"
	doc := func(body string) string { return `<svg viewBox="0 0 100 100">` + body + `</svg>` }
	const def, wide, flat, tab = `{}`, `{"widthMm":200}`, `{"raiseMm":0}`, `{"tab":true}`
	base, both := []string{plate.PartBase}, []string{plate.PartBase, plate.PartLogo}
	tests := []struct {
		name      string
		params    string
		logo      string
		wantParts []string
		wantWarn  []string
		wantErr   string
	}{
		{name: "no svg", params: def, wantParts: base, wantWarn: []string{}},
		{name: "image", params: def, logo: image(t, 0, 255), wantParts: both, wantWarn: []string{}},
		{
			name: "image of two tones", params: wide, logo: image(t, 0, 100),
			wantParts: both, wantWarn: []string{params.WarnExceedsBed, raster.WarnTones},
		},
		{
			name: "image on a colored background", params: `{"logoArea":"different"}`, logo: image(t, 0, 255),
			wantParts: both, wantWarn: []string{},
		},
		{
			name: "image in one color", params: `{"logoArea":"different"}`, logo: image(t, 0),
			wantParts: base, wantWarn: []string{wasmapi.WarnImageNoShapes},
		},
		{
			name: "unknown logo area", params: `{"logoArea":"light"}`, logo: image(t, 0),
			wantErr: `invalid params: logoArea must be auto, dark or different: "light"`,
		},
		{
			name: "transparent image", params: def, logo: image(t),
			wantParts: base, wantWarn: []string{wasmapi.WarnImageNoShapes},
		},
		{name: "only the signature", params: def, logo: signature, wantErr: "invalid image: open: png is truncated"},
		{
			name: "cut signature", params: def, logo: signature[:len(signature)-1],
			wantErr: "invalid svg: line 1: not an SVG: text outside the root element",
		},
		{name: "one byte", params: def, logo: "<", wantErr: "invalid svg: line 1: malformed tag"},
		{name: "square", params: def, logo: doc(square), wantParts: both, wantWarn: []string{}},
		{name: "no raise", params: flat, logo: doc(square), wantParts: base, wantWarn: []string{}},
		{
			name: "part of the svg is not read", params: def, logo: doc(square + text),
			wantParts: both, wantWarn: []string{svg.WarnText},
		},
		{
			name: "warnings about the size come first", params: wide, logo: doc(square + text),
			wantParts: both, wantWarn: []string{params.WarnExceedsBed, svg.WarnText},
		},
		{name: "no shapes", params: def, logo: doc(""), wantParts: base, wantWarn: []string{wasmapi.WarnSVGNoShapes}},
		{
			name: "no shapes with the reason", params: wide, logo: doc(text),
			wantParts: base, wantWarn: []string{params.WarnExceedsBed, svg.WarnText, wasmapi.WarnSVGNoShapes},
		},
		{
			name: "outside the viewBox", params: def, logo: doc(outside + text),
			wantParts: base, wantWarn: []string{svg.WarnText, wasmapi.WarnSVGNoShapes},
		},
		{name: "tab", params: tab, wantParts: base, wantWarn: []string{}},
		{name: "tab with a logo", params: tab, logo: doc(square), wantParts: both, wantWarn: []string{}},
		{
			name: "tab that is not a boolean", params: `{"tab":1}`,
			wantErr: "invalid params: tab must be true or false",
		},
		{name: "white background", params: def, logo: doc(white + square), wantParts: both, wantWarn: []string{}},
		{name: "white only", params: def, logo: doc(white), wantParts: both, wantWarn: []string{}},
		{
			name: "white covers everything", params: def, logo: doc(square + white),
			wantParts: base, wantWarn: []string{wasmapi.WarnSVGNoShapes},
		},
		{
			name: "image of a speck", params: def, logo: doc(speck),
			wantParts: base, wantWarn: []string{wasmapi.WarnSVGNoShapes},
		},
		{name: "image of a dot", params: def, logo: doc(dot), wantParts: both, wantWarn: []string{}},
		{name: "not closed", params: def, logo: "<svg>", wantErr: "invalid svg: line 1: <svg> is not closed"},
		{
			name: "invalid params and svg", params: `{"widthMm":0}`, logo: "<",
			wantErr: "invalid params: widthMm must be between 0.1 and 1000 mm: 0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res, err := new(wasmapi.Core).Generate(tt.params, []byte(tt.logo))
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Errorf("Generate() error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Generate() error = %v, want nil", err)
			}
			if got := partNames(res); !slices.Equal(got, tt.wantParts) {
				t.Errorf("Generate() parts = %v, want %v", got, tt.wantParts)
			}
			if res.Warnings == nil || !slices.Equal(res.Warnings, tt.wantWarn) {
				t.Errorf("Generate() warnings = %#v, want %#v", res.Warnings, tt.wantWarn)
			}
		})
	}
}

func TestExport(t *testing.T) {
	t.Parallel()
	const square = `<svg viewBox="0 0 100 100"><rect x="10" y="10" width="20" height="20"/></svg>`
	const badParams = "invalid params: widthMm must be between 0.1 and 1000 mm: 0"
	formats := map[string]func([]plate.Part) []byte{"stl": stl.Write, "3mf": threemf.Write}
	tests := []struct {
		name    string
		format  string
		params  string
		logo    string
		wantErr string
	}{
		{name: "stl of the base", format: "stl", params: `{}`},
		{name: "3mf of the base", format: "3mf", params: `{}`},
		{name: "stl with a logo", format: "stl", params: `{"widthMm":120}`, logo: square},
		{name: "3mf with a logo", format: "3mf", params: `{"widthMm":120}`, logo: square},
		{name: "3mf with an image", format: "3mf", params: `{}`, logo: image(t, 0, 255)},
		{name: "invalid params", format: "stl", params: `{"widthMm":0}`, wantErr: badParams},
		{name: "invalid svg", format: "3mf", params: `{}`, logo: "<", wantErr: "invalid svg: line 1: malformed tag"},
		{name: "no format", format: "", params: `{}`, wantErr: `unknown format ""`},
		{name: "upper case", format: "STL", params: `{}`, wantErr: `unknown format "STL"`},
		{
			name: "long format before invalid params", format: strings.Repeat("a", 33), params: `{"widthMm":0}`,
			wantErr: `unknown format "` + strings.Repeat("a", 32) + `"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := new(wasmapi.Core).Export(tt.format, tt.params, []byte(tt.logo))
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr || got != nil {
					t.Errorf("Export() = %d bytes, %v, want %q", len(got), err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Export() error = %v, want nil", err)
			}
			res, err := new(wasmapi.Core).Generate(tt.params, []byte(tt.logo))
			if err != nil {
				t.Fatal(err)
			}
			if want := formats[tt.format](res.Parts); !bytes.Equal(got, want) {
				t.Errorf("Export() = %d bytes, want the %d bytes of the generated parts", len(got), len(want))
			}
		})
	}
}

func TestExportStand(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		params string
		logo   string
		// 既定と違うときだけ書く
		height  float64
		wantErr string
	}{
		{name: "default", params: `{}`},
		{name: "with tab", params: `{"tab":true}`},
		{name: "another size", params: `{"tab":true,"widthMm":60,"baseMm":3}`},
		{name: "taller", params: `{"tab":true,"heightMm":170}`, height: 170},
		{name: "logo is not read", params: `{"tab":true}`, logo: "<"},
		{
			name: "invalid params", params: `{"tab":true,"widthMm":0}`,
			wantErr: "invalid params: widthMm must be between 0.1 and 1000 mm: 0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := new(wasmapi.Core).Export("stand", tt.params, []byte(tt.logo))
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr || got != nil {
					t.Errorf("Export() = %d bytes, %v, want %q", len(got), err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Export() error = %v, want nil", err)
			}
			p := params.Default()
			if tt.height != 0 {
				p.HeightMM = tt.height
			}
			positions, err := generate.Stand(p)
			if err != nil {
				t.Fatal(err)
			}
			want := stl.Write([]plate.Part{{Positions: positions}})
			if !bytes.Equal(got, want) {
				t.Errorf("Export() = %d bytes, want the %d bytes of the stand", len(got), len(want))
			}
		})
	}
}

// 白と下の塗りが曲線を共有しても、折れ線のずれが残って縮んだり片寄ったりしない
func TestGenerateSharedCurve(t *testing.T) {
	t.Parallel()
	const (
		// 余白を除いて 100×100 mm
		size   = `{"widthMm":125,"heightMm":125}`
		circle = `<circle cx="50" cy="50" r="40"/>`
		square = `<rect x="45" y="45" width="10" height="10"/>`
	)
	tests := []struct {
		name          string
		svg           string
		width, height float64
	}{
		{
			name: "pie", width: 70.711, height: 100,
			svg: circle + `<path fill="#fff" d="M50 50L21.716 21.716A40 40 0 1 1 21.716 78.284Z"/>`,
		},
		{
			name: "chord", width: 28.868, height: 100,
			svg: circle + `<path fill="#fff" d="M30 15.359A40 40 0 1 1 30 84.641Z"/>`,
		},
		{
			name: "turned circle", width: 100, height: 100,
			svg: circle + `<circle cx="50" cy="50" r="40" fill="#fff" transform="rotate(10 50 50)"/>` + square,
		},
		{
			name: "turned ellipse", width: 100, height: 100,
			svg: `<ellipse cx="50" cy="50" rx="40" ry="20"/>` +
				`<path fill="#fff" d="M50 30A40 20 0 0 1 50 70A40 20 0 0 1 50 30Z" transform="rotate(180 50 50)"/>` + square,
		},
		// 左の 1/4 が残る。外は半径 40、内は半径 20
		{
			name: "part of a donut", width: 45.711, height: 100,
			svg: `<path fill-rule="evenodd" d="M90 50A40 40 0 0 1 10 50A40 40 0 0 1 90 50Z` +
				`M70 50A20 20 0 0 1 30 50A20 20 0 0 1 70 50Z"/>` +
				`<path fill="#fff" d="M21.716 21.716A40 40 0 1 1 21.716 78.284L35.858 64.142A20 20 0 1 0 35.858 35.858Z"/>`,
		},
		{
			name: "rounded corners", width: 50, height: 100,
			svg: `<rect x="20" y="20" width="60" height="60" rx="10"/>` +
				`<path fill="#fff" d="M50 20H70A10 10 0 0 1 78.66 25A10 10 0 0 1 80 30` +
				`V70A10 10 0 0 1 75 78.66A10 10 0 0 1 70 80H50Z"/>`,
		},
		// 角の弧を、直線とのつなぎ目のすぐ近くで分ける
		{
			name: "arc split near its end", width: 89.822, height: 100,
			svg: `<rect x="18.112859" y="18.539656" width="67.847971" height="28.960392" rx="12.5328"/>` +
				`<path fill="#fff" d="M44.12625 18.539656H73.42803A12.5328 12.5328 0 0 1 78.176992 19.474248` +
				`A12.5328 12.5328 0 0 1 85.96083 31.072456` +
				`V34.967247A12.5328 12.5328 0 0 1 85.026238 39.71621A12.5328 12.5328 0 0 1 73.42803 47.500047H44.12625Z"/>`,
		},
		// 尖った先では、向かいの弧もすぐ近くにある
		{
			name: "crescent under the same one", width: 100, height: 60,
			svg: `<path d="M73.286817 54.55236A27.068502 27.068502 0 0 1 30.555156 75.706542` +
				`C44.700195 73.000616 62.558427 64.159951 73.286817 54.55236Z"/>` +
				`<path fill="#fff" d="M73.286817 54.55236A27.068502 27.068502 0 0 1 42.209228 80.408659` +
				`A27.068502 27.068502 0 0 1 30.555156 75.706542` +
				`C40.02878 73.894251 51.168006 69.33014 60.715318 63.626834` +
				`C65.423069 60.81455 69.743754 57.725278 73.286817 54.55236Z"/>` +
				`<rect x="45" y="45" width="10" height="6"/>`,
		},
		// t = 1/3 で分けた右側を切り抜く
		{
			name: "bezier", width: 38.889, height: 100,
			svg: `<path d="M5 10C5 100 95 100 95 10Z"/>` +
				`<path fill="#fff" d="M28.3333 70C55 90 95 70 95 10H28.3333Z"/>`,
		},
		{
			name: "thin line", width: 100, height: 0.125,
			svg: `<rect x="10" y="50" width="80" height="0.1"/><circle cx="50" cy="20" r="10" fill="#fff"/>`,
		},
		// 直径 0.125 mm
		{
			name: "dot", width: 100, height: 0.125,
			svg: circle + `<circle cx="50" cy="50" r="41" fill="#fff"/>` +
				`<circle cx="10.05" cy="50" r="0.05"/><circle cx="89.95" cy="50" r="0.05"/>`,
		},
		// 弧に沿って 0.125 mm の線を残す
		{
			name: "thin rim", width: 100, height: 100,
			svg: circle + `<circle cx="50" cy="50" r="39.9" fill="#fff"/>` + square,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res, err := new(wasmapi.Core).Generate(size, []byte(`<svg viewBox="0 0 100 100">`+tt.svg+`</svg>`))
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Parts) != 2 {
				t.Fatalf("parts = %v, want the base and the logo", partNames(res))
			}
			for axis, want := range []float64{tt.width, tt.height} {
				lo, hi := math.Inf(1), math.Inf(-1)
				for i := axis; i < len(res.Parts[1].Positions); i += 3 {
					v := float64(res.Parts[1].Positions[i])
					lo, hi = min(lo, v), max(hi, v)
				}
				// 曲線と折れ線のずれは、広げたあとで 0.02 mm ほどになりうる
				if math.Abs(hi-want/2) > 0.02 || math.Abs(lo+want/2) > 0.02 {
					t.Errorf("axis %d: from %g to %g, want ±%g", axis, lo, hi, want/2)
				}
			}
		})
	}
}

// 置く大きさを変えても、かけらの有無で形が変わらない
func TestPlaceSharedCurveSizes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		svg      string
		polygons int
		// 幅に対する高さ
		ratio float64
	}{
		// 小数 2 桁で書き出した、区切りの違う同じ楕円
		{
			name: "two decimals", polygons: 1, ratio: 0.8296,
			svg: `<path d="M50.43 63.72A18.65 8.18 94.77 0 1 43.84 44.45A18.65 8.18 94.77 0 1 53.54 26.54` +
				`A18.65 8.18 94.77 0 1 60.13 45.81A18.65 8.18 94.77 0 1 50.43 63.72Z"/>` +
				`<path fill="#fff" d="M45.37 36.28A18.65 8.18 94.77 0 1 56.99 28.78A18.65 8.18 94.77 0 1 58.60 53.99` +
				`A18.65 8.18 94.77 0 1 46.98 61.49A18.65 8.18 94.77 0 1 45.37 36.28Z"/>` +
				`<rect x="55.61" y="48.49" width="6.16" height="5.11"/>`,
		},
		{
			name: "turned circle", polygons: 1, ratio: 0.5,
			svg: `<circle cx="50" cy="50" r="40"/><circle cx="50" cy="50" r="40" fill="#fff" transform="rotate(10 50 50)"/>` +
				`<rect x="45" y="45" width="10" height="5"/>`,
		},
	}
	for _, tt := range tests {
		for _, size := range []float64{100, 170, 256, 1000} {
			t.Run(fmt.Sprintf("%s, %g mm", tt.name, size), func(t *testing.T) {
				t.Parallel()
				doc, err := svg.Parse([]byte(`<svg viewBox="0 0 100 100">` + tt.svg + `</svg>`))
				if err != nil {
					t.Fatal(err)
				}
				region, err := outline.Place(doc.Fills, doc.ViewBox, size, size)
				if err != nil {
					t.Fatal(err)
				}
				if len(region) != tt.polygons {
					t.Errorf("polygons = %d, want %d", len(region), tt.polygons)
				}
				var right, top int64
				for _, p := range region {
					for _, q := range p.Outer {
						right, top = max(right, q.X), max(top, q.Y)
					}
				}
				if got := float64(top) / float64(right); math.Abs(got-tt.ratio) > 1e-4 {
					t.Errorf("height / width = %g, want %g", got, tt.ratio)
				}
			})
		}
	}
}

func partNames(res generate.Result) []string {
	names := make([]string, len(res.Parts))
	for i, p := range res.Parts {
		names[i] = p.Name
	}
	return names
}

func TestFloat32Bytes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   []float32
	}{
		{name: "nil", in: nil},
		{name: "empty", in: []float32{}},
		{name: "zero", in: []float32{0}},
		{name: "negative zero", in: []float32{float32(math.Copysign(0, -1))}},
		{name: "one", in: []float32{1}},
		{name: "negative", in: []float32{-85}},
		{name: "fraction", in: []float32{2.6}},
		{name: "infinity", in: []float32{float32(math.Inf(1))}},
		{name: "largest", in: []float32{math.MaxFloat32}},
		{name: "smallest subnormal", in: []float32{math.SmallestNonzeroFloat32}},
		{name: "several", in: []float32{0, 1, -85, 2.6}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := wasmapi.Float32Bytes(tt.in)
			if len(b) != len(tt.in)*4 {
				t.Fatalf("len(Float32Bytes(%v)) = %d, want %d", tt.in, len(b), len(tt.in)*4)
			}
			for i, f := range tt.in {
				if got, want := binary.LittleEndian.Uint32(b[i*4:]), math.Float32bits(f); got != want {
					t.Errorf("Float32Bytes(%v)[%d] = %#x, want %#x", tt.in, i, got, want)
				}
			}
		})
	}
}

func TestRecover(t *testing.T) {
	t.Parallel()
	onPanic := func(msg string) string { return "panic: " + msg }
	tests := []struct {
		name   string
		f      func() string
		want   string
		prefix bool
	}{
		{name: "no panic", f: func() string { return "ok" }, want: "ok"},
		{name: "string", f: func() string { panic("boom") }, want: "panic: internal error: boom"},
		{name: "error", f: func() string { panic(errors.New("bad")) }, want: "panic: internal error: bad"},
		{
			name: "runtime error",
			f: func() string {
				var m map[string]int
				m["x"] = 1 //nolint:govet,staticcheck // 実行時の panic を起こすため、わざと nil の map に書く
				return ""
			},
			want: "panic: internal error: assignment to entry in nil map",
		},
		// panic(nil) の文言は Go の版で変わる
		{
			name:   "nil",
			f:      func() string { panic(nil) }, //nolint:govet // recover できるかを見るため、わざと panic(nil) する
			want:   "panic: internal error: ",
			prefix: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := wasmapi.Recover(tt.f, onPanic)
			if got != tt.want && (!tt.prefix || !strings.HasPrefix(got, tt.want)) {
				t.Errorf("Recover() = %q, want %q", got, tt.want)
			}
		})
	}
}

// panicnil=1 では recover が nil を返すので、戻り値で判定すると panic(nil) を取りこぼす
func TestRecoverPanicNil(t *testing.T) {
	t.Setenv("GODEBUG", "panicnil=1")
	//nolint:govet // recover できるかを見るため、わざと panic(nil) する
	got := wasmapi.Recover(func() string { panic(nil) }, func(msg string) string { return "panic: " + msg })
	if want := "panic: internal error: <nil>"; got != want {
		t.Errorf("Recover() = %q, want %q", got, want)
	}
}
