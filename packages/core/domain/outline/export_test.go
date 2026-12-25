package outline

func OverlayRings(rings [][]GridPoint, rule FillRule) (Region, error) {
	var segs []segment
	for _, r := range rings {
		segs = appendRing(segs, r)
	}
	return overlay(segs, rule.label)
}

func RoundScaled(v, num, den int64) int64 { return scaleRound(v, num, den) }

func Trim(r Region) Region { return r.trim() }

func Separate(r Region) (Region, error) { return r.separate() }

func SeparateWithin(r Region, rounds int) (Region, error) { return r.separateWithin(rounds) }

func PullCorner(prev, at, next GridPoint) (GridPoint, bool) { return pull(prev, at, next) }
