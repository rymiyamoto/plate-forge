package params

// プレートの下辺に付けるタブ
const (
	TabWidthMM  = 80.0
	TabLengthMM = 10.0
)

// タブを差す台座と、その上面のスロット。遊びは計算の値で、実機では確かめていない
const (
	slotEndGapMM = 0.5
	// スロットの長さより広いプレートの下辺が台座の上面に載るよう、タブより深くする
	slotBottomGapMM = 0.5

	SlotLengthMM = TabWidthMM + slotEndGapMM + slotEndGapMM
	SlotWidthMM  = 5.0
	SlotDepthMM  = TabLengthMM + slotBottomGapMM

	StandWidthMM  = 100.0
	StandDepthMM  = 40.0
	StandFloorMM  = 3.0
	StandHeightMM = StandFloorMM + SlotDepthMM
)

// スロットの幅からタブの厚さを引いた遊びの、差せてぐらつかない見込みの範囲
const (
	minSlotGapMM = 0.2
	maxSlotGapMM = 1.0
)

// UI が文言に置き換える
const (
	WarnTabTooThick = "tab_too_thick"
	WarnTabTooLoose = "tab_too_loose"
)

func (p Params) tabWarnings() []string {
	if !p.Tab {
		return nil
	}
	// タブの厚さは土台と盛り上げの合計。mm の浮動小数点の和は端の値からずれるので、µm の整数で比べる
	thickness := toUM(p.BaseMM + p.RaiseMM)
	switch {
	case thickness > toUM(SlotWidthMM-minSlotGapMM):
		return []string{WarnTabTooThick}
	case thickness < toUM(SlotWidthMM-maxSlotGapMM):
		return []string{WarnTabTooLoose}
	default:
		return nil
	}
}
