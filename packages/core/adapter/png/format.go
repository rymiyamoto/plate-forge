package png

import (
	"encoding/binary"
	"errors"
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

const (
	colorGray      = 0
	colorRGB       = 2
	colorPalette   = 3
	colorGrayAlpha = 4
	colorRGBA      = 6
)

const (
	rgb    = 3
	opaque = math.MaxUint8
)

type format struct {
	// 1 つの値のビット数
	depth      int
	color      byte
	interlaced bool
	// パレット。範囲外の番号は黒にする
	entries             int
	light, paletteAlpha [256]uint8
	paletteColors       [256]trace.Color
	// 透明とみなす 1 色。hasKey が偽なら使わない
	key    [rgb]uint16
	hasKey bool
}

func (f *format) valid() bool {
	switch f.depth {
	case 1, 2, 4: //nolint:mnd // PNG の仕様にあるビット深度
		return f.color == colorGray || f.color == colorPalette
	case byteBits:
		return f.channels() > 0
	case byteBits + byteBits:
		return f.channels() > 0 && f.color != colorPalette
	default:
		return false
	}
}

func (f *format) channels() int {
	switch f.color {
	case colorGray, colorPalette:
		return 1
	case colorGrayAlpha:
		return 1 + 1
	case colorRGB:
		return rgb
	case colorRGBA:
		return rgb + 1
	default:
		return 0
	}
}

func (f *format) bits() int { return f.depth * f.channels() }

func (f *format) hasAlpha() bool { return f.color == colorGrayAlpha || f.color == colorRGBA }

func (f *format) colored() bool { return f.color == colorPalette || f.channels() >= rgb }

func (f *format) transparent() bool { return f.hasKey || f.hasAlpha() }

func (f *format) passes() []pass {
	if !f.interlaced {
		return []pass{{0, 0, 1, 1}}
	}
	return []pass{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}}
}

func (f *format) readPalette(data []byte) error {
	if f.color != colorPalette {
		return nil // ほかの形式では、減色するときの推奨の色なので読まない
	}
	if f.entries > 0 || len(data) == 0 || len(data)%rgb != 0 || len(data)/rgb > 1<<f.depth {
		return errors.New("png has a bad palette")
	}
	f.entries = len(data) / rgb
	for i := range f.paletteAlpha {
		f.paletteAlpha[i] = opaque
	}
	for i := range f.entries {
		r, g, b := data[i*rgb], data[i*rgb+1], data[i*rgb+2]
		f.light[i], f.paletteColors[i] = min(r, g, b), trace.NewColor(r, g, b)
	}
	return nil
}

func (f *format) checkPalette() error {
	if f.color == colorPalette && f.entries == 0 {
		return errors.New("png has no palette")
	}
	return nil
}

func (f *format) readTransparency(data []byte) error {
	const size = 2
	switch {
	case f.hasAlpha():
		return nil // 仕様は禁じているが、ブラウザは無視して表示する
	case f.color == colorPalette && f.entries > 0 && len(data) <= f.entries:
		copy(f.paletteAlpha[:], data)
	case (f.color == colorGray || f.color == colorRGB) && len(data) == f.channels()*size:
		for i := range f.channels() {
			f.key[i] = binary.BigEndian.Uint16(data[i*size:])
		}
	default:
		return errors.New("png has bad transparency")
	}
	f.hasKey = true
	return nil
}

type pixel struct {
	light, alpha uint8
	color        trace.Color
}

// 行の x 番目の画素
func (f *format) pixel(row []byte, x int) pixel {
	n := f.channels()
	if f.color == colorPalette {
		i := f.sample(row, x)
		return pixel{light: f.light[i], alpha: f.paletteAlpha[i], color: f.paletteColors[i]}
	}
	// 灰色なら先頭だけを使う
	var c [rgb]uint16
	colors := min(n, rgb)
	if n == 1+1 {
		colors = 1
	}
	for i := range colors {
		c[i] = f.sample(row, x*n+i)
	}
	p := pixel{light: f.scale(c[0]), alpha: opaque}
	if n > colors {
		p.alpha = f.scale(f.sample(row, x*n+colors))
	} else if f.hasKey && c == f.key {
		p.alpha = 0
	}
	if colors > 1 {
		r, g, b := p.light, f.scale(c[1]), f.scale(c[2])
		p.light, p.color = min(r, g, b), trace.NewColor(r, g, b)
	}
	return p
}

// 行の i 番目の値
func (f *format) sample(row []byte, i int) uint16 {
	switch f.depth {
	case byteBits:
		return uint16(row[i])
	case byteBits + byteBits:
		return binary.BigEndian.Uint16(row[i+i:])
	default:
		perByte := byteBits / f.depth
		shift := byteBits - f.depth*(i%perByte+1)
		return uint16(row[i/perByte]>>shift) & f.most()
	}
}

func (f *format) most() uint16 { return uint16(1<<f.depth - 1) }

// 0〜255 にする
func (f *format) scale(v uint16) uint8 {
	return uint8(uint32(v) * math.MaxUint8 / uint32(f.most()) & math.MaxUint8)
}
