package wasmapi_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
)

type (
	corner [3]float32
	// 1 つの部品の三角形
	shell [][3]corner

	vertex3MF struct {
		X float32 `xml:"x,attr"`
		Y float32 `xml:"y,attr"`
		Z float32 `xml:"z,attr"`
	}
	triangle3MF struct {
		V1 int `xml:"v1,attr"`
		V2 int `xml:"v2,attr"`
		V3 int `xml:"v3,attr"`
	}
	mesh3MF struct {
		Vertices  []vertex3MF   `xml:"vertices>vertex"`
		Triangles []triangle3MF `xml:"triangles>triangle"`
	}
)

// 塗るマスを # で書いた絵
func dots(rows ...string) string {
	var path strings.Builder
	for y, row := range rows {
		for x, c := range row {
			if c == '#' {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	return path.String()
}

func checkers(size int) string {
	row := strings.Repeat("#.", size)
	rows := make([]string, size)
	for y := range rows {
		rows[y] = row[y%2:][:size]
	}
	return dots(rows...)
}

// 角だけで接する形でも、書き出したファイルでは、どの辺も逆向きの 2 枚の面だけが使う
func TestExportClosed(t *testing.T) {
	t.Parallel()
	const plain, tab = `{}`, `{"tab":true,"widthMm":170,"heightMm":100}`
	tests := []struct {
		name   string
		params string
		path   string
	}{
		{name: "no logo", params: plain},
		{name: "no logo with a tab", params: tab},
		{name: "apart", params: plain, path: dots("#..", "..#")},
		{name: "squares", params: plain, path: dots("#.", ".#")},
		{name: "squares with a tab", params: tab, path: dots("#.", ".#")},
		{name: "smallest plate", params: `{"widthMm":0.1,"heightMm":0.1}`, path: dots("#.", ".#")},
		{name: "largest plate", params: `{"widthMm":1000,"heightMm":1000}`, path: dots("#.", ".#")},
		{name: "holes", params: plain, path: dots("####", "#.##", "##.#", "####")},
		{name: "hole and outer", params: plain, path: "M0 0H9V9H0V5L4 7V3L0 5z"},
		{name: "hole and the corner of the outer", params: plain, path: "M0 0L9 0L9 9L0 9zM0 0L2 5L5 2z"},
		{name: "ring closed at a corner", params: plain, path: dots("###", "#.#", "##.")},
		{name: "slanted", params: plain, path: "M0 0L3 1L1 3zM0 0L-3 -2L-1 -3z"},
		{name: "corner on a side", params: plain, path: "M0 0H9V3H0zM4 3L6 8L2 7z"},
		{name: "corner on a slanted side", params: plain, path: "M0 0L9 3L0 3zM3 1L8 -5L2 -4z"},
		{name: "three at a point", params: plain, path: "M0 0L5 -1L5 1zM0 0L-1 5L-3 4zM0 0L-4 -3L-2 -5z"},
		{name: "thin at a point", params: plain, path: "M0 0L90 0L90 .1zM0 0L90 .2L90 .3zM0 0L-9 0L-9 9z"},
		{name: "speck", params: plain, path: "M0 0H9V9H0zM9 9h.0001v.0001z"},
		{name: "checkers", params: plain, path: checkers(8)},
		{name: "checkers with a tab and text", params: `{"tab":true,"widthMm":170,"text":"Go"}`, path: checkers(13)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			logo := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><path fill-rule="evenodd" d="` + tt.path + `"/></svg>`)
			c := core(t, gobold.TTF)
			for _, format := range []struct {
				name string
				read func(*testing.T, []byte) []shell
			}{{name: "stl", read: readSTL}, {name: "3mf", read: read3MF}, {name: "stand", read: readSTL}} {
				data, err := c.Export(format.name, tt.params, logo)
				if err != nil {
					t.Fatal(err)
				}
				for i, s := range format.read(t, data) {
					if len(s) == 0 {
						t.Errorf("%s: part %d is empty", format.name, i)
					}
					checkPaired(t, s)
				}
				if t.Failed() {
					t.Fatalf("%s is not closed", format.name)
				}
			}
		})
	}
}

func checkPaired(t *testing.T, s shell) {
	t.Helper()
	edges := map[[2]corner]int{}
	for _, tri := range s {
		for i, from := range tri {
			edges[[2]corner{from, tri[(i+1)%3]}]++
		}
	}
	for e, n := range edges {
		if back := edges[[2]corner{e[1], e[0]}]; n != 1 || back != 1 {
			t.Errorf("edge %v appears %d times, reverse %d times", e, n, back)
		}
	}
}

// 部品の区切りは残らないので、全体を 1 つとして返す
func readSTL(t *testing.T, data []byte) []shell {
	t.Helper()
	facets := make([]struct {
		Normal  corner
		Corners [3]corner
		Unused  uint16
	}, binary.LittleEndian.Uint32(data[80:]))
	if err := binary.Read(bytes.NewReader(data[84:]), binary.LittleEndian, facets); err != nil {
		t.Fatal(err)
	}
	out := make(shell, len(facets))
	for i, f := range facets {
		out[i] = f.Corners
	}
	return []shell{out}
}

func read3MF(t *testing.T, data []byte) []shell {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := r.Open("3D/3dmodel.model")
	if err != nil {
		t.Fatal(err)
	}
	var model struct {
		Meshes []mesh3MF `xml:"resources>object>mesh"`
	}
	if err := xml.NewDecoder(f).Decode(&model); err != nil {
		t.Fatal(err)
	}
	out := make([]shell, len(model.Meshes))
	for i, m := range model.Meshes {
		at := func(v int) corner { return corner{m.Vertices[v].X, m.Vertices[v].Y, m.Vertices[v].Z} }
		for _, tri := range m.Triangles {
			out[i] = append(out[i], [3]corner{at(tri.V1), at(tri.V2), at(tri.V3)})
		}
	}
	return out
}
