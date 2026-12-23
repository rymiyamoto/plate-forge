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

const attrTransform = "transform"

// 開いている要素
type frame struct {
	style style
	ctm   matrix
	// 中の図形を描かない
	skip bool
	// 自身か親に clip-path か mask がある
	clipped bool
	// 自身か親の見た目に、読めない実体がある
	entity bool
	// 自身か親に、読まない変換・位置・寸法がある
	displaced bool
	// 自身と親の opacity の積
	opacity float64
	// この要素の宣言を足す前の namespaces の数
	namespaces int
}

type shape struct {
	subpaths []subpath
	rule     outline.FillRule
	color    string
	// 白い塗り。ほかに盛り上げる塗りがあれば、盛り上げない
	cutout bool
	// 下が透けて見えるので、下を切り抜かない
	faint bool
	// 線の色。見える線がなければ none
	stroke  string
	clipped bool
}

type document struct {
	xml        xmlReader
	rules      [propCount]propertyRule
	frames     []frame
	namespaces []namespace
	// 最上位の要素の名前空間。実体の参照のまま（&ns_svg;）でも SVG とみなす
	rootURI string
	view    viewport
	viewBox *outline.Rect
	points  budget
	shapes  []shape
	// 白でない塗りが見えていて、白を盛り上げない。measure で決まる
	baseWhite bool
	warnings  []string
}

func newDocument(s string) *document {
	return &document{
		xml:      xmlReader{s: strings.TrimPrefix(s, "\ufeff")},
		rules:    propertyRules(),
		points:   maxPoints,
		warnings: []string{},
	}
}

func (d *document) warn(code string) {
	if !slices.Contains(d.warnings, code) {
		d.warnings = append(d.warnings, code)
	}
}

func (d *document) read() error {
	for {
		ev, err := d.xml.next()
		if err != nil || ev == eventEOF {
			return err
		}
		// 実体に図形が書かれているかもしれない
		if d.xml.entityText && !d.frames[len(d.frames)-1].skip {
			d.warn(WarnEntity)
		}
		if ev == eventEnd {
			last := len(d.frames) - 1
			d.namespaces = d.namespaces[:d.frames[last].namespaces]
			d.frames = d.frames[:last]
			continue
		}
		if err := d.startElement(); err != nil {
			return d.xml.tagError(err.Error())
		}
	}
}

func (d *document) startElement() error {
	f := frame{namespaces: len(d.namespaces)}
	prefix, local, ok := strings.Cut(d.xml.name, ":")
	if !ok {
		prefix, local = "", d.xml.name
	}
	root := len(d.frames) == 0
	if root {
		d.bindRoot(prefix)
	}
	if err := d.bindNamespaces(); err != nil {
		return err
	}
	var err error
	switch {
	case root:
		err = d.startRoot(&f, local)
	case !d.isSVG(prefix):
		f.skip = true
	default:
		err = d.startChild(&f, d.frames[len(d.frames)-1], local)
	}
	d.frames = append(d.frames, f)
	return err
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
		return attributeError("viewBox", err)
	}
	initial := initialStyle(&d.rules)
	// SVG は下が正なので、ここで Y を逆にする。最上位の transform は checkRootTransform で見る
	f.ctm = scaling(1, -1)
	f.opacity = 1
	d.applyStyle(f, local, &initial)
	return d.checkRootTransform(f)
}

func (d *document) readViewBox() error {
	s, ok := findAttribute(d.xml.attrs, "viewBox")
	if !ok {
		d.viewportFromSize()
		return nil
	}
	const count = 4
	c := scanner{s: s}
	v, err := c.numbers(count)
	if err != nil {
		return err
	}
	if len(v) != count || !c.atEnd() {
		return c.errorf("expected 4 numbers")
	}
	x, y, w, h := v[0], v[1], v[2], v[3]
	box := outline.Rect{MinX: x, MinY: 0 - (y + h), MaxX: x + w, MaxY: 0 - y}
	if box.MaxX <= box.MinX || box.MaxY <= box.MinY {
		return fmt.Errorf("width and height must be positive: %g %g", w, h)
	}
	d.viewBox = &box
	d.view = viewport{width: w, height: h}
	return nil
}

// 100% などで決まらなければ、% を使う図形があったときだけエラーにする
func (d *document) viewportFromSize() {
	r := shapeReader{attrs: d.xml.attrs}
	var v viewport
	err := r.lengths(
		lengthAttribute{"width", 0, &v.width}, lengthAttribute{"height", 0, &v.height},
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

func (d *document) applyStyle(f *frame, local string, parent *style) {
	s := parent.child(&d.rules, d.xml.attrs)
	f.style = s
	f.opacity *= parseOpacity(s[propOpacity])
	f.entity = f.entity || unresolvedStyle(&d.rules, d.xml.attrs)
	f.displaced = f.displaced || ignoredGeometry(local, d.xml.attrs)
	f.skip = f.skip || s[propDisplay] == paintNone || s[propOpacity] == valueZero
	f.clipped = f.clipped || s[propClipPath] != paintNone || s[propMask] != paintNone
}

func (d *document) startChild(f *frame, parent frame, local string) error {
	f.skip, f.clipped, f.entity, f.displaced = parent.skip, parent.clipped, parent.entity, parent.displaced
	f.opacity = parent.opacity
	// Illustrator は defs の中に置く
	if local == styleName {
		d.warn(WarnStyleElement)
	}
	if f.skip {
		return nil
	}
	d.applyStyle(f, local, &parent.style)
	if f.skip {
		return nil
	}
	f.ctm = parent.ctm
	switch local {
	case "g", "a", "switch":
		return d.transform(f)
	case "svg":
		// 位置と大きさ（x・y・viewBox）は反映しない
		d.warn(WarnNestedSVG)
		return d.transform(f)
	case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon":
		f.skip = true
		return d.addShape(f, local)
	default:
		f.skip = true
		d.warnUnsupported(f, local)
		return nil
	}
}

func (d *document) warnUnsupported(f *frame, local string) {
	if f.style[propVisibility] == valueHidden {
		return
	}
	switch local {
	case "use":
		d.warn(WarnUse)
	case "text":
		d.warn(WarnText)
	case "image":
		d.warn(WarnImage)
	default:
		// defs・symbol・title・metadata など、描かないもの
	}
}

func (d *document) transform(f *frame) error {
	s, ok := findAttribute(d.xml.attrs, attrTransform)
	if !ok {
		return nil
	}
	m, err := parseTransform(s)
	f.ctm = f.ctm.mul(m)
	// 移動だけなら、どこを原点にしても同じ
	if m != translation(m.e, m.f) && movedOrigin(d.xml.attrs) {
		f.displaced = true
	}
	return attributeError(attrTransform, err)
}

func (d *document) addShape(f *frame, local string) error {
	// 塗りの有無も実体しだいなので、色を見る前に警告する
	if f.entity && f.style[propVisibility] != valueHidden {
		d.warn(WarnEntity)
	}
	color, opacity := f.style.fill()
	stroke := f.style.strokeColor()
	if color == paintNone {
		if stroke != paintNone {
			d.warn(WarnStrokeOnly)
		}
		return nil
	}
	if err := d.transform(f); err != nil {
		return err
	}
	// 寸法が style にしかなく、図形が消えるときにも残す
	if f.displaced {
		d.warn(WarnCSSGeometry)
	}
	b := builder{ctm: f.ctm, points: &d.points}
	r := shapeReader{b: &b, view: d.view, attrs: d.xml.attrs}
	if err := r.draw(local); err != nil {
		return err
	}
	if len(b.subpaths) == 0 {
		return nil
	}
	rule := outline.NonZero
	if f.style[propFillRule] == ruleEvenOdd {
		rule = outline.EvenOdd
	}
	const seeThrough = 0.5
	d.shapes = append(d.shapes, shape{
		subpaths: b.subpaths, rule: rule, color: color, cutout: white(color), faint: opacity*f.opacity < seeThrough,
		stroke: stroke, clipped: f.clipped,
	})
	return nil
}

// 描く順に足していく、後段に残る範囲
type extent struct {
	visible bounds
	// 盛り上げる塗りのうち、後に描いた白に隠れていないもの
	raised []outline.Rect
}

func (e *extent) hide(cover outline.Rect) {
	e.raised = slices.DeleteFunc(e.raised, func(box outline.Rect) bool { return intersect(box, cover) == box })
}

// 何も残らなければ whole
func (e *extent) shown(whole outline.Rect) outline.Rect {
	var raised bounds
	for _, box := range e.raised {
		raised.addRect(box)
	}
	for _, b := range [...]bounds{raised, e.visible} {
		if longSide(b.Rect) > 0 {
			return b.Rect
		}
	}
	return whole
}

func (d *document) whole() outline.Rect {
	var whole bounds
	for _, s := range d.shapes {
		for _, sub := range s.subpaths {
			whole.addSubpath(sub)
		}
	}
	return whole.Rect
}

// 折れ線の細かさを返し、白を盛り上げるかを決める
func (d *document) measure() precision {
	whole := d.whole()
	coarse := newPrecision(whole, whole)
	whites := slices.ContainsFunc(d.shapes, func(s shape) bool { return s.cutout })
	var e extent
	for _, s := range d.shapes {
		for _, sub := range s.subpaths {
			box, ok := d.visibleBox(sub)
			// 白があるときは残る塗りだけで細かさを決めるので、面積がなく残らないものを外す
			if !ok || (whites && (flat(box) || coarse.straight(sub.points()))) {
				continue
			}
			e.visible.addRect(box)
			if !s.cutout {
				e.raised = append(e.raised, box)
				d.baseWhite = true
			}
		}
		if cover, ok := s.cover(); ok {
			e.hide(cover)
		}
	}
	return newPrecision(whole, e.shown(whole))
}

// 離れた図形をまとめた矩形で viewBox との重なりを取ると、間の何もない所まで残る範囲に入るので、部分パスごとに取る
func (d *document) visibleBox(s subpath) (outline.Rect, bool) {
	var box bounds
	box.addSubpath(s)
	if d.viewBox == nil {
		return box.Rect, true
	}
	return intersect(box.Rect, *d.viewBox), !apart(box.Rect, *d.viewBox)
}

// 下を切り抜く塗りが軸に沿った四角なら、その範囲。背景や下地はたいてい四角なので、ほかの形は見ない
func (s shape) cover() (outline.Rect, bool) {
	if !s.cutout || s.faint || len(s.subpaths) != 1 {
		return outline.Rect{}, false
	}
	return s.subpaths[0].box()
}

// 折れ線の細かさは図形の全体と viewBox で決まるので、読み終えてから折れ線にする
func (d *document) fills() ([]outline.Fill, error) {
	limits := d.measure()
	points := budget(maxPoints)
	var fills, faint []outline.Fill
	color := ""
	for _, s := range d.shapes {
		rings, err := s.rings(limits, &points)
		if err != nil {
			return nil, err
		}
		if len(rings) == 0 {
			// 塗りの色があっても、直線には線しか見えるものがない
			if s.stroke != paintNone {
				d.warn(WarnStrokeOnly)
			}
			continue
		}
		fill := outline.Fill{Rings: rings, Rule: s.rule, Cutout: s.cutout}
		if s.curved() {
			fill.Tolerance = limits.tolerance
		}
		if s.cutout && s.faint {
			faint = append(faint, fill)
		} else {
			fills = append(fills, fill)
		}
		d.warnFill(s, color)
		if !s.cutout {
			color = s.color
		}
	}
	// いちばん下に敷けば何も切り抜かず、白しかなければほかの白と一緒に残る
	return append(faint, fills...), nil
}

func (s shape) curved() bool {
	return slices.ContainsFunc(s.subpaths, func(sub subpath) bool {
		return slices.ContainsFunc(sub.segs, func(seg segment) bool { return seg.curve })
	})
}

// previous は、切り抜かない塗りのうち、前に描いたものの色。なければ空
func (d *document) warnFill(s shape, previous string) {
	if !s.cutout && previous != "" && previous != s.color {
		d.warn(WarnMultipleColors)
	}
	if s.color == paintURL {
		d.warn(WarnPaintServer)
	}
	if s.clipped {
		d.warn(WarnClip)
	}
	// 塗りを盛り上げないと、縁の線は形に残らない。白い線は見えないので数えない
	if s.cutout && d.baseWhite && s.stroke != paintNone && !white(s.stroke) {
		d.warn(WarnStrokeOnly)
	}
}

func (s shape) rings(limits precision, points *budget) ([]outline.Ring, error) {
	var rings []outline.Ring
	for _, sub := range s.subpaths {
		ring, err := sub.ring(limits, points)
		if err != nil {
			return nil, err
		}
		if ring != nil {
			rings = append(rings, ring)
		}
	}
	return rings, nil
}
