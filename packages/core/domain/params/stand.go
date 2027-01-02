package params

// プレートの下辺に付けるタブ
const (
	TabWidthMM  = 80.0
	TabLengthMM = 10.0
)

// 台座の上面に開き、下へ行くほど手前に寄るスロット
const (
	slotEndGapMM = 0.5
	// スロットの長さより広いプレートの下辺が台座の上面に載るよう、タブより深くする。
	// 傾いたタブは 10 mm まで届かないので、すき間はこの値より広い
	slotBottomGapMM = 0.2

	SlotLengthMM = TabWidthMM + slotEndGapMM + slotEndGapMM
	// 傾いた壁に垂直に測った幅。以前の箱形の台座と同じなので、刷ったプレートがそのまま差せる
	SlotWidthMM = 3.4
	// 上面から真下に測った深さ
	SlotDepthMM = TabLengthMM + slotBottomGapMM
	// 卓上のプレートを、見下ろす目のほうへ向ける
	SlotTiltDeg = 12.0
)

// 上へ行くほど細くなる台座。奥行きはスロットの口の中心から測る
const (
	StandHeightMM   = 12.5
	StandWidthMM    = 95.0
	StandTopWidthMM = 88.0
	StandFrontMM    = 12.0
	StandTopHalfMM  = 4.4 // 上面の、口の中心から手前と奥の縁まで
	// 底から垂直に立てる縁。薄い刃のような縁は刷りにくい
	StandRimMM = 1.6
	// すその角の半径。上面では StandTopHalfMM まで縮む
	StandCornerMM = 13.0

	// 斜面の奥の端。これより奥は縁と同じ高さの平らな足にする。斜面のまま伸ばすと、緩くなって隙間が出る
	StandSlopeBackMM = 28.0
	// 縦が長いほど重心が奥へ行く。既定の厚さ 2.6 mm の土台なら、遊びの分だけ奥へ傾いた状態から、さらに 10 度傾けても倒れない
	backPerHeight = 0.25
	// タブを付けてベッドに収まる縦の上限。これより長いプレートは刷れないので、台座も伸ばさない
	maxStandPlateMM = BedSizeMM - TabLengthMM
)

// スロットの口の中心から奥の縁まで
func (p Params) StandBackMM() float64 {
	return max(StandSlopeBackMM, min(p.HeightMM, maxStandPlateMM)*backPerHeight)
}

// スロットの幅からタブの厚さを引いた遊びの、差せてぐらつかない見込みの範囲。0.8 mm だけ実機で確かめた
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
	// 刷り上がりに出ない 1 µm 未満の端数で警告しないよう、µm に丸めて比べる
	thickness := toUM(p.BaseMM)
	switch {
	case thickness > toUM(SlotWidthMM-minSlotGapMM):
		return []string{WarnTabTooThick}
	case thickness < toUM(SlotWidthMM-maxSlotGapMM):
		return []string{WarnTabTooLoose}
	default:
		return nil
	}
}
