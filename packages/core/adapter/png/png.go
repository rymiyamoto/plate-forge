// PNG から、明るさと不透明度だけを読む
package png

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

const signature = "\x89PNG\r\n\x1a\n"

var (
	errNotPNG    = errors.New("not a PNG")
	errTruncated = errors.New("png is truncated")
)

// 寸法を見てから、画素を読むかを決められるように分けてある。
// image/png は TinyGo の WASM を約 85 KB 増やし、それだけで大きさの上限を超える（0.42.0）
type File struct {
	Width, Height int

	format format
	rest   []byte
}

type chunk struct {
	kind string
	data []byte
}

// CRC-32 の、1 バイトごとの表。hash/crc32 は WASM を約 4 KB 増やす
type chunkReader [1 << byteBits]uint32

func newChunkReader() *chunkReader {
	const polynomial = 0xedb88320
	var r chunkReader
	for i := range r {
		v := uint32(i)
		for range byteBits {
			v = v>>1 ^ -(v&1)&polynomial
		}
		r[i] = v
	}
	return &r
}

func (r *chunkReader) checksum(data []byte) uint32 {
	sum := ^uint32(0)
	for _, b := range data {
		sum = r[byte(sum&math.MaxUint8)^b] ^ sum>>byteBits
	}
	return ^sum
}

func (r *chunkReader) next(rest []byte) (chunk, []byte, error) {
	const (
		size = 4 // 長さ、種類、CRC のそれぞれ
		head = size + size
	)
	if len(rest) < head+size {
		return chunk{}, nil, errTruncated
	}
	n := int64(binary.BigEndian.Uint32(rest))
	if n > int64(len(rest)-head-size) {
		return chunk{}, nil, errTruncated
	}
	end := head + int(n)
	if r.checksum(rest[size:end]) != binary.BigEndian.Uint32(rest[end:]) {
		// 補助チャンク（名前が小文字で始まる）は、ブラウザと同じく捨てて読み進める
		if first := rest[size]; 'a' <= first && first <= 'z' {
			return chunk{}, rest[end+size:], nil
		}
		return chunk{}, nil, errors.New("png checksum does not match")
	}
	return chunk{kind: string(rest[size:head]), data: rest[head:end]}, rest[end+size:], nil
}

func Open(data []byte) (*File, error) {
	rest, ok := bytes.CutPrefix(data, []byte(signature))
	if !ok {
		return nil, errNotPNG
	}
	c, rest, err := newChunkReader().next(rest)
	if err != nil {
		return nil, err
	}
	f, err := readHeader(c)
	if err != nil {
		return nil, err
	}
	f.rest = rest
	return f, nil
}

func readHeader(c chunk) (*File, error) {
	const (
		size    = 13
		height  = 4
		depth   = 8
		color   = 9
		methods = 10 // 圧縮とフィルターの方式。どちらも 0 しかない
		adam7   = 12
	)
	if c.kind != "IHDR" || len(c.data) != size {
		return nil, errors.New("png has no header")
	}
	w, h := binary.BigEndian.Uint32(c.data), binary.BigEndian.Uint32(c.data[height:])
	if min(w, h) == 0 || max(w, h) > math.MaxInt32 {
		return nil, fmt.Errorf("png has a bad size: %d %d", w, h)
	}
	f := format{depth: int(c.data[depth]), color: c.data[color], interlaced: c.data[adam7] == 1}
	if !f.valid() || string(c.data[methods:adam7]) != "\x00\x00" || c.data[adam7] > 1 {
		return nil, errors.New("png has an unknown format")
	}
	return &File{Width: int(w), Height: int(h), format: f}, nil
}

// 画素数に比例するメモリを使うので、先に Width と Height を確かめること
func (f *File) Decode() (trace.Image, error) {
	compressed, err := f.chunks()
	if err != nil {
		return trace.Image{}, err
	}
	z, err := newInflater(compressed)
	if err != nil {
		return trace.Image{}, err
	}
	img := trace.Image{Width: f.Width, Height: f.Height, Luma: make([]uint8, f.Width*f.Height)}
	if f.format.transparent() {
		img.Alpha = make([]uint8, len(img.Luma))
	}
	for _, p := range f.format.passes() {
		if err := f.readPass(z, img, p); err != nil {
			return trace.Image{}, err
		}
	}
	return img, z.finish()
}

// 色の表を読み、画素のデータをつなげて返す
func (f *File) chunks() ([]byte, error) {
	var data []byte
	r := newChunkReader()
	for rest := f.rest; ; {
		c, after, err := r.next(rest)
		if err != nil {
			return nil, err
		}
		rest = after
		switch c.kind {
		case "PLTE":
			err = f.format.readPalette(c.data)
		case "tRNS":
			err = f.format.readTransparency(c.data)
		case "IDAT":
			if data == nil {
				// 1 つだけのことが多いので、写さない。後ろに足すときは写しになる
				data = slices.Clip(c.data)
			} else {
				data = append(data, c.data...)
			}
		case "IEND":
			return data, f.format.checkPalette()
		default:
		}
		if err != nil {
			return nil, err
		}
	}
}

func (f *File) readPass(z *inflater, img trace.Image, p pass) error {
	w, h := count(f.Width, p.x, p.stepX), count(f.Height, p.y, p.stepY)
	if w == 0 || h == 0 {
		return nil
	}
	bits := f.format.bits()
	// 先頭の 1 バイトはフィルターの種類
	size := 1 + (w*bits+byteBits-1)/byteBits
	row, above := make([]byte, size), make([]byte, size)
	for y := range h {
		if err := z.read(row); err != nil {
			return err
		}
		if err := unfilter(row[0], row[1:], above[1:], max(bits/byteBits, 1)); err != nil {
			return err
		}
		at := (p.y+y*p.stepY)*f.Width + p.x
		for x := range w {
			v := f.format.pixel(row[1:], x)
			img.Luma[at] = v.luma
			if img.Alpha != nil {
				img.Alpha[at] = v.alpha
			}
			at += p.stepX
		}
		row, above = above, row
	}
	return nil
}

// row をフィルターをかける前に戻す。left は左の画素までのバイト数
func unfilter(kind byte, row, above []byte, left int) error {
	const (
		none = iota
		sub
		up
		average
		paeth
	)
	if kind > paeth {
		return errors.New("png has an unknown filter")
	}
	if kind == none {
		return nil
	}
	for i := range row {
		var a, c byte
		if i >= left {
			a, c = row[i-left], above[i-left]
		}
		switch b := above[i]; kind {
		case sub:
			row[i] += a
		case up:
			row[i] += b
		case average:
			const half = 2
			row[i] += byte((int(a) + int(b)) / half & math.MaxUint8)
		default:
			row[i] += predict(a, b, c)
		}
	}
	return nil
}

// a + b - c にいちばん近いもの。同じなら a、b、c の順
func predict(a, b, c byte) byte {
	abs := func(v int) int { return max(v, -v) }
	da, db := int(b)-int(c), int(a)-int(c)
	dc := abs(da + db)
	da, db = abs(da), abs(db)
	switch {
	case da <= db && da <= dc:
		return a
	case db <= dc:
		return b
	default:
		return c
	}
}

// 画像から飛び飛びに取った画素の組
type pass struct{ x, y, stepX, stepY int }

// size のうち、from から step ごとに取る数
func count(size, from, step int) int { return (size - from + step - 1) / step }
