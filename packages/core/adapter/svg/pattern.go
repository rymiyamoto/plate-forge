package svg

import (
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 読めない値も、書かれているので href の先からは継承しない
type patternValue[T any] struct {
	value   T
	written bool
}

func readValue[T any](attrs []attribute, name string, parse func(string) T) patternValue[T] {
	s, ok := findAttribute(attrs, name)
	if !ok {
		return patternValue[T]{}
	}
	return patternValue[T]{value: parse(s), written: true}
}

func (v *patternValue[T]) inherit(from patternValue[T]) {
	if !v.written {
		*v = from
	}
}

// どちらで読むかは patternUnits で決まり、それは別の pattern から継承することもある。読めなければ NaN
type patternLength struct {
	// 100% を 1 としたとき
	fraction float64
	// 100% を viewBox の幅か高さとしたとき
	user float64
}

// 読めなければ origin.X が NaN
type patternView struct {
	origin outline.Point
	size   viewport
}

type patternValues struct {
	x, y, width, height patternValue[patternLength]
	// 初期値でないほうの単位か
	userUnits, boxContent patternValue[bool]
	// 読めなければ a が NaN
	transform patternValue[matrix]
	view      patternValue[patternView]
	ratio     patternValue[aspect]
}

func (v *patternValues) inherit(from *patternValues) {
	v.x.inherit(from.x)
	v.y.inherit(from.y)
	v.width.inherit(from.width)
	v.height.inherit(from.height)
	v.userUnits.inherit(from.userUnits)
	v.boxContent.inherit(from.boxContent)
	v.transform.inherit(from.transform)
	v.view.inherit(from.view)
	v.ratio.inherit(from.ratio)
}

// pattern 要素を読んだもの
type pattern struct {
	values patternValues
	// href の先
	link idHash
	// 中身が画像 1 枚なら、それを中身の座標に置いたもの。画像を読めなければ image が nil
	raster *raster
	// 中身がない
	empty bool
}

// 画像 1 枚を中身に持つ pattern でなければ nil。書かれていない属性と中身は、href の先のものを使う
func (d *document) findPattern(id idHash) *pattern {
	const maxLinks = 8 // 循環していても止まる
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
		out.values.inherit(&p.values)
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

func readPatternValues(attrs []attribute, view viewport) patternValues {
	return patternValues{
		x:          readValue(attrs, "x", patternLengthOf(view.width)),
		y:          readValue(attrs, "y", patternLengthOf(view.height)),
		width:      readValue(attrs, widthName, patternLengthOf(view.width)),
		height:     readValue(attrs, heightName, patternLengthOf(view.height)),
		userUnits:  readValue(attrs, "patternUnits", func(s string) bool { return s == "userSpaceOnUse" }),
		boxContent: readValue(attrs, "patternContentUnits", func(s string) bool { return s == "objectBoundingBox" }),
		transform:  readValue(attrs, "patternTransform", parsePatternTransform),
		view:       readValue(attrs, viewBoxName, parsePatternView),
		ratio:      readValue(attrs, aspectName, parseAspect),
	}
}

func patternLengthOf(whole float64) func(string) patternLength {
	return func(s string) patternLength {
		if s == "auto" {
			return patternLength{}
		}
		return patternLength{fraction: lengthOrNaN(s, 1), user: lengthOrNaN(s, whole)}
	}
}

func lengthOrNaN(s string, whole float64) float64 {
	v, err := parseLength(s, whole)
	if err != nil {
		return math.NaN()
	}
	return v
}

func parsePatternTransform(s string) matrix {
	m, err := parseTransform(s)
	if err != nil {
		m.a = math.NaN()
	}
	return m
}

func parsePatternView(s string) patternView {
	origin, size, err := parseViewBox(s)
	if err != nil {
		origin.X = math.NaN()
	}
	return patternView{origin: origin, size: size}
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
	p.values, p.link = readPatternValues(d.xml.attrs, d.view), hrefID(d.xml.attrs)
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
	x, y := box.MinX+v.x.value.fraction*size.width, box.MinY+v.y.value.fraction*size.height
	w, h := v.width.value.fraction*size.width, v.height.value.fraction*size.height
	if v.userUnits.value {
		x, y, w, h = v.x.value.user, v.y.value.user, v.width.value.user, v.height.value.user
	}
	out := tiling{
		transform: scaling(1, 1), box: outline.Rect{MinX: x, MinY: y, MaxX: x + w, MaxY: y + h}, content: scaling(1, 1),
	}
	if v.transform.written {
		out.transform = v.transform.value
	}
	if v.view.written {
		ratio := aspect{x: center, y: center}
		if v.ratio.written {
			ratio = v.ratio.value
		}
		view := v.view.value
		place, _ := ratio.fit(view.size, viewport{width: w, height: h})
		out.content = place.mul(translation(-view.origin.X, -view.origin.Y))
	} else if v.boxContent.value {
		out.content = scaling(size.width, size.height)
	}
	unread := slices.ContainsFunc([]float64{x, y, out.transform.a, out.content.e}, math.IsNaN)
	return out, w > 0 && h > 0 && !unread
}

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
