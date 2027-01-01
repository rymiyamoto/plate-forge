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
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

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
