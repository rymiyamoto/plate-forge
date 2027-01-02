// Bambu Studio 向けの 3MF の書き出し
package threemf

import (
	"strconv"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
)

const xmlHead = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

const contentTypes = xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/>
<Default Extension="config" ContentType="text/xml"/>
</Types>`

const relationships = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Target="/3D/3dmodel.model" Id="rel0" ` +
	`Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/>
</Relationships>`

// アプリの名前やバージョンのメタデータは付けない（Bambu Studio が、古いバージョンで作ったファイルという誤った通知を出す）
const modelHead = xmlHead + `<model unit="millimeter" xml:lang="en-US" ` +
	`xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02" ` +
	`xmlns:BambuStudio="http://schemas.bambulab.com/package/2021"><resources>`

// 部品をパーツとして 1 つのオブジェクトにまとめ、パーツごとにフィラメントを指定する。
// 部品の名前は plate の定数なので、XML のエスケープはしない
func Write(parts []plate.Part) []byte {
	return archive([]file{
		{name: "[Content_Types].xml", data: []byte(contentTypes)},
		{name: "_rels/.rels", data: []byte(relationships)},
		{name: "3D/3dmodel.model", data: model(parts)},
		{name: "Metadata/model_settings.config", data: settings(parts)},
	})
}

const closeEmpty = `"/>`

type writer struct{ buf []byte }

func (w *writer) text(s string) { w.buf = append(w.buf, s...) }

func (w *writer) int(v int) { w.text(strconv.Itoa(v)) }

// 読み戻すと同じ float32 になる、いちばん短い書き方
func (w *writer) float(v float32) {
	const bits = 32
	w.buf = strconv.AppendFloat(w.buf, float64(v), 'f', -1, bits)
}

// 部品の番号は 1 から順で、まとめるオブジェクトはその次
func model(parts []plate.Part) []byte {
	var w writer
	w.text(modelHead)
	// ベッドの中央に置く。はみ出す大きさなら、座標が負にならない所まで寄せる
	const center = params.BedSizeMM / 2
	x, y := float32(center), float32(center)
	for i, p := range parts {
		vertices, numbers := index(p.Positions)
		w.text(`<object id="`)
		w.int(i + 1)
		w.text(`" type="model">`)
		w.mesh(vertices, numbers)
		w.text(`</object>`)
		for _, v := range vertices {
			x, y = max(x, -v[0]), max(y, -v[1])
		}
	}
	whole := len(parts) + 1
	w.text(`<object id="`)
	w.int(whole)
	w.text(`" type="model"><components>`)
	for i := range parts {
		w.text(`<component objectid="`)
		w.int(i + 1)
		w.text(closeEmpty)
	}
	w.text(`</components></object></resources><build><item objectid="`)
	w.int(whole)
	w.text(`" transform="1 0 0 0 1 0 0 0 1 `)
	w.float(x)
	w.text(" ")
	w.float(y)
	w.text(` 0" printable="1"/></build></model>`)
	return w.buf
}

func (w *writer) mesh(vertices []vertex, numbers []int) {
	w.text(`<mesh><vertices>`)
	for _, v := range vertices {
		for i, before := range [len(v)]string{`<vertex x="`, `" y="`, `" z="`} {
			w.text(before)
			w.float(v[i])
		}
		w.text(closeEmpty)
	}
	w.text(`</vertices><triangles>`)
	const corners = 3
	for t := 0; t < len(numbers); t += corners {
		for i, before := range [corners]string{`<triangle v1="`, `" v2="`, `" v3="`} {
			w.text(before)
			w.int(numbers[t+i])
		}
		w.text(closeEmpty)
	}
	w.text(`</triangles></mesh>`)
}

func settings(parts []plate.Part) []byte {
	var w writer
	w.text(xmlHead + "<config>\n  <object id=\"")
	w.int(len(parts) + 1)
	w.text(`">
    <metadata key="name" value="plate"/>
    <metadata key="extruder" value="1"/>
`)
	for i, p := range parts {
		w.text(`    <part id="`)
		w.int(i + 1)
		w.text(`" subtype="normal_part">
      <metadata key="name" value="`)
		w.text(p.Name)
		w.text(`"/>
      <metadata key="extruder" value="`)
		w.int(p.Filament)
		w.text(`"/>
    </part>
`)
	}
	w.text("  </object>\n</config>")
	return w.buf
}
