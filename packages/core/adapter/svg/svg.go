// SVG のうち、塗りの形だけを読む
package svg

import (
	"errors"
	"fmt"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 画面が文言に置き換える
const (
	WarnMultipleColors = "svg_multiple_colors"
	WarnStyleElement   = "svg_style_element"
	WarnStrokeOnly     = "svg_stroke_only"
	WarnUse            = "svg_use"
	WarnClip           = "svg_clip"
	WarnText           = "svg_text"
	WarnImage          = "svg_image"
	WarnImageTooLarge  = "svg_image_too_large"
	WarnImageTones     = "svg_image_tones"
	WarnPaintServer    = "svg_paint_server"
	WarnNestedSVG      = "svg_nested_svg"
	WarnEntity         = "svg_entity"
	WarnRootTransform  = "svg_root_transform"
	WarnCSSGeometry    = "svg_css_geometry"
)

const (
	// Illustrator は編集用のデータを、ほかの道具は写真を base64 で埋め込み、数 MiB になることがある
	maxBytes = 10 << 20
	// ふつうのロゴは数百〜数千点。数バイトで 1 点を書けるので、バイト数だけでは後段の量を抑えられない。
	// 合成と押し出しまで通すと、TinyGo の WASM のメモリは 6 万点で最大 512 MiB、20 万点では 1〜2 GiB になり、
	// モバイルで落ちうる。時間も 6 万点なら、測った形のほとんどが画面側の期限 10 秒に収まる
	maxPoints = 60_000
	// ユーザー単位。二乗や行列の積があふれず、float64 の丸めも 1e-6 より小さく済む大きさ
	maxCoord = 1e9
)

// 塗りが 1 つもない（線だけ・文字だけなど）。Drawing の Warnings に読めなかったものが残る
var ErrNoShapes = errors.New("svg has no filled shapes")

// Y は SVG と逆に、上を正にしてある
type Drawing struct {
	Fills []outline.Fill
	// 最上位の svg に viewBox がなければ nil
	ViewBox *outline.Rect
	// JS に null でなく空の配列で渡すため、警告がなくても空のスライスにする
	Warnings []string
}

// ErrNoShapes のときだけ、エラーでも Drawing の ViewBox と Warnings を使える
func Parse(data []byte) (Drawing, error) {
	if len(data) > maxBytes {
		return Drawing{}, fmt.Errorf("svg must be at most %d bytes", maxBytes)
	}
	d := newDocument(string(data))
	if err := d.read(); err != nil {
		return Drawing{}, err
	}
	fills, err := d.fills()
	if err != nil {
		return Drawing{}, err
	}
	out := Drawing{Fills: fills, ViewBox: d.viewBox, Warnings: d.warnings}
	if len(fills) == 0 {
		return out, ErrNoShapes
	}
	return out, nil
}
