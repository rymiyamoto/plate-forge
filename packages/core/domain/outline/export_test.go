package outline

func OverlayRings(rings [][]GridPoint, rule FillRule) (Region, error) {
	var segs []segment
	for _, r := range rings {
		segs = appendRing(segs, r)
	}
	return overlay(segs, rule)
}

func RoundScaled(v, num, den int64) int64 { return scaleRound(v, num, den) }
