package svg_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

type errorCase struct {
	name string
	in   string
	want string
}

func checkErrors(t *testing.T, tests []errorCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := svg.Parse([]byte(tt.in))
			if err == nil {
				t.Fatal("err = nil")
			}
			got := err.Error()
			if tt.want[0] == '<' {
				tt.want = "line 1: " + tt.want
			}
			if got != tt.want {
				t.Errorf("err = %s\nwant  %s", got, tt.want)
			}
			if errors.Is(err, svg.ErrNoShapes) {
				t.Error("err is ErrNoShapes")
			}
		})
	}
}

type limitCase struct {
	name string
	in   string
	// エラーに入る文。空なら読める
	want string
}

func checkLimits(t *testing.T, tests []limitCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := svg.Parse([]byte(tt.in))
			got := ""
			if err != nil {
				got = err.Error()
			}
			if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
				t.Errorf("err = %q, want %q", got, tt.want)
			}
		})
	}
}

func checkDrawing(t *testing.T, d svg.Drawing) {
	t.Helper()
	for _, r := range rings(d) {
		if len(r) < 3 || r[0] == r[len(r)-1] {
			t.Errorf("ring with %d points, closed twice or without area", len(r))
		}
		for i, p := range r {
			// NaN も弾くため肯定形で確かめる。曲線の上の点は丸めのぶんだけ上限を超えうる
			if !(math.Abs(p.X) <= 1.0001e9 && math.Abs(p.Y) <= 1.0001e9) {
				t.Errorf("point = %v", p)
			}
			if i > 0 && p == r[i-1] {
				t.Errorf("point %d is repeated: %v", i, p)
			}
		}
	}
}

// 1 文字を 4×4 画素とする
func pixels(rows ...string) []byte { return draw(4, rows...) }

// 1 文字を scale×scale 画素とする。# は黒、. は白、o は灰色、空白は透明
func draw(scale int, rows ...string) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, len(rows[0])*scale, len(rows)*scale))
	colors := map[byte]color.NRGBA{
		'#': {A: 255}, '.': {R: 255, G: 255, B: 255, A: 255}, 'o': {R: 128, G: 128, B: 128, A: 255},
	}
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			img.SetNRGBA(x, y, colors[rows[y/scale][x/scale]])
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func uri(data []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// 形を持たない、寸法だけの PNG
func sized(w, h uint32) string {
	data := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), w), h)
	data = append(data, 8, 0, 0, 0, 0)
	data = binary.BigEndian.AppendUint32(data, crc32.ChecksumIEEE(data))
	return uri(append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), data...))
}

// 中身のない大きな画像で先に画素を使い、残りを 4,096 画素にする。中身がないので WarnImage が 1 つ出る
func fewPixels() string { return `<image href="` + sized(4096, 4095) + `"/>` }

// @ は 2×2 文字の不透明な絵、~ は同じ大きさで透明な所のある絵、^ は横に長い絵
func drawImages(body string) string {
	body = strings.NewReplacer(
		"@", uri(pixels("#.", "##")), "~", uri(pixels("# ", ".#")), "^", uri(pixels("#..#")),
	).Replace(body)
	return `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 60 40">` +
		body + `</svg>`
}

func inside(a outline.Area, p outline.Point) bool {
	winding := 0
	for _, r := range a.Rings {
		for i, q := range r {
			next := r[(i+1)%len(r)]
			if (q.Y <= p.Y) == (next.Y <= p.Y) || q.X+(p.Y-q.Y)/(next.Y-q.Y)*(next.X-q.X) <= p.X {
				continue
			}
			if q.Y < next.Y {
				winding++
			} else {
				winding--
			}
		}
	}
	return winding != 0 && (a.Rule == outline.NonZero || winding%2 != 0)
}

// 10 ごとの升目の真ん中が盛り上がるか。最後の行と列の空きは省く
func cells(d svg.Drawing) string {
	rows := make([]string, 4)
	for y := range rows {
		row := make([]byte, 6)
		for x := range row {
			row[x] = '.'
			p := outline.Point{X: float64(x)*10 + 5, Y: -float64(y)*10 - 5}
			for _, f := range d.Fills {
				if inside(outline.Area{Rings: f.Rings, Rule: f.Rule}, p) && (f.Mask == nil || inside(*f.Mask, p)) {
					row[x] = map[bool]byte{false: '#', true: '.'}[f.Cutout]
				}
			}
		}
		rows[y] = strings.TrimRight(string(row), ".")
	}
	return strings.TrimRight(strings.Join(rows, "/"), "/")
}

type imageCase struct {
	name string
	body string
	want string
}

func checkImages(t *testing.T, tests []imageCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(drawImages(tt.body)))
			if err != nil && !errors.Is(err, svg.ErrNoShapes) {
				t.Fatal(err)
			}
			if c := cells(got); c != tt.want || len(got.Warnings) > 0 {
				t.Errorf("cells = %q, want %q, warnings %v", c, tt.want, got.Warnings)
			}
		})
	}
}

type warningCase struct {
	name string
	body string
	want string
	warn []string
}

func checkWarnings(t *testing.T, tests []warningCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(drawImages(tt.body)))
			if err != nil {
				t.Fatal(err)
			}
			if c := cells(got); c != tt.want || !slices.Equal(got.Warnings, slices.Concat([]string{}, tt.warn)) {
				t.Errorf("cells = %q, warnings %v, want %q, %v", c, got.Warnings, tt.want, tt.warn)
			}
		})
	}
}

type codeCase struct {
	name string
	body string
	want []string
}

// 警告だけを見る
func checkCodes(t *testing.T, tests []codeCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(tt.body)))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.want) {
				t.Errorf("Warnings = %v, want %v", got.Warnings, tt.want)
			}
		})
	}
}

type shownCase struct {
	name string
	in   string
	want bool
}

// 塗りが残るか
func checkShown(t *testing.T, tests []shownCase) {
	t.Helper()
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

func wrap(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">` + body + `</svg>`
}

func path(d string) string { return wrap(`<path d="` + d + `"/>`) }

func with(attrs string) string { return wrap(`<path d="M0 0H1V1Z" ` + attrs + `/>`) }

func group(attrs, inner string) string { return wrap(`<g ` + attrs + `>` + inner + `</g>`) }

// 同じ所に、色だけを変えて重ねる
func fills(colors ...string) string {
	const start, end = `<path d="M0 0H1V1Z" fill="`, `"/>`
	return start + strings.Join(colors, end+start) + end
}

// 期待する輪は SVG と同じ下向きの Y で書く
func ring(xy ...float64) outline.Ring {
	var r outline.Ring
	for p := range slices.Chunk(xy, 2) {
		r = append(r, outline.Point{X: p[0], Y: -p[1]})
	}
	return r
}

func near(a, b outline.Point) bool { return math.Hypot(a.X-b.X, a.Y-b.Y) < 1e-9 }

func rings(d svg.Drawing) []outline.Ring {
	var out []outline.Ring
	for _, f := range d.Fills {
		out = append(out, f.Rings...)
	}
	return out
}

func checkRings(t *testing.T, got, want []outline.Ring) {
	t.Helper()
	same := func(a, b outline.Ring) bool { return slices.EqualFunc(a, b, near) }
	if !slices.EqualFunc(got, want, same) {
		t.Errorf("rings = %v, want %v", got, want)
	}
}

type ringCase struct {
	name string
	in   string
	want []outline.Ring
}

func checkRingCases(t *testing.T, tests []ringCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			checkRings(t, rings(got), tt.want)
		})
	}
}

// 点を p からの距離で確かめる曲線
type curve struct {
	name string
	in   string
	// 輪の点 p が曲線からどれだけ離れているか
	off func(p outline.Point) float64
	// 輪の囲む面積
	area float64
}

func area(r outline.Ring) float64 {
	sum := 0.0
	for i, p := range r {
		q := r[(i+1)%len(r)]
		sum += p.X*q.Y - q.X*p.Y
	}
	return math.Abs(sum) / 2
}

// 中心の x が 50 の円
func circleOff(cy, r float64) func(outline.Point) float64 {
	return func(p outline.Point) float64 { return math.Abs(math.Hypot(p.X-50, -p.Y-cy) - r) }
}

// 中心が (50, 50) で、半径が 40 と 20 の楕円
func ellipseOff(p outline.Point) float64 {
	return math.Abs(math.Hypot((p.X-50)/40, (-p.Y-50)/20)-1) * 20
}

// size は図形全体の長辺。170 mm に広げて 0.01 mm までを許す
func checkCurve(t *testing.T, r outline.Ring, want curve, size float64) {
	t.Helper()
	tolerance := size * 0.01 / 170
	for i, p := range r {
		if off := want.off(p); off > tolerance {
			t.Errorf("point %d %v is %g off the curve", i, p, off)
		}
		// 弦（最後は直線かもしれない）の中点
		if i+1 < len(r) {
			mid := outline.Point{X: (p.X + r[i+1].X) / 2, Y: (p.Y + r[i+1].Y) / 2}
			if off := want.off(mid); off > tolerance && len(r) > 8 {
				t.Errorf("chord %d is %g off the curve", i, off)
			}
		}
	}
	if a := area(r); math.Abs(a-want.area) > want.area*1e-3 {
		t.Errorf("area = %g, want %g", a, want.area)
	}
	if len(r) > 600 {
		t.Errorf("%d points, too fine", len(r))
	}
}

func checkCurves(t *testing.T, tests []curve) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			checkCurve(t, rings(got)[0], tt, 100)
		})
	}
}
