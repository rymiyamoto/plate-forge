package threemf_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"hash/crc32"
	"io"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/threemf"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

type vertex struct {
	X float32 `xml:"x,attr"`
	Y float32 `xml:"y,attr"`
	Z float32 `xml:"z,attr"`
}

type triangle struct {
	V1 int `xml:"v1,attr"`
	V2 int `xml:"v2,attr"`
	V3 int `xml:"v3,attr"`
}

type object struct {
	ID         int         `xml:"id,attr"`
	Type       string      `xml:"type,attr"`
	Vertices   []vertex    `xml:"mesh>vertices>vertex"`
	Triangles  []triangle  `xml:"mesh>triangles>triangle"`
	Components []component `xml:"components>component"`
}

type component struct {
	ObjectID int `xml:"objectid,attr"`
}

type item struct {
	ObjectID  int    `xml:"objectid,attr"`
	Transform string `xml:"transform,attr"`
	Printable string `xml:"printable,attr"`
}

type model struct {
	XMLName  xml.Name   `xml:"model"`
	Unit     string     `xml:"unit,attr"`
	Metadata []metadata `xml:"metadata"`
	Objects  []object   `xml:"resources>object"`
	Items    []item     `xml:"build>item"`
}

type metadata struct {
	Key   string `xml:"key,attr"`
	Value string `xml:"value,attr"`
}

type part struct {
	ID       int        `xml:"id,attr"`
	Subtype  string     `xml:"subtype,attr"`
	Metadata []metadata `xml:"metadata"`
}

type assembly struct {
	ID       int        `xml:"id,attr"`
	Metadata []metadata `xml:"metadata"`
	Parts    []part     `xml:"part"`
}

type settings struct {
	XMLName xml.Name   `xml:"config"`
	Objects []assembly `xml:"object"`
}

const (
	modelPath    = "3D/3dmodel.model"
	settingsPath = "Metadata/model_settings.config"
)

func paths() []string { return []string{"[Content_Types].xml", "_rels/.rels", modelPath, settingsPath} }

func open(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	names := make([]string, 0, len(r.File))
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		// 読み終わりに CRC も確かめられる
		body, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		names = append(names, f.Name)
		files[f.Name] = body
	}
	if !slices.Equal(names, paths()) {
		t.Errorf("files = %q, want %q", names, paths())
	}
	return files
}

func decode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var v T
	if err := xml.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func box(half float64) []float32 { return mesh.Box(-half, -half, 0, half, half, 1) }

func newObject(id int, components ...component) object {
	return object{ID: id, Type: "model", Components: components}
}

func newPart(id int, name, extruder string) part {
	return part{ID: id, Subtype: "normal_part", Metadata: []metadata{{"name", name}, {"extruder", extruder}}}
}

func TestWrite(t *testing.T) {
	t.Parallel()
	one := plate.Part{Name: "one", Filament: 1, Positions: box(1)}
	two := plate.Part{Name: "two", Filament: 2, Positions: box(2)}
	far := plate.Part{Name: "far", Filament: 12, Positions: box(3)}
	tests := []struct {
		name         string
		parts        []plate.Part
		wantObjects  []object
		wantAssembly int
		wantParts    []part
	}{
		{
			name: "one part", parts: []plate.Part{one},
			wantObjects:  []object{newObject(1), newObject(2, component{1})},
			wantAssembly: 2,
			wantParts:    []part{newPart(1, "one", "1")},
		},
		{
			name: "two parts", parts: []plate.Part{one, two},
			wantObjects:  []object{newObject(1), newObject(2), newObject(3, component{1}, component{2})},
			wantAssembly: 3,
			wantParts: []part{
				newPart(1, "one", "1"),
				newPart(2, "two", "2"),
			},
		},
		// extruder は並びの番号でなく、部品のフィラメント
		{
			name: "filament apart from the order", parts: []plate.Part{far, one},
			wantObjects:  []object{newObject(1), newObject(2), newObject(3, component{1}, component{2})},
			wantAssembly: 3,
			wantParts: []part{
				newPart(1, "far", "12"),
				newPart(2, "one", "1"),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := threemf.Write(tt.parts)
			if !bytes.Equal(data, threemf.Write(tt.parts)) {
				t.Error("the same parts gave different bytes")
			}
			files := open(t, data)
			m := decode[model](t, files[modelPath])
			checkMeshes(t, m.Objects, tt.parts)
			wantModel := model{
				XMLName: xml.Name{Space: "http://schemas.microsoft.com/3dmanufacturing/core/2015/02", Local: "model"},
				Unit:    "millimeter",
				Objects: tt.wantObjects,
				Items:   []item{{ObjectID: tt.wantAssembly, Transform: "1 0 0 0 1 0 0 0 1 90 90 0", Printable: "1"}},
			}
			if !reflect.DeepEqual(m, wantModel) {
				t.Errorf("model = %+v, want %+v", m, wantModel)
			}
			wantSettings := settings{XMLName: xml.Name{Local: "config"}, Objects: []assembly{{
				ID: tt.wantAssembly, Metadata: []metadata{{"name", "plate"}, {"extruder", "1"}}, Parts: tt.wantParts,
			}}}
			if got := decode[settings](t, files[settingsPath]); !reflect.DeepEqual(got, wantSettings) {
				t.Errorf("settings = %+v, want %+v", got, wantSettings)
			}
		})
	}
}

// 形を部品と比べて、残りをまとめて比べられるよう objects から消す
func checkMeshes(t *testing.T, objects []object, parts []plate.Part) {
	t.Helper()
	if len(objects) < len(parts) {
		t.Fatalf("got %d objects, want at least %d", len(objects), len(parts))
	}
	for i, p := range parts {
		if got := expand(t, objects[i]); !slices.Equal(got, p.Positions) {
			t.Errorf("object %d = %v, want %v", i, got, p.Positions)
		}
		if len(objects[i].Vertices) != 8 {
			t.Errorf("object %d has %d vertices, want 8", i, len(objects[i].Vertices))
		}
		objects[i].Vertices, objects[i].Triangles = nil, nil
	}
}

// 番号をたどって、もとの三角形の並びに戻す
func expand(t *testing.T, o object) []float32 {
	t.Helper()
	var out []float32
	for i, tri := range o.Triangles {
		for _, n := range []int{tri.V1, tri.V2, tri.V3} {
			if n < 0 || n >= len(o.Vertices) {
				t.Fatalf("triangle %d points to vertex %d of %d", i, n, len(o.Vertices))
			}
			out = append(out, o.Vertices[n].X, o.Vertices[n].Y, o.Vertices[n].Z)
		}
	}
	return out
}

func TestWriteTransform(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		width, height float64
		tab           bool
		want          string
	}{
		{name: "small", width: 100, height: 100, want: "90 90"},
		{name: "default", width: 160, height: 160, want: "90 90"},
		{name: "wide", width: 170, height: 100, want: "90 90"},
		{name: "smallest", width: 0.1, height: 0.1, want: "90 90"},
		{name: "just below the bed", width: 179.9, height: 100, want: "90 90"},
		{name: "bed", width: 180, height: 180, want: "90 90"},
		{name: "wider than the bed", width: 180.1, height: 100, want: "90.05 90"},
		{name: "taller than the bed", width: 100, height: 200.5, want: "90 100.25"},
		{name: "largest", width: 1000, height: 1000, want: "500 500"},
		{name: "tab", width: 170, height: 100, tab: true, want: "90 90"},
		{name: "default with a tab", width: 160, height: 160, tab: true, want: "90 90"},
		{name: "tab reaching the bed edge", width: 170, height: 160, tab: true, want: "90 90"},
		{name: "tab beyond the bed edge", width: 170, height: 170, tab: true, want: "90 95"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.WidthMM, p.HeightMM, p.Tab = tt.width, tt.height, tt.tab
			res, err := generate.Plate(p, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			m := decode[model](t, open(t, threemf.Write(res.Parts))[modelPath])
			if got, want := m.Items[0].Transform, "1 0 0 0 1 0 0 0 1 "+tt.want+" 0"; got != want {
				t.Errorf("transform = %q, want %q", got, want)
			}
		})
	}
}

func TestWritePlate(t *testing.T) {
	t.Parallel()
	const n = 200
	circle := make(outline.Ring, n)
	for i := range circle {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / n)
		circle[i] = outline.Point{X: 5 + 3*cos, Y: 5 + 3*sin}
	}
	square := outline.Ring{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 10, Y: 10}, {X: 0, Y: 10}}
	logo := generate.Logo{Fills: []outline.Fill{{Rings: []outline.Ring{square, circle}, Rule: outline.EvenOdd}}}
	res, err := generate.Plate(params.Default(), &logo, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := decode[model](t, open(t, threemf.Write(res.Parts))[modelPath])
	if len(m.Objects) != 3 {
		t.Fatalf("got %d objects, want 3", len(m.Objects))
	}
	for i, want := range []int{8, 2 * (n + 4)} {
		o := m.Objects[i]
		if len(o.Vertices) != want {
			t.Errorf("object %d has %d vertices, want %d", i, len(o.Vertices), want)
		}
		if got := expand(t, o); !slices.Equal(got, res.Parts[i].Positions) {
			t.Errorf("object %d differs from the part", i)
		}
		checkClosed(t, o)
	}
}

// どの辺も、頂点の番号で見て、逆向きの辺と 1 本ずつ組になり、どの三角形にも面積がある
func checkClosed(t *testing.T, o object) {
	t.Helper()
	edges := map[[2]int]int{}
	for _, tri := range o.Triangles {
		for _, e := range [][2]int{{tri.V1, tri.V2}, {tri.V2, tri.V3}, {tri.V3, tri.V1}} {
			edges[e]++
		}
		if cross(o.Vertices[tri.V1], o.Vertices[tri.V2], o.Vertices[tri.V3]) == [3]float64{} {
			t.Errorf("object %d has a triangle %+v without area", o.ID, tri)
		}
	}
	for e, count := range edges {
		if back := edges[[2]int{e[1], e[0]}]; count != 1 || back != 1 {
			t.Errorf("object %d edge %v appears %d times, reverse %d times", o.ID, e, count, back)
		}
	}
}

// 三角形の 2 辺の外積。同じ点が重なっても、3 点が一直線に並んでも 0 になる
func cross(a, b, c vertex) [3]float64 {
	ux, uy, uz := float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y), float64(b.Z)-float64(a.Z)
	vx, vy, vz := float64(c.X)-float64(a.X), float64(c.Y)-float64(a.Y), float64(c.Z)-float64(a.Z)
	return [3]float64{uy*vz - uz*vy, uz*vx - ux*vz, ux*vy - uy*vx}
}

// 読み手によって見る場所が違うので、ローカルヘッダーとセントラルディレクトリの両方を仕様（APPNOTE.TXT）と比べる
func TestWriteZipHeaders(t *testing.T) {
	t.Parallel()
	type common struct {
		Version, Flags, Method, Time, Date uint16
		CRC, Compressed, Size              uint32
		Name, Extra                        uint16
	}
	data := threemf.Write([]plate.Part{{Name: "one", Filament: 1, Positions: box(1)}})
	files := open(t, data)
	var want, central bytes.Buffer
	put := func(w io.Writer, v any) {
		if err := binary.Write(w, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []struct {
		name   string
		length uint16
	}{
		{name: "[Content_Types].xml", length: 19},
		{name: "_rels/.rels", length: 11},
		{name: modelPath, length: 16},
		{name: settingsPath, length: 30},
	} {
		body := files[f.name]
		size := uint32Of(len(body))
		c := common{
			Version: 10, Date: 0x21, CRC: crc32.ChecksumIEEE(body), Compressed: size, Size: size, Name: f.length,
		}
		put(&central, []byte("PK\x01\x02"))
		put(&central, uint16(10))
		put(&central, c)
		put(&central, [10]byte{})
		put(&central, uint32Of(want.Len()))
		put(&central, []byte(f.name))
		put(&want, []byte("PK\x03\x04"))
		put(&want, c)
		put(&want, []byte(f.name))
		put(&want, body)
	}
	start := uint32Of(want.Len())
	put(&want, central.Bytes())
	put(&want, []byte("PK\x05\x06"))
	put(&want, [4]uint16{0, 0, 4, 4})
	put(&want, [2]uint32{uint32Of(central.Len()), start})
	put(&want, uint16(0))
	if !bytes.Equal(data, want.Bytes()) {
		t.Errorf("zip = %q, want %q", data, want.Bytes())
	}

	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.File {
		if day := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC); !f.Modified.Equal(day) {
			t.Errorf("%s was modified at %v, want %v", f.Name, f.Modified, day)
		}
	}
}

func uint32Of(n int) uint32 {
	return uint32(n) //nolint:gosec // 比べる zip は数 KB しかない
}

type contentType struct {
	Extension   string `xml:"Extension,attr"`
	ContentType string `xml:"ContentType,attr"`
}

type relationship struct {
	Target string `xml:"Target,attr"`
	Type   string `xml:"Type,attr"`
}

func TestWritePackage(t *testing.T) {
	t.Parallel()
	files := open(t, threemf.Write([]plate.Part{{Name: "one", Filament: 1, Positions: box(1)}}))
	types := decode[struct {
		XMLName  xml.Name      `xml:"http://schemas.openxmlformats.org/package/2006/content-types Types"`
		Defaults []contentType `xml:"Default"`
	}](t, files["[Content_Types].xml"])
	got := map[string]string{}
	for _, d := range types.Defaults {
		got[d.Extension] = d.ContentType
	}
	for extension, want := range map[string]string{
		"rels":   "application/vnd.openxmlformats-package.relationships+xml",
		"model":  "application/vnd.ms-package.3dmanufacturing-3dmodel+xml",
		"config": "text/xml",
	} {
		if got[extension] != want {
			t.Errorf("content type of %s = %q, want %q", extension, got[extension], want)
		}
	}
	rels := decode[struct {
		XMLName xml.Name       `xml:"http://schemas.openxmlformats.org/package/2006/relationships Relationships"`
		Items   []relationship `xml:"Relationship"`
	}](t, files["_rels/.rels"])
	const start = "http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"
	if len(rels.Items) != 1 || rels.Items[0].Target != "/"+modelPath || rels.Items[0].Type != start {
		t.Errorf("relationships = %+v, want %q", rels.Items, "/"+modelPath)
	}
}
