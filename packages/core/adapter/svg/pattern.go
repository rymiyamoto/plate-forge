package svg

import (
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 変換でなければ、数を a から順に入れる。長さは、100% を 1 としたときと、viewBox の幅か高さとしたときの 2 つ。
// 読めない値は NaN
type patternValue struct {
	matrix

	written bool
}

const (
	patternX = iota
	patternY
	patternWidth
	patternHeight
	patternUnits
	patternContentUnits
	patternMatrix
	patternViewBox
	patternAspect
	patternValues
)

// pattern 要素を読んだもの
type pattern struct {
	values [patternValues]patternValue
	// href の先
	link idHash
	// 中身が画像 1 枚なら、それを中身の座標に置いたもの。画像を読めなければ image が nil
	raster *raster
	// 中身がない
	empty bool
}

// 画像 1 枚を中身に持つ pattern でなければ nil。書かれていない属性と中身は、href の先のものを使う
func (d *document) findPattern(id idHash) *pattern {
	const maxLinks = 8 // 輪になっていても止まる
	var out pattern
	for range maxLinks {
		def := d.images.definitions.find(id)
		if def == nil || def.image {
			return nil
		}
		if def.pattern == nil {
			def.pattern = d.readPattern(def.pos)
		}
		p := def.pattern
		for i, v := range p.values {
			if !out.values[i].written {
				out.values[i] = v
			}
		}
		if out.raster = p.raster; out.raster != nil {
			return &out
		}
		if !p.empty {
			return nil
		}
		id = p.link
	}
	return nil
}

func (d *document) readPattern(pos int) *pattern {
	p := &pattern{}
	if d.images.readable < 0 {
		return p
	}
	content := d.patternContent(pos)
	err := content.readContent(p)
	d.images.readable -= content.xml.pos - pos
	if err != nil {
		return p
	}
	drawn := content.drawn()
	p.empty = len(content.rasters) == 0 && !drawn
	if len(content.rasters) != 1 || drawn {
		return p
	}
	for _, code := range content.warnings {
		d.warn(code)
	}
	p.raster = &content.rasters[0]
	return p
}

// 開始タグの属性
func (d *document) patternAttributes(p *pattern) {
	for i, name := range [patternValues]string{
		"x", "y", widthName, heightName, "patternUnits", "patternContentUnits", "patternTransform", viewBoxName,
		aspectName,
	} {
		if s, ok := findAttribute(d.xml.attrs, name); ok {
			p.values[i] = patternValue{written: true, matrix: d.patternNumbers(i, s)}
		}
	}
	p.link = hrefID(d.xml.attrs)
}

func (d *document) patternNumbers(i int, s string) matrix {
	var out matrix
	var err error
	switch i {
	case patternUnits:
		return chosen(s, userSpace)
	case patternContentUnits:
		return chosen(s, "objectBoundingBox")
	case patternMatrix:
		out, err = parseTransform(s)
	case patternViewBox:
		var origin outline.Point
		var size viewport
		origin, size, err = parseViewBox(s)
		out = matrix{a: origin.X, b: origin.Y, c: size.width, d: size.height}
	case patternAspect:
		a := parseAspect(s)
		out = matrix{a: a.x, b: a.y, c: a.mode}
	case patternY, patternHeight:
		return patternLength(s, d.view.height)
	default:
		return patternLength(s, d.view.width)
	}
	if err != nil {
		out.a = math.NaN()
	}
	return out
}

// 初期値でないほうの単位なら 1
func chosen(unit, other string) matrix {
	if unit == other {
		return matrix{a: 1}
	}
	return matrix{}
}

func patternLength(s string, view float64) matrix {
	var out matrix
	if s == "auto" {
		return out
	}
	var err error
	if out.a, err = parseLength(s, 1); err != nil {
		out.a = math.NaN()
	}
	if out.b, err = parseLength(s, view); err != nil {
		out.b = math.NaN()
	}
	return out
}

func (d *document) patternContent(pos int) *document {
	content := newDocument(d.xml.s)
	content.xml = xmlReader{s: d.xml.s, pos: pos, quiet: true}
	content.images, content.content = d.images, true
	// 途中の要素で宣言した名前空間は見ない
	content.namespaces, content.rootURI = slices.Clone(d.namespaces[:d.rootNamespaces]), d.rootURI
	content.view = d.view
	return content
}

func (d *document) readContent(p *pattern) error {
	if err := d.xml.startTag(); err != nil {
		return err
	}
	d.patternAttributes(p)
	initial := initialStyle(&d.rules)
	f := frame{ctm: scaling(1, 1), look: look{opacity: 1}, namespaces: len(d.namespaces)}
	d.applyStyle(&f, patternName, &initial)
	d.frames = append(d.frames, f)
	for len(d.frames) > 0 {
		if _, err := d.step(); err != nil {
			return err
		}
	}
	return nil
}

// 画像のほかに描くものがあるか
func (d *document) drawn() bool {
	return len(d.shapes) > 0 || slices.ContainsFunc(d.warnings, func(code string) bool {
		return code == WarnUse || code == WarnText || code == WarnStrokeOnly || code == WarnNestedSVG
	})
}

// pattern の座標での、1 枚のタイルの置き方
type tiling struct {
	// pattern の座標から図形の座標へ
	transform matrix
	// 左上の 1 枚
	box outline.Rect
	// 中身の座標から、左上の角を原点とするタイルへ
	content matrix
}

// box は塗る図形の範囲。描けない寸法なら偽
func (t *pattern) layout(box outline.Rect) (tiling, bool) {
	size := viewport{width: box.MaxX - box.MinX, height: box.MaxY - box.MinY}
	v := &t.values
	x, y := box.MinX+v[patternX].a*size.width, box.MinY+v[patternY].a*size.height
	w, h := v[patternWidth].a*size.width, v[patternHeight].a*size.height
	if v[patternUnits].a != 0 {
		x, y, w, h = v[patternX].b, v[patternY].b, v[patternWidth].b, v[patternHeight].b
	}
	out := tiling{
		transform: scaling(1, 1), box: outline.Rect{MinX: x, MinY: y, MaxX: x + w, MaxY: y + h}, content: scaling(1, 1),
	}
	if v[patternMatrix].written {
		out.transform = v[patternMatrix].matrix
	}
	if view := v[patternViewBox]; view.written {
		ratio := aspect{x: center, y: center}
		if a := v[patternAspect]; a.written {
			ratio = aspect{x: a.a, y: a.b, mode: a.c}
		}
		place, _ := ratio.fit(viewport{width: view.c, height: view.d}, viewport{width: w, height: h})
		out.content = place.mul(translation(-view.a, -view.b))
	} else if v[patternContentUnits].a != 0 {
		out.content = scaling(size.width, size.height)
	}
	unread := slices.ContainsFunc([]float64{x, y, out.transform.a, out.content.e}, math.IsNaN)
	return out, w > 0 && h > 0 && !unread
}

const userSpace = "userSpaceOnUse"

// s は塗る図形。画像を描けなければ、べた塗りにすると見た目と違うので、図形ごと省いて警告する
func (d *document) addTiles(f *frame, local string, s shape, t *pattern) error {
	// 線は模様の縁に見えるが、盛り上げない
	if s.stroke != paintNone && !white(s.stroke) {
		d.warn(WarnStrokeOnly)
	}
	// 画像の警告は、読んだときに出してある
	if t.raster.image == nil {
		return nil
	}
	box, err := d.userBounds(local)
	if err != nil {
		return err
	}
	layout, ok := t.layout(box)
	if !ok {
		d.warn(WarnImage)
		return nil
	}
	size := outline.Rect{MaxX: layout.box.MaxX - layout.box.MinX, MaxY: layout.box.MaxY - layout.box.MinY}
	if !d.clippable(t.raster.image) {
		return nil
	}
	rings := t.raster.rings().move(layout.content.mul(t.raster.place)).clip(size)
	at, ok := layout.places(box, rings.points(), int(d.images.points))
	if !ok {
		d.warn(WarnImageTooLarge)
		return nil
	}
	for i, m := range at {
		at[i] = f.ctm.mul(m)
	}
	return d.addRaster(*t.raster, rings, at, s)
}

// 図形の範囲にかかるタイルのそれぞれを、左上の角を原点とする座標から図形の座標へ移す行列。1 枚に n 点あるとして、most 点を超えるなら偽
func (l tiling) places(box outline.Rect, n, most int) ([]matrix, bool) {
	inverse, ok := l.transform.inverse()
	if !ok || n == 0 {
		return nil, true
	}
	var area bounds
	for _, p := range [...]outline.Point{
		{X: box.MinX, Y: box.MinY}, {X: box.MaxX, Y: box.MinY}, {X: box.MaxX, Y: box.MaxY}, {X: box.MinX, Y: box.MaxY},
	} {
		area.add(inverse.apply(p))
	}
	w, h := l.box.MaxX-l.box.MinX, l.box.MaxY-l.box.MinY
	// 書き出しの丸めで縁にだけかかるタイルは数えない
	const rounding = 1e-4
	left, right := math.Floor((area.MinX-l.box.MinX)/w+rounding), math.Ceil((area.MaxX-l.box.MinX)/w-rounding)
	top, bottom := math.Floor((area.MinY-l.box.MinY)/h+rounding), math.Ceil((area.MaxY-l.box.MinY)/h-rounding)
	columns, rows := right-left, bottom-top
	if columns == 0 || rows == 0 {
		return nil, true
	}
	if !(columns*rows*float64(n) <= float64(most)) {
		return nil, false
	}
	var out []matrix
	// left と top は、1 を足しても変わらないほど大きいことがあるので、数えるのは整数でする
	for row := range int(rows) {
		for column := range int(columns) {
			x, y := left+float64(column), top+float64(row)
			out = append(out, l.transform.mul(translation(l.box.MinX+x*w, l.box.MinY+y*h)))
		}
	}
	return out, true
}

func (m matrix) inverse() (matrix, bool) {
	det := m.a*m.d - m.b*m.c
	if v := 1 / det; math.IsNaN(v) || math.IsInf(v, 0) {
		return matrix{}, false
	}
	n := matrix{a: m.d / det, b: -m.b / det, c: -m.c / det, d: m.a / det}
	origin := n.apply(outline.Point{X: m.e, Y: m.f})
	n.e, n.f = -origin.X, -origin.Y
	return n, true
}

// 読んでいる図形の、変換をかける前の範囲
func (d *document) userBounds(local string) (outline.Rect, error) {
	points := budget(maxPoints)
	b := builder{ctm: scaling(1, 1), points: &points}
	r := shapeReader{b: &b, view: d.view, attrs: d.xml.attrs}
	if err := r.draw(local); err != nil {
		return outline.Rect{}, err
	}
	// 曲線は制御点まで届かないので、曲線の上の点で測る。ずれは長辺の 1 万分の 1 に満たない
	const steps = 128
	var box bounds
	for _, sub := range b.subpaths {
		from := sub.start
		box.add(from)
		for _, seg := range sub.segs {
			for i := 1; seg.Curve && i < steps; i++ {
				box.add(seg.At(from, float64(i)/steps))
			}
			box.add(seg.End)
			from = seg.End
		}
	}
	return box.Rect, nil
}
