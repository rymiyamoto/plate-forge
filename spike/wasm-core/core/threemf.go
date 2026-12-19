package core

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
)

// Mesh is an indexed triangle mesh.
type Mesh struct {
	V [][3]float32
	T [][3]int
}

func Index(tris []Tri) Mesh {
	var m Mesh
	seen := map[[3]float32]int{}
	for _, t := range tris {
		var f [3]int
		for k, v := range t {
			i, ok := seen[v]
			if !ok {
				i = len(m.V)
				seen[v] = i
				m.V = append(m.V, v)
			}
			f[k] = i
		}
		m.T = append(m.T, f)
	}
	return m
}

func meshXML(b *strings.Builder, m Mesh, attrs string) {
	b.WriteString("<mesh><vertices>")
	for _, v := range m.V {
		fmt.Fprintf(b, `<vertex x="%g" y="%g" z="%g"/>`, v[0], v[1], v[2])
	}
	b.WriteString("</vertices><triangles>")
	for _, t := range m.T {
		fmt.Fprintf(b, `<triangle v1="%d" v2="%d" v3="%d"%s/>`, t[0], t[1], t[2], attrs)
	}
	b.WriteString("</triangles></mesh>")
}

const contentTypes = `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/>
<Default Extension="config" ContentType="text/xml"/>
</Types>`

const rels = `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Target="/3D/3dmodel.model" Id="rel0" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/>
</Relationships>`

// Write3MFBambu: one object made of two parts; filament slot per part in Metadata/model_settings.config.
func Write3MFBambu(base, raised Mesh, cx, cy float64, appMeta bool) []byte {
	var m strings.Builder
	m.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<model unit="millimeter" xml:lang="en-US" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02" xmlns:BambuStudio="http://schemas.bambulab.com/package/2021">`)
	if appMeta {
		m.WriteString(`<metadata name="Application">BambuStudio-02.04.00.70</metadata><metadata name="BambuStudio:3mfVersion">1</metadata>`)
	}
	m.WriteString(`<resources>`)
	m.WriteString(`<object id="1" type="model">`)
	meshXML(&m, base, "")
	m.WriteString(`</object><object id="2" type="model">`)
	meshXML(&m, raised, "")
	m.WriteString(`</object><object id="3" type="model"><components><component objectid="1"/><component objectid="2"/></components></object>`)
	fmt.Fprintf(&m, `</resources><build><item objectid="3" transform="1 0 0 0 1 0 0 0 1 %g %g 0" printable="1"/></build></model>`, cx, cy)

	settings := `<?xml version="1.0" encoding="UTF-8"?>
<config>
  <object id="3">
    <metadata key="name" value="plate"/>
    <metadata key="extruder" value="1"/>
    <part id="1" subtype="normal_part">
      <metadata key="name" value="base"/>
      <metadata key="extruder" value="1"/>
    </part>
    <part id="2" subtype="normal_part">
      <metadata key="name" value="raised"/>
      <metadata key="extruder" value="2"/>
    </part>
  </object>
</config>`
	return zipFiles(map[string]string{
		"[Content_Types].xml":            contentTypes,
		"_rels/.rels":                    rels,
		"3D/3dmodel.model":               m.String(),
		"Metadata/model_settings.config": settings,
	})
}

// Write3MFStandard: spec-only colors via <basematerials> (two separate objects).
func Write3MFStandard(base, raised Mesh, cx, cy float64) []byte {
	var m strings.Builder
	m.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<model unit="millimeter" xml:lang="en-US" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"><resources>
<basematerials id="1"><base name="Base" displaycolor="#FFFFFFFF"/><base name="Raised" displaycolor="#D32F2FFF"/></basematerials>`)
	m.WriteString(`<object id="2" type="model" pid="1" pindex="0">`)
	meshXML(&m, base, "")
	m.WriteString(`</object><object id="3" type="model" pid="1" pindex="1">`)
	meshXML(&m, raised, "")
	m.WriteString(`</object><object id="4" type="model"><components><component objectid="2"/><component objectid="3"/></components></object>`)
	fmt.Fprintf(&m, `</resources><build><item objectid="4" transform="1 0 0 0 1 0 0 0 1 %g %g 0"/></build></model>`, cx, cy)
	return zipFiles(map[string]string{
		"[Content_Types].xml": contentTypes,
		"_rels/.rels":         rels,
		"3D/3dmodel.model":    m.String(),
	})
}

func zipFiles(files map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "3D/3dmodel.model", "Metadata/model_settings.config"} {
		s, ok := files[name]
		if !ok {
			continue
		}
		w, _ := zw.Create(name)
		w.Write([]byte(s))
	}
	zw.Close()
	return buf.Bytes()
}
