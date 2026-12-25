package generate

import (
	"fmt"
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

// プレートの下辺の中央から -Y へ伸びるタブ
func tabOutline(p params.Params) []outline.GridPoint {
	x, top := halfGrid(params.TabWidthMM), -halfGrid(p.HeightMM)
	bottom := top - toGrid(params.TabLengthMM)
	return []outline.GridPoint{{X: -x, Y: bottom}, {X: x, Y: bottom}, {X: x, Y: top}, {X: -x, Y: top}}
}

// プレートとタブをひと続きにした外周
func tabbedOutline(p params.Params) []outline.GridPoint {
	tab, body := tabOutline(p), centered(p.WidthMM, p.HeightMM)
	if tab[1].X == body[1].X {
		// 幅がタブと重なるので肩がなく、縦に伸びた 1 つの四角になる
		return slices.Concat(tab[:2], body[2:])
	}
	return slices.Concat(tab[:3], body[1:], body[:1], tab[3:])
}

const (
	// 1 段が 0.3 mm ほどになる数。層の高さ（0.2 mm）に近く、刷っても段が目立たない見込み
	slopeSteps = 36
	// 角の 1 つを分ける数。円からのずれは 0.03 mm まで
	cornerSteps = 12
	// 奥の斜面の反り。1 ならまっすぐで、大きいほど低い所が緩くなる。0.2 mm の層で 1 層に 0.67 mm 以上下がると、
	// Bambu Studio の既定の設定では見える所の壁が 1 本になり、隙間が出る。この値なら 0.60 mm まで
	backCurve = 1.4
	half      = 0.5
	// 手前の縁の寄りで奥行きの半分が縮む分。角の半径も同じだけ縮める
	cornerFrontMM = (params.StandFrontMM - params.StandTopHalfMM) * half
	cornerBackMM  = params.StandCornerMM - params.StandTopHalfMM - cornerFrontMM
)

// タブを差す台座。底面が z=0、スロットの口の中心が xy の原点で、-Y が手前。プレートの縦だけで形が変わる
func Stand(p params.Params) ([]float32, error) {
	if _, err := validate(p, nil); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	positions, err := mesh.Loft(moundLevels(p.StandBackMM()), slotLevels())
	if err != nil {
		return nil, fmt.Errorf("loft stand: %w", err)
	}
	return positions, nil
}

func moundLevels(back float64) []mesh.Level {
	levels := make([]mesh.Level, slopeSteps+1)
	for i := range levels {
		t := float64(i) / slopeSteps
		s := 1 - t
		curve := math.Pow(s, backCurve)
		levels[i] = mesh.Level{
			Ring: rounded(
				params.StandWidthMM-(params.StandWidthMM-params.StandTopWidthMM)*t,
				params.StandFrontMM-(params.StandFrontMM-params.StandTopHalfMM)*t,
				params.StandTopHalfMM+(params.StandSlopeBackMM-params.StandTopHalfMM)*curve,
				// 奥行きの半分と同じ曲線で縮めないと、縮み方の変わる高さで四隅に折れ目が出る
				params.StandTopHalfMM+cornerFrontMM*s+cornerBackMM*curve,
			),
			Z: params.StandRimMM + (params.StandHeightMM-params.StandRimMM)*t,
		}
	}
	foot := levels[0].Ring
	if back > params.StandSlopeBackMM {
		slope := foot
		foot = withSides(rounded(params.StandWidthMM, params.StandFrontMM, back, params.StandCornerMM), slope)
		for i := range levels {
			levels[i].Ring = withSides(levels[i].Ring, levels[i].Ring)
		}
		levels = append([]mesh.Level{{Ring: foot, Z: params.StandRimMM}}, levels...)
	}
	// 上の段と同じ形を底に置き、縁を垂直に立てる
	return append([]mesh.Level{{Ring: foot}}, levels...)
}

// 奥の 2 つの角の外側に、sides の同じ角の端の点を足す。足の縁の途中に斜面の角の端が来るので、
// 足の輪にも点がないと辺が食い違う（T 字接合）
func withSides(ring, sides []outline.GridPoint) []outline.GridPoint {
	const back = 2 * (cornerSteps + 1)
	return slices.Concat(sides[:1], ring[:back], sides[back-1:back], ring[back:])
}

// 手前 -front から奥 back までの、角の丸い長方形。右の奥の角から反時計回り
func rounded(width, front, back, radius float64) []outline.GridPoint {
	center, halfDepth := (back-front)*half, (back+front)*half
	corners := [...]struct{ x, y float64 }{{1, 1}, {-1, 1}, {-1, -1}, {1, -1}}
	ring := make([]outline.GridPoint, 0, len(corners)*(cornerSteps+1))
	for corner, side := range corners {
		for i := range cornerSteps + 1 {
			if corner%2 == 1 {
				i = cornerSteps - i
			}
			// 向かい合う角を同じ値の符号違いで置く。半径が奥行きの半分のとき、角の境目の点がちょうど重なる
			sin, cos := math.Sincos(float64(i) / cornerSteps * math.Pi * half)
			ring = append(ring, outline.GridPoint{
				X: toGrid(side.x * (width*half - radius + radius*cos)),
				Y: toGrid(center + side.y*(halfDepth-radius+radius*sin)),
			})
		}
	}
	return ring
}

func slotLevels() []mesh.Level {
	const tilt = params.SlotTiltDeg * math.Pi / 180
	mouth := centered(params.SlotLengthMM, params.SlotWidthMM/math.Cos(tilt))
	slices.Reverse(mouth)
	floor := slices.Clone(mouth)
	for i := range floor {
		floor[i].Y -= toGrid(params.SlotDepthMM * math.Tan(tilt))
	}
	return []mesh.Level{
		{Ring: floor, Z: params.StandHeightMM - params.SlotDepthMM},
		{Ring: mouth, Z: params.StandHeightMM},
	}
}

// 原点を中心にした四角。左下から反時計回り
func centered(width, height float64) []outline.GridPoint {
	x, y := halfGrid(width), halfGrid(height)
	return []outline.GridPoint{{X: -x, Y: -y}, {X: x, Y: -y}, {X: x, Y: y}, {X: -x, Y: y}}
}

func halfGrid(mm float64) int64 { return toGrid(mm * half) }

func toGrid(mm float64) int64 { return int64(math.Round(mm * outline.GridPerMM)) }
