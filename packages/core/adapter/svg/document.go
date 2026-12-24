package svg

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/curve"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

const svgNamespace = "http://www.w3.org/2000/svg" //nolint:revive // 取りに行く URL ではなく、仕様で決まった名前

// 要素ごとに総当たりで探すので、数を抑える。書き出しでは多くても 20 ほど
const maxNamespaces = 128

type namespace struct {
	prefix string
	svg    bool
}

const (
	attrTransform = "transform"
	viewBoxName   = "viewBox"
	aspectName    = "preserveAspectRatio"
)

// 開いている要素
type frame struct {
	look

	style style
	ctm   matrix
	// この要素の宣言を足す前の namespaces の数
	namespaces int
}

// 自身と親の見た目のうち、描くときに要るもの
type look struct {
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
}

type shape struct {
	subpaths []subpath
	rule     outline.FillRule
	color    string
	// 白い塗り。ほかに盛り上げる塗りがあれば、盛り上げない
	cutout bool
	// 下が透けて見えるので、下を切り抜かない
	faint bool
	// 暗い所が細かすぎて落ちた画像の、明るい所。地の色なので、白しかなくても盛り上げない
	specks bool
	// 線の色。見える線がなければ none
	stroke  string
	clipped bool
	// 画像から取った形。多すぎれば省く
	image bool
	// この形で切り取る。なければ切り取らない
	mask     []subpath
	maskRule outline.FillRule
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

	images *imageStore
	// 最上位の要素までに宣言した namespaces の数
	rootNamespaces int
	// pattern の中身を読んでいる。画像は、読めないものも含めて、描かずに rasters に貯める
	content bool
	rasters []raster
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
	// 入れ子の pattern は、外側を読むたびに内側も読む
	const maxNested = 4
	d.images = &imageStore{
		definitions: define(d.xml.s), pixels: maxPixels, points: maxPoints, clippable: maxClipped,
		traceable: maxTraced,
		readable:  maxNested * len(d.xml.s),
	}
	for {
		if more, err := d.step(); err != nil || !more {
			return err
		}
	}
}

// 終わりまで読んでいれば偽
func (d *document) step() (bool, error) {
	ev, err := d.xml.next()
	if err != nil || ev == eventEOF {
		return false, err
	}
	// 実体に図形が書かれているかもしれない
	if d.xml.entityText && !d.frames[len(d.frames)-1].skip {
		d.warn(WarnEntity)
	}
	if ev == eventEnd {
		last := len(d.frames) - 1
		d.namespaces = d.namespaces[:d.frames[last].namespaces]
		d.frames = d.frames[:last]
		return true, nil
	}
	if err := d.startElement(); err != nil {
		return false, d.xml.tagError(err.Error())
	}
	return true, nil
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
		d.rootNamespaces = len(d.namespaces)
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
	f.look = parent.look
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
	case imageName:
		f.skip = true
		return d.startImage(f)
	case "use":
		err := d.startUse(f)
		f.skip = true
		return err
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
	case "text":
		d.warn(WarnText)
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
	if err := r.draw(local); err != nil || len(b.subpaths) == 0 {
		return err
	}
	return d.paint(f, local, b.subpaths, color, opacity)
}

// color は fill が返したもの
func (d *document) paint(f *frame, local string, subpaths []subpath, color string, opacity float64) error {
	rule := outline.NonZero
	if f.style[propFillRule] == ruleEvenOdd {
		rule = outline.EvenOdd
	}
	id, reference := strings.CutPrefix(color, paintURL)
	if reference {
		color = paintURL
	}
	s := shape{
		subpaths: subpaths, rule: rule, color: color, cutout: white(color), faint: opacity*f.opacity < seeThrough,
		stroke: f.style.strokeColor(), clipped: f.clipped,
	}
	// pattern の中では、pattern で塗った図形を画像とみなさない。輪になった参照で止まらなくなるのも防ぐ
	if reference && !d.content {
		if t := d.findPattern(hashID(strings.TrimPrefix(id, "#"))); t != nil {
			return d.addTiles(f, local, s, t)
		}
	}
	d.shapes = append(d.shapes, s)
	return nil
}

// これより不透明度の低い白は、つややハイライトとみなす
const seeThrough = 0.5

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
			box, ok := d.visibleBox(s, sub)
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
func (d *document) visibleBox(s shape, sub subpath) (outline.Rect, bool) {
	var box bounds
	box.addSubpath(sub)
	seen, ok := box.Rect, true
	if len(s.mask) > 0 {
		var mask bounds
		for _, m := range s.mask {
			mask.addSubpath(m)
		}
		seen, ok = intersect(seen, mask.Rect), !apart(seen, mask.Rect)
	}
	if ok && d.viewBox != nil {
		seen, ok = intersect(seen, *d.viewBox), !apart(seen, *d.viewBox)
	}
	return seen, ok
}

// 下を切り抜く塗りが軸に沿った四角なら、その範囲。背景や下地はたいてい四角なので、ほかの形は見ない
func (s shape) cover() (outline.Rect, bool) {
	if !s.cutout || s.faint || len(s.subpaths) != 1 {
		return outline.Rect{}, false
	}
	box, ok := s.subpaths[0].box()
	if !ok || len(s.mask) == 0 {
		return box, ok
	}
	if len(s.mask) != 1 {
		return outline.Rect{}, false
	}
	mask, ok := s.mask[0].box()
	return intersect(box, mask), ok && !apart(box, mask)
}

// 折れ線の細かさは図形の全体と viewBox で決まるので、読み終えてから折れ線にする
func (d *document) fills() ([]outline.Fill, error) {
	limits := d.measure()
	points := budget(maxPoints)
	drawn, err := d.flatten(limits, &points)
	if err != nil {
		return nil, err
	}
	var fills, faint []outline.Fill
	color := ""
	for i, s := range d.shapes {
		fill := drawn[i]
		if len(fill.Rings) == 0 {
			// 塗りの色があっても、直線には線しか見えるものがない
			if s.stroke != paintNone {
				d.warn(WarnStrokeOnly)
			}
			continue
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

// d.shapes と同じ順に返す。画像から取った形は、ほかの図形の残りの点で収まらなければすべて省く
func (d *document) flatten(limits precision, points *budget) ([]outline.Fill, error) {
	out := make([]outline.Fill, len(d.shapes))
	for i, s := range d.shapes {
		if s.image {
			continue
		}
		var err error
		if out[i], err = s.fill(limits, points); err != nil {
			return nil, err
		}
	}
	if !d.flattenImages(out, limits, points) {
		d.warn(WarnImageTooLarge)
		for i, s := range d.shapes {
			if s.image {
				out[i] = outline.Fill{}
			}
		}
	}
	return out, nil
}

func (d *document) flattenImages(out []outline.Fill, limits precision, points *budget) bool {
	for i, s := range d.shapes {
		if !s.image || (s.specks && !d.baseWhite) {
			continue
		}
		var err error
		if out[i], err = s.fill(limits, points); err != nil {
			return false
		}
	}
	return true
}

func (s shape) fill(limits precision, points *budget) (outline.Fill, error) {
	rings, err := flattenAll(s.subpaths, limits, points)
	if err != nil {
		return outline.Fill{}, err
	}
	fill := outline.Fill{Rings: rings, Rule: s.rule, Cutout: s.cutout}
	if s.curved() {
		fill.Tolerance = limits.tolerance
	}
	if len(s.mask) == 0 {
		return fill, nil
	}
	mask, err := flattenAll(s.mask, limits, points)
	fill.Mask = &outline.Area{Rings: mask, Rule: s.maskRule}
	return fill, err
}

func (s shape) curved() bool {
	return slices.ContainsFunc(slices.Concat(s.subpaths, s.mask), func(sub subpath) bool {
		return slices.ContainsFunc(sub.segs, func(seg curve.Segment) bool { return seg.Curve })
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

func flattenAll(subpaths []subpath, limits precision, points *budget) ([]outline.Ring, error) {
	var rings []outline.Ring
	for _, sub := range subpaths {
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
