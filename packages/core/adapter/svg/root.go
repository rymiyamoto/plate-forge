package svg

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

const svgNamespace = "http://www.w3.org/2000/svg" //nolint:revive // 取りに行く URL ではなく、仕様で決まった名前

// 要素ごとに総当たりで探すので、数を抑える。書き出しでは多くても 20 ほど
const maxNamespaces = 128

type namespace struct {
	prefix string
	svg    bool
}

func (d *document) bindRoot(prefix string) {
	name := "xmlns"
	if prefix != "" {
		name += ":" + prefix
	}
	d.rootURI, _ = findAttribute(d.xml.attrs, name)
	d.namespaces = append(d.namespaces, namespace{prefix: prefix, svg: true})
}

func (d *document) bindNamespaces() error {
	for _, a := range d.xml.attrs {
		prefix, ok := strings.CutPrefix(a.name, "xmlns")
		if !ok || (prefix != "" && prefix[0] != ':') {
			continue
		}
		if len(d.namespaces) == maxNamespaces {
			return fmt.Errorf("more than %d namespaces", maxNamespaces)
		}
		d.namespaces = append(d.namespaces, namespace{
			prefix: strings.TrimPrefix(prefix, ":"),
			svg:    a.value == svgNamespace || a.value == d.rootURI,
		})
	}
	return nil
}

func (d *document) isSVG(prefix string) bool {
	for _, n := range slices.Backward(d.namespaces) {
		if n.prefix == prefix {
			return n.svg
		}
	}
	return false
}

func (d *document) startRoot(f *frame, local string) error {
	if local != "svg" {
		return fmt.Errorf("not an SVG: the root element is <%.32s>", local)
	}
	if err := d.readViewBox(); err != nil {
		return attributeError(viewBoxName, err)
	}
	initial := initialStyle(&d.rules)
	// SVG は下が正なので、ここで Y を逆にする。最上位の transform は checkRootTransform で見る
	f.ctm = scaling(1, -1)
	f.opacity = 1
	d.applyStyle(f, local, &initial)
	return d.checkRootTransform(f)
}

func (d *document) readViewBox() error {
	s, ok := findAttribute(d.xml.attrs, viewBoxName)
	if !ok {
		d.viewportFromSize()
		return nil
	}
	origin, size, err := parseViewBox(s)
	if err != nil {
		return err
	}
	d.view = size
	d.viewBox = &outline.Rect{
		MinX: origin.X, MinY: 0 - (origin.Y + size.height), MaxX: origin.X + size.width, MaxY: 0 - origin.Y,
	}
	return nil
}

func parseViewBox(s string) (outline.Point, viewport, error) {
	const count = 4
	c := scanner{s: s}
	v, err := c.numbers(count)
	if err != nil {
		return outline.Point{}, viewport{}, err
	}
	if len(v) != count || !c.atEnd() {
		return outline.Point{}, viewport{}, c.errorf("expected 4 numbers")
	}
	x, y, w, h := v[0], v[1], v[2], v[3]
	// 原点から遠いと、足しても変わらない幅がある
	if x+w <= x || y+h <= y {
		return outline.Point{}, viewport{}, fmt.Errorf("width and height must be positive: %g %g", w, h)
	}
	return outline.Point{X: x, Y: y}, viewport{width: w, height: h}, nil
}

// 100% などで決まらなければ、% を使う図形があったときだけエラーにする
func (d *document) viewportFromSize() {
	r := shapeReader{attrs: d.xml.attrs}
	var v viewport
	err := r.lengths(
		lengthAttribute{widthName, 0, &v.width}, lengthAttribute{heightName, 0, &v.height},
	)
	if err == nil && v.width > 0 && v.height > 0 {
		d.view = v
	}
}

// 仕様では viewBox で切り取った後の絵ごと回すので、軸に沿った ViewBox では表せない
func (d *document) checkRootTransform(f *frame) error {
	root := frame{ctm: scaling(1, 1)}
	if err := d.transform(&root); err != nil {
		return err
	}
	if !f.skip && root.ctm != scaling(1, 1) {
		d.warn(WarnRootTransform)
	}
	return nil
}
