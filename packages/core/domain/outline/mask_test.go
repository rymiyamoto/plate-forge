package outline_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func masked(fills []outline.Fill, rule outline.FillRule, rings ...outline.Ring) []outline.Fill {
	for i := range fills {
		fills[i].Mask = &outline.Area{Rings: rings, Rule: rule}
	}
	return fills
}

func TestPlaceMask(t *testing.T) {
	t.Parallel()
	checkPlaces(t, []placeCase{
		{
			name:  "mask",
			fills: masked(one(outline.NonZero, rect(0, 0, 10, 10)), outline.NonZero, rect(-5, 4, 20, 20)),
			size:  10, area: 60, polygons: 1,
		},
		{
			name: "mask of overlapping rings",
			fills: masked(one(outline.NonZero, rect(0, 0, 10, 10), rect(0, 0, 10, 10)), outline.NonZero,
				reversed(rect(0, 0, 10, 5)), reversed(rect(0, 3, 10, 7))),
			size: 10, area: 70, polygons: 1,
		},
		{
			name: "evenodd mask of a nonzero fill",
			fills: masked(one(outline.NonZero, rect(0, 0, 10, 10), rect(1, 1, 9, 9)), outline.EvenOdd,
				rect(0, 0, 10, 10), rect(2, 2, 8, 8)),
			size: 10, area: 64, polygons: 1, holes: 1,
		},
		{
			name: "nonzero mask of an evenodd fill",
			fills: masked(one(outline.EvenOdd, rect(0, 0, 10, 10), rect(2, 2, 8, 8)), outline.NonZero,
				rect(0, 0, 10, 10), rect(1, 1, 9, 9)),
			size: 10, area: 64, polygons: 1, holes: 1,
		},
		{
			name: "masks do not cut other fills",
			fills: append(masked(one(outline.NonZero, rect(0, 0, 10, 10)), outline.NonZero, rect(0, 0, 2, 10)),
				one(outline.NonZero, rect(5, 0, 10, 10))...),
			size: 10, area: 70, polygons: 2,
		},
		{
			name: "mask away from the fill",
			fills: append(masked(one(outline.NonZero, rect(0, 0, 10, 10)), outline.NonZero, rect(20, 20, 30, 30)),
				one(outline.NonZero, rect(5, 0, 7, 5))...),
			size: 5, area: 10, polygons: 1,
		},
		{
			name: "empty mask",
			fills: append(masked(one(outline.NonZero, rect(0, 0, 10, 10)), outline.NonZero),
				one(outline.NonZero, rect(5, 0, 7, 5))...),
			size: 5, area: 10, polygons: 1,
		},
		{
			name: "masked cutout",
			fills: append(one(outline.NonZero, rect(0, 0, 10, 10)), outline.Fill{
				Rings: []outline.Ring{rect(2, 2, 8, 8)}, Cutout: true,
				Mask: &outline.Area{Rings: []outline.Ring{rect(0, 0, 5, 10)}},
			}),
			size: 10, area: 100 - 18, polygons: 1, holes: 1,
		},
		{
			name:  "mask and clip",
			fills: masked(one(outline.NonZero, rect(0, 0, 10, 10)), outline.NonZero, rect(0, 0, 4, 10)),
			clip:  &outline.Rect{MinX: 2, MaxX: 20, MaxY: 10},
			size:  10, area: 20, polygons: 1,
		},
	})
}
