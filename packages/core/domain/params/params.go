// 単位はすべて mm
package params

import "fmt"

// Bambu Lab A1 mini のベッドと、そこで確かめた土台の厚さの推奨範囲
const (
	BedSizeMM = 180.0
	MinBaseMM = 2.4
	MaxBaseMM = 3.0
)

// 刷れるかどうかではなく、float32 の頂点座標が 0 や Inf に潰れないための範囲
const (
	minDimMM = 0.1
	maxDimMM = 1000.0
)

// 0.2〜0.8 mm のノズルで使う層の高さを含む範囲
const (
	minLayerMM = 0.05
	maxLayerMM = 1.0
)

type Params struct {
	WidthMM  float64
	HeightMM float64
	BaseMM   float64 // 1 色目の土台の厚さ
	RaiseMM  float64 // 2 色目の盛り上げの高さ
	// スライサーの設定に合わせる値。形には使わず、色を替える層を決める
	LayerMM      float64
	FirstLayerMM float64
	// 台座に差すタブをプレートの下辺に付ける
	Tab bool
	// プレートに載せる文字。改行で行を分ける
	Text string
	// 文字の em（全角 1 文字ぶんの正方形の一辺）
	TextMM float64
	// PNG・JPG のロゴだけに効く
	LogoArea LogoArea
}

// ロゴの画像のうち、盛り上げる所
type LogoArea string

const (
	LogoAuto      LogoArea = "auto"
	LogoDark      LogoArea = "dark"
	LogoDifferent LogoArea = "different" // 背景と違う色
)

// プレートの組み立てには使わないので、Validate と分ける
func (p Params) ValidateLogoArea() error {
	switch p.LogoArea {
	case LogoAuto, LogoDark, LogoDifferent:
		return nil
	default:
		return fmt.Errorf("logoArea must be auto, dark or different: %.32q", string(p.LogoArea))
	}
}

// 大きさは、A1 mini のベッドに、タブを足しても余裕を残して収まる正方形。
// 厚さと層の高さは、A1 mini で 170×100 mm のプレートがうまく刷れた値
const (
	defaultWidthMM  = 160.0
	defaultHeightMM = 160.0
	defaultBaseMM   = 2.6
	defaultRaiseMM  = 1.6
	defaultLayerMM  = 0.2 // 初層も同じ
)

func Default() Params {
	return Params{
		WidthMM: defaultWidthMM, HeightMM: defaultHeightMM, BaseMM: defaultBaseMM, RaiseMM: defaultRaiseMM,
		LayerMM: defaultLayerMM, FirstLayerMM: defaultLayerMM, TextMM: defaultTextMM,
		LogoArea: LogoAuto,
	}
}

// UI が文言に置き換える
const (
	WarnExceedsBed   = "exceeds_bed"
	WarnBaseTooThin  = "base_too_thin"
	WarnBaseTooThick = "base_too_thick"
)

func (p Params) Validate() ([]string, error) {
	if err := p.checkRange(); err != nil {
		return nil, err
	}
	return p.warnings(), nil
}

func (p Params) checkRange() error {
	// NaN も弾くため、範囲の中にあることを肯定形で確かめる
	for _, f := range []struct {
		name      string
		v, lo, hi float64
	}{
		{"widthMm", p.WidthMM, minDimMM, maxDimMM},
		{"heightMm", p.HeightMM, minDimMM, maxDimMM},
		{"baseMm", p.BaseMM, minDimMM, maxDimMM},
		{"layerMm", p.LayerMM, minLayerMM, maxLayerMM},
		{"firstLayerMm", p.FirstLayerMM, minLayerMM, maxLayerMM},
	} {
		if !(f.v >= f.lo && f.v <= f.hi) {
			return fmt.Errorf("%s must be between %g and %g mm: %g", f.name, f.lo, f.hi, f.v)
		}
	}
	// 0 は盛り上げなし
	if !(p.RaiseMM == 0 || (p.RaiseMM >= minDimMM && p.RaiseMM <= maxDimMM)) {
		return fmt.Errorf("raiseMm must be 0 or between %g and %g mm: %g", minDimMM, maxDimMM, p.RaiseMM)
	}
	return nil
}

// JS に null でなく空の配列で渡すため、警告がなくても空のスライスにする
func (p Params) warnings() []string {
	warnings := []string{}
	maxHeight := BedSizeMM
	if p.Tab {
		maxHeight -= TabLengthMM
	}
	if p.WidthMM > BedSizeMM || p.HeightMM > maxHeight {
		warnings = append(warnings, WarnExceedsBed)
	}
	if p.BaseMM < MinBaseMM {
		warnings = append(warnings, WarnBaseTooThin)
	}
	if p.BaseMM > MaxBaseMM {
		warnings = append(warnings, WarnBaseTooThick)
	}
	return append(warnings, p.tabWarnings()...)
}
