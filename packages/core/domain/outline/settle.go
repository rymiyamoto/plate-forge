package outline

import "slices"

// 頂点は元の曲線の上にあるので、折れ線からは Tolerance の 1 倍までしか離れない。残りは、書き出しで座標の桁が落ちる分
const slack = 8

// 置いたあとの大きさで、これより広くは寄せない。広げるほど、重ねた塗りの間の細い線や隙間がつぶれる
const maxReach = 0.08 * GridPerMM

// 大きさが size の形だけを置くときに、寄せてよい近さ
func (p plate) reach(size GridPoint) float64 {
	const half = 0.5
	return maxReach * half / p.halfScale(size)
}

// 曲線の細かさから決まる limit までの近さで寄せて重ねる。大きい図形が隠れて小さい形だけが残ると、
// 広げたあとでは limit が広すぎるので、残った形に見合う近さで重ね直す
func settle(layers []layer, on plate, limit float64) (Region, error) {
	region, err := pile(join(layers, limit, everywhere(limit)))
	if err != nil {
		return nil, err
	}
	allowed := 0.0
	if len(region) > 0 {
		allowed = on.reach(region.box().size())
	}
	// 外接矩形の測り方の違いだけで重ね直さないための余裕
	const margin = 1.1
	if limit <= allowed*margin {
		return region, nil
	}
	// 隠れた大きい図形どうしは広く、残った小さい図形どうしは狭く寄せて、残る範囲を決める。
	// 初めからどれも狭く寄せると、隠れた図形の折れ線のずれがかけらになって範囲を広げる
	region, err = pile(join(layers, limit, on.reach))
	if err != nil || len(region) == 0 {
		return nil, err
	}
	window := region.box()
	reach := on.reach(window.size())
	joined := join(within(layers, window), reach, everywhere(reach))
	// 狭く寄せると、隠れた図形のかけらが範囲の外に出る
	return pile(appendLayer(joined, window.outside()))
}

func everywhere(reach float64) func(GridPoint) float64 {
	return func(GridPoint) float64 { return reach }
}

// 残る範囲から離れた塗りを外す
func within(layers []layer, window box) []layer {
	var out []layer
	for _, l := range layers {
		for _, p := range l.parts {
			if !p.box.apart(window) {
				out = appendLayer(out, layer{parts: []part{p}, cutout: l.cutout})
			}
		}
	}
	return out
}

// 四角の外を切り抜く塗り
func (b box) outside() layer {
	hole := b.ring()
	slices.Reverse(hole)
	all := box{lo: GridPoint{X: -extent, Y: -extent}, hi: GridPoint{X: extent, Y: extent}}
	return layer{parts: []part{{segs: appendRing(appendRing(nil, all.ring()), hole)}}, cutout: true}
}

func (b box) ring() []GridPoint {
	return []GridPoint{b.lo, {X: b.hi.X, Y: b.lo.Y}, b.hi, {X: b.lo.X, Y: b.hi.Y}}
}
