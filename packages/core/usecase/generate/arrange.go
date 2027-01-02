package generate

import (
	"errors"
	"fmt"
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
)

// 画面が文言に置き換える
const (
	// 指定の大きさでは入らないので縮めた
	WarnTextShrunk = "text_shrunk"
	// 日本語が、刷るとつぶれる大きさになった
	WarnTextTooSmall = "text_too_small"
)

// 文字の誤りを、ロゴの誤りと見分けるため
var ErrText = errors.New("place text")

type Text struct {
	// 1 em（全角 1 文字ぶんの正方形の一辺）を 1 とする
	Fills []outline.Fill
}

// 土台の上に載せる形。部品にしないものは空
type arrangement struct {
	logo, text outline.Region
	// 実際に置いた 1 em の大きさ
	textMM float64
}

// ロゴと文字は同じ層に載せ、色替えを 1 回で済ませる
func (res *Result) addRaised(p params.Params, logo *Logo, text *Text) error {
	placed, err := arrange(p, logo, text)
	if err != nil {
		return err
	}
	res.LogoEmpty = logo != nil && len(placed.logo) == 0
	res.TextEmpty = text != nil && len(placed.text) == 0
	if len(placed.text) > 0 {
		res.Warnings = append(res.Warnings, textWarnings(p, placed.textMM)...)
	}
	if p.RaiseMM == 0 || len(placed.logo)+len(placed.text) == 0 {
		return nil
	}
	for _, part := range []struct {
		name   string
		region outline.Region
	}{{name: plate.PartLogo, region: placed.logo}, {name: plate.PartText, region: placed.text}} {
		if len(part.region) == 0 {
			continue
		}
		positions, err := mesh.Extrude(part.region, p.BaseMM, p.BaseMM+p.RaiseMM)
		if err != nil {
			return fmt.Errorf("extrude %s: %w", part.name, err)
		}
		res.Parts = append(res.Parts, plate.Part{Name: part.name, Filament: filamentLogo, Positions: positions})
	}
	change, layerWarnings := p.ColorChange()
	res.ColorChange = &change
	res.Warnings = append(res.Warnings, layerWarnings...)
	return nil
}

type Room struct{ WidthMM, HeightMM float64 }

// ロゴと文字を置ける、余白の内側
func Inside(p params.Params) Room {
	const (
		marginRatio = 0.1 // プレートの短い辺に対して
		sides       = 2
	)
	margins := min(p.WidthMM, p.HeightMM) * marginRatio * sides
	return Room{WidthMM: p.WidthMM - margins, HeightMM: p.HeightMM - margins}
}

// ロゴの下に文字を置き、ひとまとまりにして中央にそろえる
func arrange(p params.Params, logo *Logo, text *Text) (arrangement, error) {
	const (
		gapRatio = 0.05 // プレートの短い辺に対して
		half     = 0.5
	)
	room := Inside(p)
	width, height := room.WidthMM, room.HeightMM
	if text == nil {
		region, err := placeLogo(*logo, width, height)
		return arrangement{logo: region}, err
	}
	if logo == nil {
		return placeText(p, *text, width, height)
	}
	out, err := placeText(p, *text, width, height*half)
	if err != nil {
		return arrangement{}, err
	}
	gap := min(p.WidthMM, p.HeightMM) * gapRatio
	logoHeight := height
	if len(out.text) > 0 {
		logoHeight -= gap + float64(tall(out.text))/outline.GridPerMM
	}
	out.logo, err = placeLogo(*logo, width, logoHeight)
	if err != nil {
		return arrangement{}, err
	}
	if len(out.logo) == 0 {
		return placeText(p, *text, width, height)
	}
	if len(out.text) > 0 {
		out.stack(int64(math.Round(gap * outline.GridPerMM)))
	}
	return out, nil
}

func tall(r outline.Region) int64 {
	box := r.Bounds()
	return box.Max.Y - box.Min.Y
}

// gap は格子の目盛り
func (a *arrangement) stack(gap int64) {
	const half = 2
	total := tall(a.logo) + gap + tall(a.text)
	bottom := -total / half
	a.logo = a.logo.ShiftY(bottom + total - a.logo.Bounds().Max.Y)
	a.text = a.text.ShiftY(bottom - a.text.Bounds().Min.Y)
}

func placeLogo(logo Logo, widthMM, heightMM float64) (outline.Region, error) {
	region, err := outline.Place(logo.Fills, logo.Clip, widthMM, heightMM)
	if err != nil && !errors.Is(err, outline.ErrNoArea) {
		return nil, fmt.Errorf("place logo: %w", err)
	}
	return region, nil
}

func placeText(p params.Params, text Text, widthMM, heightMM float64) (arrangement, error) {
	region, size, err := outline.PlaceUpTo(text.Fills, p.TextMM, widthMM, heightMM)
	if err != nil && !errors.Is(err, outline.ErrNoArea) {
		return arrangement{}, fmt.Errorf("%w: %w", ErrText, err)
	}
	return arrangement{text: region, textMM: size}, nil
}

func textWarnings(p params.Params, sizeMM float64) []string {
	// A1 mini で刷って確かめた、日本語が読める下限
	const readableMM = 6
	var warnings []string
	if sizeMM < p.TextMM {
		warnings = append(warnings, WarnTextShrunk)
	}
	if sizeMM < readableMM && japanese(p.Text) {
		warnings = append(warnings, WarnTextTooSmall)
	}
	return warnings
}

// 画の多い文字があるか。unicode の表を使うと WASM が約 0.12 MB 増えるので、範囲で見る
func japanese(text string) bool {
	ranges := [...]struct{ first, last rune }{
		{0x3005, 0x3007},   // 々〆〇
		{0x3040, 0x30ff},   // ひらがな・カタカナ
		{0x31f0, 0x9fff},   // 小さいカタカナ・囲み文字・単位の記号・漢字
		{0xf900, 0xfaff},   // 互換漢字
		{0xff66, 0xff9f},   // 半角カタカナ
		{0x20000, 0x3ffff}, // 追加漢字面・第三漢字面
	}
	for _, c := range text {
		for _, r := range ranges {
			if c >= r.first && c <= r.last {
				return true
			}
		}
	}
	return false
}
