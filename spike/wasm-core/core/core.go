// Package core: spike of plate generation with light deps
// (go-clipper2 for boolean/offset, x/image/font/sfnt for glyph outlines, earcut).
package core

import (
	"bytes"
	"encoding/binary"
	"math"

	clip "github.com/bolom009/go-clipper2"
	"github.com/rclancey/go-earcut"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

type Params struct {
	SVGPath   string
	Text      string
	Font      []byte
	TextMM    float64 // em size in mm
	PlateW    float64
	PlateH    float64
	BaseZ     float64
	RaiseZ    float64
	OutlineMM float64
}

type Tri [3][3]float32

const prec = 3 // 0.001mm grid inside clipper

func Generate(p Params) ([]byte, int, error) {
	base := clip.PathsD{roundedRect(p.PlateW, p.PlateH, 4)}

	var raised clip.PathsD
	if p.SVGPath != "" {
		logo := translate(ParsePathData(p.SVGPath, 0.02), 10, p.PlateH-50)
		logo = clip.UnionPathsD(logo, clip.EvenOdd, prec) // SVG even-odd → normalized
		raised = logo
		if p.OutlineMM > 0 {
			outer := clip.InflatePathsD(logo, p.OutlineMM, clip.Round, clip.Polygon, clip.WithPrecision(prec))
			ring := clip.DifferenceWithClipPathsD(outer, clip.InflatePathsD(logo, p.OutlineMM/2, clip.Round, clip.Polygon, clip.WithPrecision(prec)), clip.NonZero, prec)
			raised = clip.UnionWithClipPathsD(raised, ring, clip.NonZero, prec)
		}
	}
	if len(p.Font) > 0 && p.Text != "" {
		tp, err := TextPaths(p.Font, p.Text, p.TextMM, 0.02)
		if err != nil {
			return nil, 0, err
		}
		tp = clip.UnionPathsD(translate(tp, 10, 10), clip.NonZero, prec)
		raised = clip.UnionWithClipPathsD(raised, tp, clip.NonZero, prec)
	}
	raised = clip.IntersectWithClipPathsD(raised, base, clip.NonZero, prec)

	baseT := appendExtrude(nil, base, 0, p.BaseZ)
	raisedT := appendExtrude(nil, raised, p.BaseZ, p.BaseZ+p.RaiseZ)
	LastBase, LastRaised = baseT, raisedT
	tris := append(append([]Tri{}, baseT...), raisedT...)
	return writeSTL(tris), len(tris), nil
}

// LastBase/LastRaised: spike-only hook to get per-part meshes.
var LastBase, LastRaised []Tri

func translate(ps clip.PathsD, dx, dy float64) clip.PathsD {
	for _, path := range ps {
		for i := range path {
			path[i].X += dx
			path[i].Y += dy
		}
	}
	return ps
}

func roundedRect(w, h, r float64) clip.PathD {
	var out clip.PathD
	corner := func(cx, cy, a0 float64) {
		for i := 0; i <= 8; i++ {
			a := a0 + float64(i)*math.Pi/16
			out = append(out, clip.PointD{X: cx + r*math.Cos(a), Y: cy + r*math.Sin(a)})
		}
	}
	corner(w-r, r, -math.Pi/2)
	corner(w-r, h-r, 0)
	corner(r, h-r, math.Pi/2)
	corner(r, r, math.Pi)
	return out
}

// TextPaths converts a string to flattened outlines (mm, y-up). No shaping; kerning only.
func TextPaths(fontBytes []byte, s string, emMM, tol float64) (clip.PathsD, error) {
	f, err := sfnt.Parse(fontBytes)
	if err != nil {
		return nil, err
	}
	var buf sfnt.Buffer
	ppem := fixed.Int26_6(f.UnitsPerEm()) << 6 // work in font units
	scale := emMM / float64(f.UnitsPerEm())
	var out clip.PathsD
	x := 0.0
	var prev sfnt.GlyphIndex
	for i, r := range s {
		gi, err := f.GlyphIndex(&buf, r)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			if k, err := f.Kern(&buf, prev, gi, ppem, 0); err == nil {
				x += float64(k) / 64
			}
		}
		segs, err := f.LoadGlyph(&buf, gi, ppem, nil)
		if err != nil {
			return nil, err
		}
		fb := newFlattener(tol / scale)
		pt := func(p fixed.Point26_6) [2]float64 { return [2]float64{x + float64(p.X)/64, -float64(p.Y) / 64} }
		for _, sg := range segs {
			switch sg.Op {
			case sfnt.SegmentOpMoveTo:
				fb.moveTo(pt(sg.Args[0]))
			case sfnt.SegmentOpLineTo:
				fb.lineTo(pt(sg.Args[0]))
			case sfnt.SegmentOpQuadTo:
				fb.quadTo(pt(sg.Args[0]), pt(sg.Args[1]))
			case sfnt.SegmentOpCubeTo:
				fb.cubeTo(pt(sg.Args[0]), pt(sg.Args[1]), pt(sg.Args[2]))
			}
		}
		for _, path := range fb.done() {
			for j := range path {
				path[j].X *= scale
				path[j].Y *= scale
			}
			out = append(out, path)
		}
		adv, err := f.GlyphAdvance(&buf, gi, ppem, 0)
		if err == nil {
			x += float64(adv) / 64
		}
		prev = gi
	}
	return out, nil
}

type flattener struct {
	tol   float64
	cur   clip.PathD
	paths clip.PathsD
	last  [2]float64
}

func newFlattener(tol float64) *flattener { return &flattener{tol: tol} }
func (f *flattener) moveTo(p [2]float64) {
	f.close()
	f.cur = clip.PathD{{X: p[0], Y: p[1]}}
	f.last = p
}
func (f *flattener) lineTo(p [2]float64) {
	f.cur = append(f.cur, clip.PointD{X: p[0], Y: p[1]})
	f.last = p
}
func (f *flattener) quadTo(c, p [2]float64) {
	a := f.last
	n := steps(math.Hypot(c[0]-a[0], c[1]-a[1])+math.Hypot(p[0]-c[0], p[1]-c[1]), f.tol)
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		f.lineTo([2]float64{u*u*a[0] + 2*u*t*c[0] + t*t*p[0], u*u*a[1] + 2*u*t*c[1] + t*t*p[1]})
	}
}
func (f *flattener) cubeTo(c1, c2, p [2]float64) {
	a := f.last
	n := steps(math.Hypot(c1[0]-a[0], c1[1]-a[1])+math.Hypot(c2[0]-c1[0], c2[1]-c1[1])+math.Hypot(p[0]-c2[0], p[1]-c2[1]), f.tol)
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		f.lineTo([2]float64{
			u*u*u*a[0] + 3*u*u*t*c1[0] + 3*u*t*t*c2[0] + t*t*t*p[0],
			u*u*u*a[1] + 3*u*u*t*c1[1] + 3*u*t*t*c2[1] + t*t*t*p[1]})
	}
}
func (f *flattener) close() {
	if len(f.cur) >= 3 {
		f.paths = append(f.paths, f.cur)
	}
	f.cur = nil
}
func (f *flattener) done() clip.PathsD { f.close(); return f.paths }

func steps(length, tol float64) int {
	n := int(math.Ceil(math.Sqrt(length / tol)))
	if n < 2 {
		n = 2
	}
	if n > 64 {
		n = 64
	}
	return n
}

func appendExtrude(tris []Tri, paths clip.PathsD, z0, z1 float64) []Tri {
	v := func(p clip.PointD, z float64) [3]float32 { return [3]float32{float32(p.X), float32(p.Y), float32(z)} }
	for _, poly := range groupPolygons(paths) {
		var flat []float64
		var holeIdx []int
		var pts []clip.PointD
		for ri, ring := range poly {
			if ri > 0 {
				holeIdx = append(holeIdx, len(pts))
			}
			for _, p := range ring {
				flat = append(flat, p.X, p.Y)
				pts = append(pts, p)
			}
			for i := range ring {
				a, b := ring[i], ring[(i+1)%len(ring)]
				tris = append(tris, Tri{v(a, z0), v(b, z0), v(b, z1)}, Tri{v(a, z0), v(b, z1), v(a, z1)})
			}
		}
		idx, err := earcut.Earcut(flat, holeIdx, 2)
		if err != nil {
			continue
		}
		for i := 0; i+2 < len(idx); i += 3 {
			a, b, c := pts[idx[i]], pts[idx[i+1]], pts[idx[i+2]]
			tris = append(tris, Tri{v(a, z1), v(b, z1), v(c, z1)}, Tri{v(a, z0), v(c, z0), v(b, z0)})
		}
	}
	return tris
}

// groupPolygons: clipper output has outers CCW(positive) and holes CW.
func groupPolygons(paths clip.PathsD) [][]clip.PathD {
	var outers, holes []clip.PathD
	for _, p := range paths {
		if clip.IsPositiveD(p) {
			outers = append(outers, p)
		} else {
			holes = append(holes, p)
		}
	}
	polys := make([][]clip.PathD, len(outers))
	for i, o := range outers {
		polys[i] = []clip.PathD{o}
	}
	for _, h := range holes {
		best, bestA := -1, math.Inf(1)
		for i, o := range outers {
			if a := math.Abs(clip.AreaD(o)); inside(h[0], o) && a < bestA {
				best, bestA = i, a
			}
		}
		if best >= 0 {
			polys[best] = append(polys[best], h)
		}
	}
	return polys
}

func inside(pt clip.PointD, r clip.PathD) bool {
	in := false
	for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
		if (r[i].Y > pt.Y) != (r[j].Y > pt.Y) &&
			pt.X < (r[j].X-r[i].X)*(pt.Y-r[i].Y)/(r[j].Y-r[i].Y)+r[i].X {
			in = !in
		}
	}
	return in
}

func writeSTL(tris []Tri) []byte {
	var buf bytes.Buffer
	buf.Grow(84 + 50*len(tris))
	buf.Write(make([]byte, 80))
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(tris)))
	buf.Write(n[:])
	rec := make([]byte, 50)
	for _, t := range tris {
		for k := 0; k < 3; k++ {
			for j := 0; j < 3; j++ {
				binary.LittleEndian.PutUint32(rec[12+k*12+j*4:], math.Float32bits(t[k][j]))
			}
		}
		buf.Write(rec)
	}
	return buf.Bytes()
}
