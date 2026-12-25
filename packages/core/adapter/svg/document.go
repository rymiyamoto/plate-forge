package svg

import (
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/png"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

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
		definitions: define(d.xml.s), pixels: png.MaxPixels, points: maxPoints, clippable: maxClipped,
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
