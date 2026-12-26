package stl_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/stl"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

type vec [3]float32

type facet struct {
	Normal   vec
	Vertices [3]vec
	Unused   uint16
}

func read(t *testing.T, data []byte) []facet {
	t.Helper()
	if len(data) < 84 {
		t.Fatalf("len = %d, want at least 84", len(data))
	}
	n := binary.LittleEndian.Uint32(data[80:])
	if want := 84 + 50*int(n); len(data) != want {
		t.Fatalf("len = %d, want %d for %d facets", len(data), want, n)
	}
	facets := make([]facet, n)
	if err := binary.Read(bytes.NewReader(data[84:]), binary.LittleEndian, facets); err != nil {
		t.Fatal(err)
	}
	return facets
}

func TestWrite(t *testing.T) {
	t.Parallel()
	// xy 平面の上の、表が上の三角形
	up := []float32{0, 0, 1, 2, 0, 1, 0, 3, 1}
	down := []float32{0, 0, 1, 0, 3, 1, 2, 0, 1}
	// 法線は (2, 1, 2) の向き
	slanted := []float32{1, 0, 0, 0, 2, 0, 0, 0, 1}
	flat := []float32{0, 0, 0, 1, 1, 1, 2, 2, 2}
	tests := []struct {
		name  string
		parts []plate.Part
		want  []facet
	}{
		{name: "no parts", want: []facet{}},
		{name: "up", parts: []plate.Part{{Positions: up}}, want: []facet{
			{Normal: vec{0, 0, 1}, Vertices: [3]vec{{0, 0, 1}, {2, 0, 1}, {0, 3, 1}}},
		}},
		{name: "slanted", parts: []plate.Part{{Positions: slanted}}, want: []facet{
			{Normal: vec{2. / 3, 1. / 3, 2. / 3}, Vertices: [3]vec{{1, 0, 0}, {0, 2, 0}, {0, 0, 1}}},
		}},
		{name: "no area", parts: []plate.Part{{Positions: flat}}, want: []facet{
			{Vertices: [3]vec{{0, 0, 0}, {1, 1, 1}, {2, 2, 2}}},
		}},
		{
			name: "two parts", parts: []plate.Part{{Positions: append(up[:9:9], down...)}, {Positions: slanted}},
			want: []facet{
				{Normal: vec{0, 0, 1}, Vertices: [3]vec{{0, 0, 1}, {2, 0, 1}, {0, 3, 1}}},
				{Normal: vec{0, 0, -1}, Vertices: [3]vec{{0, 0, 1}, {0, 3, 1}, {2, 0, 1}}},
				{Normal: vec{2. / 3, 1. / 3, 2. / 3}, Vertices: [3]vec{{1, 0, 0}, {0, 2, 0}, {0, 0, 1}}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := stl.Write(tt.parts)
			if want := append([]byte("plate-forge"), make([]byte, 69)...); !bytes.Equal(data[:80], want) {
				t.Errorf("header = %q, want %q", data[:80], want)
			}
			got := read(t, data)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d facets, want %d", len(got), len(tt.want))
			}
			for i, f := range got {
				if f != tt.want[i] {
					t.Errorf("facet %d = %v, want %v", i, f, tt.want[i])
				}
			}
		})
	}
}

// 穴のあるロゴでも、読み戻した形が閉じていて、法線が三角形の向きに合う
func TestWritePlate(t *testing.T) {
	t.Parallel()
	ring := func(lo, hi float64) outline.Ring {
		return outline.Ring{{X: lo, Y: lo}, {X: hi, Y: lo}, {X: hi, Y: hi}, {X: lo, Y: hi}}
	}
	logo := generate.Logo{Fills: []outline.Fill{
		{Rings: []outline.Ring{ring(0, 10), ring(1, 4), ring(5, 9)}, Rule: outline.EvenOdd},
	}}
	p := params.Default()
	p.WidthMM, p.HeightMM = 100, 100
	res, err := generate.Plate(p, &logo, nil)
	if err != nil {
		t.Fatal(err)
	}
	facets := read(t, stl.Write(res.Parts))
	if want := (len(res.Parts[0].Positions) + len(res.Parts[1].Positions)) / 9; len(facets) != want || want <= 24 {
		t.Fatalf("got %d facets, want %d", len(facets), want)
	}
	checkClosed(t, facets)
	var volume float64
	for i, f := range facets {
		a, b, c := f.Vertices[0], f.Vertices[1], f.Vertices[2]
		// どの面も軸に垂直なので、法線の成分は 1 つだけが ±1 になる
		k := slices.IndexFunc(f.Normal[:], func(n float32) bool { return n*n == 1 })
		if k < 0 || a[k] != b[k] || b[k] != c[k] {
			t.Fatalf("facet %d %v has normal %v", i, f.Vertices, f.Normal)
		}
		volume += float64(f.Normal[k]) * float64(a[k]) * area(a, b, c) / 3
	}
	// 1 目盛り 8 mm
	if want := 100*100*2.6 + (100-9-16)*64*1.6; math.Abs(volume-want) > 0.01 {
		t.Errorf("volume = %g, want %g", volume, want)
	}
}

func checkClosed(t *testing.T, facets []facet) {
	t.Helper()
	edges := map[[2]vec]int{}
	for _, f := range facets {
		for i, from := range f.Vertices {
			to := f.Vertices[(i+1)%3]
			edges[[2]vec{from, to}]++
			edges[[2]vec{to, from}]--
		}
	}
	for e, n := range edges {
		if n != 0 {
			t.Errorf("edge %v is open (%d)", e, n)
		}
	}
}

func area(a, b, c vec) float64 {
	cross := func(i, j int) float64 {
		return float64(b[i]-a[i])*float64(c[j]-a[j]) - float64(b[j]-a[j])*float64(c[i]-a[i])
	}
	return math.Hypot(math.Hypot(cross(0, 1), cross(1, 2)), cross(2, 0)) / 2
}
