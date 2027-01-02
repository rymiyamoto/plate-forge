package png_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	stdpng "image/png"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/png"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

const signature = "\x89PNG\r\n\x1a\n"

func chunk(kind string, data ...byte) string {
	body := kind + string(data)
	out := binary.BigEndian.AppendUint32(nil, uint32(len(data)&math.MaxInt32))
	out = append(out, body...)
	return string(binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE([]byte(body))))
}

// CRC だけが違うチャンク
func broken(kind string, data ...byte) string {
	b := []byte(chunk(kind, data...))
	b[len(b)-1] ^= 1
	return string(b)
}

func header(w, h uint32, rest ...byte) string {
	b := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, w), h)
	return signature + chunk("IHDR", append(b, rest...)...)
}

// ビット深度、カラータイプ、インターレースの順に渡して作る 1 枚。rows はフィルターの種類から始まる行
func file(w, h uint32, depth, kind, interlace byte, extra string, rows ...byte) string {
	return header(w, h, depth, kind, 0, 0, interlace) + extra + chunk("IDAT", deflate(rows)...) + chunk("IEND")
}

func deflate(data []byte) []byte {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	_, _ = w.Write(data)
	_ = w.Close()
	return b.Bytes()
}

func decode(data string) (trace.Image, error) {
	f, err := png.Open([]byte(data))
	if err != nil {
		return trace.Image{}, fmt.Errorf("open: %w", err)
	}
	img, err := f.Decode()
	if err != nil {
		return trace.Image{}, fmt.Errorf("decode: %w", err)
	}
	return img, nil
}

func TestIs(t *testing.T) {
	t.Parallel()
	const signature = "\x89PNG\r\n\x1a\n"
	tests := []struct {
		name, in string
		want     bool
	}{
		{"signature", signature, true},
		{"longer", signature + "a", true},
		{"cut", signature[:len(signature)-1], false},
		{"after a byte", " " + signature, false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := png.Is([]byte(tt.in)); got != tt.want {
				t.Errorf("Is(%q) = %t, want %t", tt.in, got, tt.want)
			}
		})
	}
}

func TestDecode(t *testing.T) {
	t.Parallel()
	const (
		gray, rgb, palette, grayAlpha, rgba = 0, 2, 3, 4, 6
		none, sub, up, average, paeth       = 0, 1, 2, 3, 4
	)
	colors := chunk("PLTE", 0, 0, 0, 255, 255, 255, 255, 0, 0)
	tests := []struct {
		name  string
		in    string
		width int
		light []uint8
		alpha []uint8
	}{
		{
			"1 bit gray", file(9, 1, 1, gray, 0, "", none, 0b10100001, 0b1000_0000), 9,
			[]uint8{255, 0, 255, 0, 0, 0, 0, 255, 255}, nil,
		},
		{"2 bit gray", file(5, 1, 2, gray, 0, "", none, 0b00011011, 0b01000000), 5, []uint8{0, 85, 170, 255, 85}, nil},
		{"4 bit gray", file(3, 1, 4, gray, 0, "", none, 0x0f, 0x80), 3, []uint8{0, 255, 136}, nil},
		{"8 bit gray", file(3, 1, 8, gray, 0, "", none, 0, 127, 255), 3, []uint8{0, 127, 255}, nil},
		{"16 bit gray", file(2, 1, 16, gray, 0, "", none, 0x80, 0x80, 0xff, 0xff), 2, []uint8{128, 255}, nil},
		{
			"gray with a transparent value", file(2, 1, 8, gray, 0, chunk("tRNS", 0, 9), none, 9, 10),
			2, []uint8{9, 10}, []uint8{0, 255},
		},
		{
			"16 bit gray with a transparent value", file(2, 1, 16, gray, 0, chunk("tRNS", 9, 1), none, 9, 1, 9, 2),
			2, []uint8{8, 8}, []uint8{0, 255},
		},
		{"gray and alpha", file(2, 1, 8, grayAlpha, 0, "", none, 1, 2, 3, 4), 2, []uint8{1, 3}, []uint8{2, 4}},
		{
			"rgb", file(4, 1, 8, rgb, 0, "", none, 255, 0, 0, 0, 255, 0, 0, 0, 255, 255, 255, 255),
			4, []uint8{0, 0, 0, 255}, nil,
		},
		{
			"rgb with a transparent color", file(2, 1, 8, rgb, 0, chunk("tRNS", 0, 3, 0, 1, 0, 2), none, 3, 1, 2, 3, 1, 4),
			2, []uint8{1, 1}, []uint8{0, 255},
		},
		{"rgba", file(2, 1, 8, rgba, 0, "", none, 255, 0, 0, 7, 9, 9, 9, 255), 2, []uint8{0, 9}, []uint8{7, 255}},
		{"palette", file(4, 1, 2, palette, 0, colors, none, 0b00011011), 4, []uint8{0, 255, 0, 0}, nil},
		{
			"palette with alpha", file(4, 1, 2, palette, 0, colors+chunk("tRNS", 5, 6), none, 0b00011011),
			4, []uint8{0, 255, 0, 0}, []uint8{5, 6, 255, 255},
		},
		{"palette of 8 bits", file(3, 1, 8, palette, 0, colors, none, 2, 1, 255), 3, []uint8{0, 255, 0}, nil},
		{"suggested palette", file(1, 1, 8, rgb, 0, chunk("PLTE", 1), none, 9, 9, 9), 1, []uint8{9}, nil},
		{"sub", file(3, 1, 8, gray, 0, "", sub, 250, 10, 1), 3, []uint8{250, 4, 5}, nil},
		{"sub by pixels", file(2, 1, 8, grayAlpha, 0, "", sub, 1, 2, 3, 4), 2, []uint8{1, 4}, []uint8{2, 6}},
		{"up", file(2, 2, 8, gray, 0, "", none, 250, 1, up, 10, 2), 2, []uint8{250, 1, 4, 3}, nil},
		{"up in the first row", file(1, 1, 8, gray, 0, "", up, 3), 1, []uint8{3}, nil},
		{"average", file(2, 2, 8, gray, 0, "", none, 251, 100, average, 1, 1), 2, []uint8{251, 100, 126, 114}, nil},
		{
			// 左 a・上 b・左上 c から、a + b - c にいちばん近いものを足す。同じ近さなら a、b、c の順
			"paeth", file(4, 2, 8, gray, 0, "", none, 10, 20, 15, 40, paeth, 0, 1, 0, 0),
			4, []uint8{10, 20, 15, 40, 10, 21, 15, 40}, nil,
		},
		{
			"split data", header(3, 1, 8, gray, 0, 0, 0) + splitData([]byte{none, 1, 2, 3}) + chunk("IEND"), 3,
			[]uint8{1, 2, 3}, nil,
		},
		{
			"unknown chunks", header(1, 1, 8, gray, 0, 0, 0) + chunk("tEXt", 1) + chunk("IDAT", deflate([]byte{none, 7})...) +
				chunk("tIME") + chunk("IEND") + "tail",
			1, []uint8{7}, nil,
		},
		{
			"gray and alpha with a transparent value", file(1, 1, 8, grayAlpha, 0, chunk("tRNS", 0, 1), none, 1, 9),
			1, []uint8{1}, []uint8{9},
		},
		{
			"rgba with a transparent color", file(1, 1, 8, rgba, 0, chunk("tRNS", 0, 9, 0, 9, 0, 9), none, 9, 9, 9, 7),
			1, []uint8{9}, []uint8{7},
		},
		{
			"broken transparency", file(2, 1, 8, gray, 0, broken("tRNS", 0, 9), none, 9, 10),
			2, []uint8{9, 10}, nil,
		},
		{
			"broken transparency before a good one",
			file(2, 1, 8, gray, 0, broken("tRNS", 0, 10)+chunk("tRNS", 0, 9), none, 9, 10),
			2, []uint8{9, 10}, []uint8{0, 255},
		},
		{"interlaced pixel", file(1, 1, 8, gray, 1, "", none, 7), 1, []uint8{7}, nil},
		{
			"interlaced", file(5, 5, 8, gray, 1, "",
				none, 0, // 8 画素ごと
				none, 4,
				none, 20, 24,
				none, 2, none, 22,
				none, 10, 12, 14,
				none, 1, 3, none, 11, 13, none, 21, 23,
				none, 5, 6, 7, 8, 9, none, 15, 16, 17, 18, 19,
			), 5, []uint8{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24}, nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := decode(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if got.Width != tt.width || got.Height != len(tt.light)/tt.width ||
				!slices.Equal(got.Light, tt.light) || !slices.Equal(got.Alpha, tt.alpha) {
				t.Errorf("got %v, want %d wide, light %v, alpha %v", got, tt.width, tt.light, tt.alpha)
			}
		})
	}
}

// 5 ビットに丸めても見分けられる色で、成分の順を確かめる
func TestDecodeColors(t *testing.T) {
	t.Parallel()
	const none = 0
	first, second := trace.NewColor(8, 16, 24), trace.NewColor(240, 80, 160)
	tests := []struct {
		name string
		in   string
		want []trace.Color
	}{
		{"gray", file(2, 1, 8, 0, 0, "", none, 8, 16), nil},
		{"rgb", file(2, 1, 8, 2, 0, "", none, 8, 16, 24, 240, 80, 160), []trace.Color{first, second}},
		{
			"rgb 16", file(2, 1, 16, 2, 0, "", none, 8, 8, 16, 16, 24, 24, 240, 240, 80, 80, 160, 160),
			[]trace.Color{first, second},
		},
		{
			"palette", file(3, 1, 8, 3, 0, chunk("PLTE", 8, 16, 24, 240, 80, 160), none, 1, 0, 2),
			[]trace.Color{second, first, 0},
		},
		{"gray and alpha", file(1, 1, 8, 4, 0, "", none, 8, 255), nil},
		{"rgba", file(2, 1, 8, 6, 0, "", none, 8, 16, 24, 1, 240, 80, 160, 2), []trace.Color{first, second}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := decode(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Colors, tt.want) || (got.Colors == nil) != (tt.want == nil) {
				t.Errorf("Colors = %v, want %v", got.Colors, tt.want)
			}
		})
	}
}

// 1 バイトずつの IDAT に分ける
func splitData(rows []byte) string {
	data := deflate(rows)
	chunks := make([]string, len(data))
	for i, v := range data {
		chunks[i] = chunk("IDAT", v)
	}
	return strings.Join(chunks, "")
}

func TestDecodeErrors(t *testing.T) {
	t.Parallel()
	const row = "\x00\x07"
	data := deflate([]byte(row))
	plain := header(1, 1, 8, 0, 0, 0, 0)
	valid := plain + chunk("IDAT", data...) + chunk("IEND")
	with := func(data ...byte) string { return plain + chunk("IDAT", data...) + chunk("IEND") }
	palette := func(chunks string) string { return file(1, 1, 1, 3, 0, chunks, 0, 0) }
	flip := func(s string, at int) string {
		b := []byte(s)
		b[at] ^= 1
		return string(b)
	}
	const (
		size, format, bad, paletteError, transparency = "bad size", "unknown format", "zlib", "palette", "transparency"
	)
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"valid", valid, ""},
		{"empty", "", "not a PNG"},
		{"jpeg", "\xff\xd8\xff\xe0", "not a PNG"},
		{"signature only", signature, "truncated"},
		{"cut header", plain[:len(plain)-1], "truncated"},
		{"no data chunk", plain, "truncated"},
		{"no end", plain + chunk("IDAT", data...), "truncated"},
		{"cut end", valid[:len(valid)-1], "truncated"},
		{"huge chunk", signature + "\xff\xff\xff\xffIHDR0000", "truncated"},
		{"broken checksum", flip(valid, len(valid)-1), "checksum"},
		{"broken header", flip(valid, len(signature)+11), "checksum"},
		{"broken data", plain + broken("IDAT", data...) + chunk("IEND"), "checksum"},
		{"broken palette", palette(broken("PLTE", 1, 2, 3)), "checksum"},
		{"broken suggested palette", file(1, 1, 8, 2, 0, broken("PLTE", 1, 2, 3), 0, 7, 7, 7), "checksum"},
		{"broken chunk before a", file(1, 1, 8, 0, 0, broken("`EXt"), 0, 7), "checksum"},
		{"broken chunk from a", file(1, 1, 8, 0, 0, broken("aEXt"), 0, 7), ""},
		{"broken chunk in the middle", file(1, 1, 8, 0, 0, broken("tEXt", 1), 0, 7), ""},
		{"broken chunk to z", file(1, 1, 8, 0, 0, broken("zEXt"), 0, 7), ""},
		{"broken chunk after z", file(1, 1, 8, 0, 0, broken("{EXt"), 0, 7), "checksum"},
		{"broken chunk after the data", plain + chunk("IDAT", data...) + broken("tEXt", 1) + chunk("IEND"), ""},
		{"broken chunk before the header", signature + broken("tEXt") + valid[len(signature):], "no header"},
		{"cut broken chunk", plain + broken("tEXt", 1)[:12], "truncated"},
		{"ancillary chunk longer than the rest", plain + "\x00\x00\x00\x02tEXt\x01" + "0000", "truncated"},
		{"other first chunk", signature + chunk("IDAT", make([]byte, 13)...), "no header"},
		{"short header", signature + chunk("IHDR", make([]byte, 12)...), "no header"},
		{"long header", signature + chunk("IHDR", make([]byte, 14)...), "no header"},
		{"no width", header(0, 1, 8, 0, 0, 0, 0), size},
		{"no height", header(1, 0, 8, 0, 0, 0, 0), size},
		{"width over the limit", header(1<<31, 1, 8, 0, 0, 0, 0), size},
		{"height over the limit", header(1, 1<<31, 8, 0, 0, 0, 0), size},
		{"compression", header(1, 1, 8, 0, 1, 0, 0), format},
		{"filter method", header(1, 1, 8, 0, 0, 1, 0), format},
		{"interlace", header(1, 1, 8, 0, 0, 0, 2), format},
		{"no palette", palette(""), paletteError},
		{"empty palette", palette(chunk("PLTE")), paletteError},
		{"uneven palette", palette(chunk("PLTE", 1, 2, 3, 4)), paletteError},
		{"palette at the limit", palette(chunk("PLTE", 1, 2, 3, 4, 5, 6)), ""},
		{"palette over the limit", palette(chunk("PLTE", 1, 2, 3, 4, 5, 6, 7, 8, 9)), paletteError},
		{"two palettes", palette(chunk("PLTE", 1, 2, 3) + chunk("PLTE", 1, 2, 3)), paletteError},
		{"palette alpha at the limit", palette(chunk("PLTE", 1, 2, 3) + chunk("tRNS", 1)), ""},
		{"palette alpha over the limit", palette(chunk("PLTE", 1, 2, 3) + chunk("tRNS", 1, 2)), transparency},
		{"palette alpha first", palette(chunk("tRNS") + chunk("PLTE", 1, 2, 3)), transparency},
		{"short gray transparency", file(1, 1, 8, 0, 0, chunk("tRNS", 1), 0, 7), transparency},
		{"long gray transparency", file(1, 1, 8, 0, 0, chunk("tRNS", 0, 1, 0), 0, 7), transparency},
		{"no data", plain + chunk("IEND"), bad},
		{"empty data", with(), bad},
		{"filter at the limit", file(1, 1, 8, 0, 0, "", 4, 7), ""},
		{"filter over the limit", file(1, 1, 8, 0, 0, "", 5, 7), "unknown filter"},
		{"short row", file(2, 1, 8, 0, 0, "", 0, 7), "truncated"},
		{"missing row", file(1, 2, 8, 0, 0, "", 0, 7), "truncated"},
		{"extra byte", file(1, 1, 8, 0, 0, "", 0, 7, 7), bad},
		{"cut data", with(data[:len(data)-1]...), bad},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := decode(tt.in)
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

// 寸法だけを読むので、画素の分のメモリを使わない
func TestOpenLargest(t *testing.T) {
	t.Parallel()
	f, err := png.Open([]byte(header(math.MaxInt32, math.MaxInt32, 8, 0, 0, 0, 0)))
	if err != nil {
		t.Fatal(err)
	}
	if f.Width != math.MaxInt32 || f.Height != math.MaxInt32 {
		t.Errorf("size = %d×%d", f.Width, f.Height)
	}
}

func TestFits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		width, height uint32
		limit         int64
		pixels        int64
		want          bool
	}{
		{"no pixels left", 1, 1, 0, 1, false},
		{"small", 3, 5, png.MaxPixels, 15, true},
		{"under what is left", 3, 5, 16, 15, true},
		{"all that is left", 3, 5, 15, 15, true},
		{"over what is left", 3, 5, 14, 15, false},
		{"pixels at the limit", 4096, 4096, png.MaxPixels, 1 << 24, true},
		{"pixels over the limit", 4096, 4097, png.MaxPixels, 1<<24 + 1<<12, false},
		{"width at the limit", 1 << 16, 1, png.MaxPixels, 1 << 16, true},
		{"width over the limit", 1<<16 + 1, 1, png.MaxPixels, 1<<16 + 1, false},
		{"tall", 1, 1 << 24, png.MaxPixels, 1 << 24, true},
		{"pixels that overflow 32 bits", 1 << 16, 1 << 16, png.MaxPixels, 1 << 32, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, err := png.Open([]byte(header(tt.width, tt.height, 8, 0, 0, 0, 0)))
			if err != nil {
				t.Fatal(err)
			}
			if got := f.Pixels(); got != tt.pixels {
				t.Errorf("Pixels() = %d, want %d", got, tt.pixels)
			}
			if got := f.Fits(tt.limit); got != tt.want {
				t.Errorf("Fits(%d) = %t, want %t", tt.limit, got, tt.want)
			}
		})
	}
}

// 仕様にあるビット深度とカラータイプの組
func TestOpenFormats(t *testing.T) {
	t.Parallel()
	valid := map[byte][]byte{0: {1, 2, 4, 8, 16}, 2: {8, 16}, 3: {1, 2, 4, 8}, 4: {8, 16}, 6: {8, 16}}
	for depth := range byte(33) {
		for kind := range byte(9) {
			_, err := png.Open([]byte(header(1, 1, depth, kind, 0, 0, 0)))
			if want := slices.Contains(valid[kind], depth); (err == nil) != want {
				t.Errorf("depth %d, color %d: err = %v, want valid %t", depth, kind, err, want)
			}
		}
	}
}

// インターレースの並びが 2 周目に入る大きさまで
func TestDecodeInterlaced(t *testing.T) {
	t.Parallel()
	for _, size := range []uint32{2, 3, 4, 8, 9, 17} {
		var rows []byte
		for _, p := range [][4]uint32{ // 仕様の、始まりの x と y、x と y の間隔
			{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2},
		} {
			for y := p[1]; y < size && p[0] < size; y += p[3] {
				rows = append(rows, 0)
				for x := p[0]; x < size; x += p[2] {
					rows = append(rows, byte((y*size+x)&0xff))
				}
			}
		}
		img, err := decode(file(size, size, 8, 0, 1, "", rows...))
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		for i, v := range img.Light {
			if int(v) != i&0xff {
				t.Fatalf("size %d: pixel %d = %d", size, i, v)
			}
		}
	}
}

type canvas interface {
	image.Image
	Set(x, y int, c color.Color)
}

// 標準ライブラリが書いたものを読む
func TestDecodeEncoded(t *testing.T) {
	t.Parallel()
	//nolint:gosec // 同じシードから同じ形を作り直すためで、秘密の値には使わない
	random := rand.New(rand.NewPCG(1, 2))
	value := func() uint8 { return uint8(random.UintN(256) & 0xff) }
	bounds := image.Rect(0, 0, 37, 23)
	wide := make(color.Palette, 0, 200)
	for range cap(wide) {
		wide = append(wide, color.NRGBA{R: value(), G: value(), A: value()})
	}
	tests := []struct {
		name string
		img  canvas
	}{
		{"gray", image.NewGray(bounds)},
		{"gray 16", image.NewGray16(bounds)},
		{"rgb", image.NewRGBA(bounds)},
		{"rgba", image.NewNRGBA(bounds)},
		{"rgba 16", image.NewNRGBA64(bounds)},
		{"small palette", image.NewPaletted(bounds, wide[:4])},
		{"palette", image.NewPaletted(bounds, wide)},
	}
	for _, tt := range tests {
		alpha := func(int) uint8 { return 255 }
		if strings.HasPrefix(tt.name, "rgba") {
			alpha = func(x int) uint8 { return uint8(x * 7 & 0xff) }
		}
		for y := range bounds.Dy() {
			for x := range bounds.Dx() {
				tt.img.Set(x, y, color.NRGBA{R: value(), G: value(), B: value(), A: alpha(x)})
			}
		}
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var b bytes.Buffer
			if err := stdpng.Encode(&b, tt.img); err != nil {
				t.Fatal(err)
			}
			got, err := decode(b.String())
			if err != nil {
				t.Fatal(err)
			}
			checkPixels(t, got, tt.img)
		})
	}
}

func checkPixels(t *testing.T, got trace.Image, want image.Image) {
	t.Helper()
	for i, light := range got.Light {
		c, ok := color.NRGBAModel.Convert(want.At(i%got.Width, i/got.Width)).(color.NRGBA)
		if !ok {
			t.Fatal("not an NRGBA color")
		}
		alpha := uint8(255)
		if got.Alpha != nil {
			alpha = got.Alpha[i]
		}
		// 見えない画素の色は、標準ライブラリでは黒になる
		if alpha != c.A || (alpha > 0 && math.Abs(float64(light)-float64(min(c.R, c.G, c.B))) > 2) {
			t.Fatalf("pixel %d = %d, alpha %d, want %v", i, light, alpha, c)
		}
	}
}
