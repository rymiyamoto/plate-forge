// PNG の画像 1 枚から、盛り上げる形を取る
package raster

import (
	"errors"
	"fmt"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/curve"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/png"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

// 画面が文言に置き換える
const WarnTones = "image_tones"

const maxPoints = curve.MaxPoints

var errTooLarge = errors.New("image is too large")

// Y は画像と逆に、上を正にしてある
type Drawing struct {
	// 盛り上げる所がなければ空
	Fills []outline.Fill
	// JS に null でなく空の配列で渡すため、警告がなくても空のスライスにする
	Warnings []string
}

func Parse(data []byte, area params.LogoArea) (Drawing, error) {
	file, err := png.Open(data)
	if err != nil {
		return Drawing{}, fmt.Errorf("open: %w", err)
	}
	if !file.Fits(png.MaxPixels) {
		return Drawing{}, fmt.Errorf("%w: %d×%d", errTooLarge, file.Width, file.Height)
	}
	img, err := file.Decode()
	if err != nil {
		return Drawing{}, fmt.Errorf("decode: %w", err)
	}
	shapes, err := tracerOf(area)(img, maxPoints)
	if err != nil {
		return Drawing{}, fmt.Errorf("trace: %w", err)
	}
	out := Drawing{Warnings: []string{}}
	if shapes.Toned {
		out.Warnings = append(out.Warnings, WarnTones)
	}
	// 暗い所が細かすぎて落ちた絵の明るい所は、地の色なので盛り上げない
	if !shapes.Specks {
		out.Fills = []outline.Fill{
			{Rings: flip(shapes.Opaque), Cutout: true},
			{Rings: flip(shapes.Dark)},
		}
	}
	return out, nil
}

// area は params で確かめてあり、知らない値は来ない
func tracerOf(area params.LogoArea) func(trace.Image, int) (trace.Shapes, error) {
	if area == params.LogoDark {
		return trace.Trace
	}
	if area == params.LogoDifferent {
		return trace.Different
	}
	return trace.Auto
}

func flip(rings []outline.Ring) []outline.Ring {
	for _, r := range rings {
		for i := range r {
			r[i].Y = -r[i].Y
		}
	}
	return rings
}
