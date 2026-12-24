package wasmapi

import (
	"errors"
	"fmt"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/font"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

// 文字の部品を作らなかった。字形に輪がないか、プレートが小さすぎてつぶれた。
// どの文字にも字形がないときは、font.WarnMissingGlyphs だけを付ける
const WarnTextNoShapes = "text_no_shapes"

var errNoFont = errors.New("no font is set")

// 以後の Generate と Export で使う。読めなければ、前のフォントを残す。
// data を持ち続けるので、呼び出し側は書き換えないこと
func (c *Core) SetFont(data []byte) error {
	f, err := font.Parse(data)
	if err != nil {
		return invalidFont(err)
	}
	c.font = f
	return nil
}

// 画面はこの接頭辞で、文字を直すかフォントを替えるかを案内する
func invalidFont(err error) error { return fmt.Errorf("invalid font: %w", err) }

func invalidText(err error) error { return fmt.Errorf("invalid text: %w", err) }

type drawnText struct {
	// 文字がなければ nil
	shape    *generate.Text
	warnings []string
}

func (c *Core) drawText(p params.Params) (drawnText, error) {
	if !p.HasText() {
		return drawnText{}, nil
	}
	if c.font == nil {
		return drawnText{}, invalidFont(errNoFont)
	}
	room := generate.Inside(p)
	drawing, err := c.font.Draw(p.Text, font.Size{EmMM: p.TextMM, WidthMM: room.WidthMM, HeightMM: room.HeightMM})
	if errors.Is(err, font.ErrTooComplex) {
		return drawnText{}, invalidText(err)
	}
	if err != nil {
		return drawnText{}, invalidFont(err)
	}
	return drawnText{shape: &generate.Text{Fills: drawing.Fills}, warnings: drawing.Warnings}, nil
}

// 形がないのは、字形のない文字を省いたため
func (t drawnText) unreadable() bool { return len(t.shape.Fills) == 0 && len(t.warnings) > 0 }
