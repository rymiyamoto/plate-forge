package params

import "math"

// 層ごとに刷るときの高さの警告。UI が文言に置き換える
const (
	WarnBaseOffLayers       = "base_off_layers"
	WarnBaseBelowFirstLayer = "base_below_first_layer"
	WarnRaiseBelowLayer     = "raise_below_layer"
)

// 2 色目を刷り始める層。2.6-0.2 が 0.2 で割り切れないなど、mm の浮動小数点では層を数え間違えるので µm の整数で持つ
type ColorChange struct {
	TopUM   int64 // 層の上面の高さ。Bambu Studio の layer_z にあたる
	PitchUM int64
}

func (c ColorChange) TopMM() float64 { return float64(c.TopUM) / umPerMM }

const umPerMM = 1000

func toUM(mm float64) int64 { return int64(math.Round(mm * umPerMM)) }

// 範囲を Validate で確かめてから呼ぶこと（ピッチが 0 だと 0 で割る）
func (p Params) ColorChange() (ColorChange, []string) {
	first, pitch, raise := toUM(p.FirstLayerMM), toUM(p.LayerMM), toUM(p.RaiseMM)
	above := toUM(p.BaseMM) - first
	var warnings []string
	switch {
	case above < 0:
		warnings = append(warnings, WarnBaseBelowFirstLayer)
	case above%pitch != 0:
		warnings = append(warnings, WarnBaseOffLayers)
	default:
		// 土台の上の面が層の境目にそろう
	}
	if raise < pitch {
		warnings = append(warnings, WarnRaiseBelowLayer)
	}
	// 初層より上の n 番目の層は、中央の高さが 初層 + n×ピッチ - ピッチ/2。スライサーは中央の高さの断面を刷るので、
	// これが土台の厚さを超える最初の n を選ぶ。ピッチの半分が µm に収まらないことがあるので 2 倍して比べる
	n := max((above+above+pitch)/(pitch+pitch)+1, 1)
	return ColorChange{TopUM: first + n*pitch, PitchUM: pitch}, warnings
}
