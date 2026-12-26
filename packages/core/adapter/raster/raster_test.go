package raster_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/raster"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

const cell = 8

// 1 文字を 8×8 画素とする。空白は透明
func picture(rows ...string) *image.NRGBA {
	colors := map[byte]color.NRGBA{
		'#': {A: 255}, '.': {R: 255, G: 255, B: 255, A: 255},
		'y': {R: 255, G: 220, A: 255}, 'p': {R: 255, G: 209, B: 220, A: 255}, 'r': {R: 230, B: 18, A: 255},
		'n': {R: 27, G: 42, B: 65, A: 255},
	}
	img := image.NewNRGBA(image.Rect(0, 0, len(rows[0])*cell, len(rows)*cell))
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			img.SetNRGBA(x, y, colors[rows[y/cell][x/cell]])
		}
	}
	return img
}

func encode(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// JPEG にしてから戻す
func compress(t *testing.T, img image.Image) image.Image {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: jpeg.DefaultQuality}); err != nil {
		t.Fatal(err)
	}
	out, err := jpeg.Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// 置いたあとの、部品になる形の範囲と面積（どちらも画素の数に直したもの）
func place(t *testing.T, fills []outline.Fill, width, height float64) (outline.Rect, float64) {
	t.Helper()
	region, err := outline.Place(fills, nil, width, height)
	if err != nil {
		t.Fatal(err)
	}
	var box outline.Rect
	area := 0.0
	ring := func(points []outline.GridPoint) {
		for i, p := range points {
			q := points[(i+1)%len(points)]
			x, y := float64(p.X)/outline.GridPerMM, float64(p.Y)/outline.GridPerMM
			area += (x*float64(q.Y) - float64(q.X)*y) / outline.GridPerMM / 2
			box.MinX, box.MaxX = min(box.MinX, x), max(box.MaxX, x)
			box.MinY, box.MaxY = min(box.MinY, y), max(box.MaxY, y)
		}
	}
	for _, p := range region {
		ring(p.Outer)
		for _, h := range p.Holes {
			ring(h)
		}
	}
	return box, math.Abs(area)
}

func TestParse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		img  image.Image
		// 残る形の幅と高さと面積（升目の数）
		width, height, area float64
		warnings            []string
	}{
		{"black on white", picture("....", ".##.", ".#..", "...."), 2, 2, 3, nil},
		{"black on transparent", picture("    ", " ## ", " #  ", "    "), 2, 2, 3, nil},
		{"white on black", picture("####", "#..#", "#..#", "####"), 4, 4, 12, nil},
		{"white on transparent", picture("    ", " .. ", " .  ", "    "), 2, 2, 3, nil},
		{"only white", picture("...", "..."), 3, 2, 6, nil},
		{"yellow on white", picture("....", ".yy.", ".y..", "...."), 2, 2, 3, nil},
		{"pastel on white", picture("....", ".pp.", ".p..", "...."), 2, 2, 3, nil},
		{"pastel on transparent", picture("    ", " pp ", " p  ", "    "), 2, 2, 3, nil},
		{"black on yellow", picture("yyyy", "y##y", "yyyy"), 4, 3, 12, []string{raster.WarnTones}},
		{"red next to black", picture("....", ".r#.", ".r#.", "...."), 2, 2, 4, []string{raster.WarnTones}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := raster.Parse(encode(t, tt.img), params.LogoDark)
			if err != nil {
				t.Fatal(err)
			}
			if got.Warnings == nil || !slices.Equal(got.Warnings, tt.warnings) {
				t.Errorf("warnings = %#v, want %v", got.Warnings, tt.warnings)
			}
			box, area := place(t, got.Fills, tt.width, tt.height)
			const slack = .05
			if math.Abs(box.MaxX-box.MinX-tt.width) > slack || math.Abs(box.MaxY-box.MinY-tt.height) > slack ||
				math.Abs(area-tt.area) > slack*tt.area {
				t.Errorf("box = %v, area = %.3f, want %g×%g, %g", box, area, tt.width, tt.height, tt.area)
			}
		})
	}
}

// 上が正になる
func TestParseUpright(t *testing.T) {
	t.Parallel()
	got, err := raster.Parse(encode(t, picture("#...", "....")), params.LogoDark)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Fills {
		low, high := 0.0, -math.MaxFloat64
		for _, p := range slices.Concat(f.Rings...) {
			low, high = min(low, p.Y), max(high, p.Y)
		}
		want := -cell / 1.0
		if f.Cutout {
			want = -cell * 2
		}
		if low != want || high != 0 {
			t.Errorf("cutout %t: y = %g to %g, want %g to 0", f.Cutout, low, high, want)
		}
	}
}

func TestParseArea(t *testing.T) {
	t.Parallel()
	navy := []string{"nnnn", "nr.n", "nnnn"}
	hollow := []string{"    ", " ## ", " #. ", "    "}
	tests := []struct {
		name     string
		rows     []string
		area     params.LogoArea
		want     float64
		warnings []string
	}{
		{"dark on navy", navy, params.LogoDark, 11, []string{raster.WarnTones}},
		{"auto on navy", navy, params.LogoAuto, 2, []string{raster.WarnTones}},
		{"different on navy", navy, params.LogoDifferent, 2, []string{raster.WarnTones}},
		{"dark on transparent", hollow, params.LogoDark, 3, []string{}},
		{"auto on transparent", hollow, params.LogoAuto, 3, []string{}},
		{"different on transparent", hollow, params.LogoDifferent, 4, []string{raster.WarnTones}},
		{"dark in one color", []string{"nn"}, params.LogoDark, 2, []string{}},
		{"auto in one color", []string{"nn"}, params.LogoAuto, 2, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := raster.Parse(encode(t, picture(tt.rows...)), tt.area)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.warnings) {
				t.Errorf("warnings = %v, want %v", got.Warnings, tt.warnings)
			}
			area := 0.0
			for _, f := range got.Fills {
				if !f.Cutout {
					area = areaOf(f.Rings)
				}
			}
			if math.Abs(area-tt.want) > .05 {
				t.Errorf("area = %.3f, want %g", area, tt.want)
			}
		})
	}
	got, err := raster.Parse(encode(t, picture("nn")), params.LogoDifferent)
	if err != nil || got.Fills != nil || len(got.Warnings) > 0 {
		t.Errorf("one color by the background = %+v, %v, want nothing", got, err)
	}
}

// 1 文字を 1 とした、輪の囲む広さ
func areaOf(rings []outline.Ring) float64 {
	area := 0.0
	for _, r := range rings {
		for i, p := range r {
			q := r[(i+1)%len(r)]
			area += (p.X*q.Y - q.X*p.Y) / 2 / cell / cell
		}
	}
	return math.Abs(area)
}

// 盛り上げる所がないときは、エラーにせず空にする
func TestParseNothing(t *testing.T) {
	t.Parallel()
	speck := image.NewGray(image.Rect(0, 0, 9, 9))
	draw.Draw(speck, speck.Rect, image.White, image.Point{}, draw.Src)
	speck.SetGray(4, 4, color.Gray{})
	for name, img := range map[string]image.Image{"transparent": picture("  ", "  "), "speck": speck} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := raster.Parse(encode(t, img), params.LogoDark)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := outline.Place(got.Fills, nil, 10, 10); err == nil {
				t.Errorf("fills = %v, want nothing to raise", got.Fills)
			}
		})
	}
}

// 1 色のロゴでは、背景が何色でも、JPEG の雑音と縁のぼかしがあっても、背景を拾わず警告もしない
func TestParseJPEG(t *testing.T) {
	t.Parallel()
	const size, inner, outer = 200, 40, 80
	ring := func(x, y float64) bool {
		r := math.Hypot(x-size/2, y-size/2)
		return inner < r && r < outer
	}
	paint := func(r, g, b uint8) color.NRGBA { return color.NRGBA{R: r, G: g, B: b, A: 255} }
	black, white, yellow, navy := paint(0, 0, 0), paint(255, 255, 255), paint(255, 220, 0), paint(27, 42, 65)
	const dark, auto = params.LogoDark, params.LogoAuto
	tests := []struct {
		name        string
		front, back color.NRGBA
		area        params.LogoArea
		want        []string
	}{
		{"black", black, white, dark, nil},
		{"yellow", yellow, white, dark, nil},
		{"orange", paint(243, 152, 0), white, dark, nil},
		{"light blue", paint(135, 206, 235), white, dark, nil},
		{"middle gray", paint(128, 128, 128), white, dark, nil},
		{"pastel pink", paint(255, 209, 220), white, dark, nil},
		{"cream", paint(255, 245, 225), white, dark, nil},
		{"black on yellow", black, yellow, dark, []string{raster.WarnTones}},
		{"black on yellow by itself", black, yellow, auto, nil},
		{"yellow on black", yellow, black, auto, nil},
		{"white on black", white, black, auto, nil},
		{"gray on navy", paint(154, 160, 166), navy, auto, nil},
		{"red on navy", paint(232, 93, 74), navy, auto, nil},
		{"black on navy", black, navy, auto, nil},
		{"green on red", paint(46, 204, 113), paint(231, 76, 60), auto, nil},
		{"dark gray on black", paint(40, 40, 40), black, auto, nil},
		{"black on white by the background", black, white, params.LogoDifferent, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			img := image.NewNRGBA(image.Rect(0, 0, size, size))
			const fine = 3
			for i := range size * size {
				x, y := i%size, i/size
				inside := 0
				for k := range fine * fine {
					if ring(float64(x)+(float64(k%fine)+.5)/fine, float64(y)+(float64(k/fine)+.5)/fine) {
						inside++
					}
				}
				mix := func(a, b uint8) uint8 {
					return uint8((int(a)*inside + int(b)*(fine*fine-inside)) / (fine * fine) & 0xff)
				}
				img.SetNRGBA(x, y, color.NRGBA{
					R: mix(tt.front.R, tt.back.R), G: mix(tt.front.G, tt.back.G), B: mix(tt.front.B, tt.back.B), A: 255,
				})
			}
			got, err := raster.Parse(encode(t, compress(t, img)), tt.area)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Warnings, tt.want) {
				t.Errorf("warnings = %v, want %v", got.Warnings, tt.want)
			}
			if tt.want != nil {
				return
			}
			_, area := place(t, got.Fills, outer*2, outer*2)
			// 境目を画像全体で 1 つにするので、背景から遠い色は 0.3 画素ほど太る
			slack := map[params.LogoArea]float64{dark: .02, auto: .03, params.LogoDifferent: .03}[tt.area]
			if want := math.Pi * (outer*outer - inner*inner); math.Abs(area-want) > want*slack {
				t.Errorf("area = %.0f, want %.0f", area, want)
			}
		})
	}
}

// 中身のない PNG。寸法だけで断られなければ、続きがなくて読めない
func sized(w, h uint32) []byte {
	data := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), w), h)
	data = append(data, 1, 0, 0, 0, 0)
	data = binary.BigEndian.AppendUint32(data, crc32.ChecksumIEEE(data))
	return append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), data...)
}

func TestParseErrors(t *testing.T) {
	t.Parallel()
	valid := encode(t, picture("#."))
	// 黒い点を並べた絵。点 1 つと外の縁で 4 点ずつになり、点を 1 列に 125 個ずつ並べる
	dots := func(rows int) []byte {
		img := image.NewGray(image.Rect(0, 0, 125*3+1, rows*3+1))
		for i := range img.Pix {
			x, y := i%img.Stride, i/img.Stride
			img.Pix[i] = 255
			if x%3 != 0 && y%3 != 0 {
				img.Pix[i] = 0
			}
		}
		return encode(t, img)
	}
	const large, cut = "image is too large", "decode: png is truncated"
	tests := []struct {
		name string
		in   []byte
		want string
	}{
		{"not a png", []byte("<svg/>"), "open: not a PNG"},
		{"cut", valid[:len(valid)-1], cut},
		{"pixels at the limit", sized(4096, 4096), cut},
		{"pixels over the limit", sized(4096, 4097), large + ": 4096×4097"},
		{"width at the limit", sized(65536, 256), cut},
		{"width over the limit", sized(65537, 1), large + ": 65537×1"},
		{"tall", sized(1, 1<<24), cut},
		{"pixels that overflow 32 bits", sized(65536, 65536), large},
		{"points under the limit", dots(100), ""},
		{"points over the limit", dots(125), "trace: image is too complex to trace"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := raster.Parse(tt.in, params.LogoDark)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if (got == "") != (tt.want == "") || !strings.Contains(got, tt.want) {
				t.Errorf("err = %q, want %q", got, tt.want)
			}
		})
	}
}
