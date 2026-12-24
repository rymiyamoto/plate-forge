package svg

import (
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 画像 1 枚だけを中身に持つ pattern
type tile struct {
	attrs []attribute
	// 置いた先は、中身の座標。画像を読めなければ image が nil
	raster raster
}

// 画像 1 枚を中身に持つ pattern でなければ nil。書かれていない属性と中身は、href の先のものを使う
func (d *document) findTile(id string) *tile {
	const maxLinks = 8 // 輪になっていても止まる
	var attrs []attribute
	def := d.images.definitions.find(id, patternName)
	for range maxLinks {
		if def == nil {
			return nil
		}
		if !def.read {
			d.readPattern(def)
		}
		// 同じ名前は先に見つかるものが勝つ
		attrs = append(attrs, def.attrs...)
		if def.raster != nil {
			return &tile{attrs: attrs, raster: *def.raster}
		}
		if !def.empty {
			return nil
		}
		def = d.images.definitions.find(hrefID(def.attrs), patternName)
	}
	return nil
}

func (d *document) readPattern(def *definition) {
	def.read = true
	if d.images.readable < 0 {
		return
	}
	content := d.patternContent(def.pos)
	attrs, err := content.readContent()
	d.images.readable -= content.xml.pos - def.pos
	if err != nil {
		return
	}
	def.attrs, def.empty = attrs, content.imageCount == 0 && !content.drawn()
	if content.imageCount != 1 || content.drawn() {
		return
	}
	for _, code := range content.warnings {
		d.warn(code)
	}
	def.raster = &raster{}
	if len(content.rasters) > 0 {
		def.raster = &content.rasters[0]
	}
}

func (d *document) patternContent(pos int) *document {
	content := newDocument(d.xml.s)
	content.xml = xmlReader{s: d.xml.s, pos: pos}
	content.images, content.content = d.images, true
	// 途中の要素で宣言した名前空間は見ない
	content.namespaces, content.rootURI = slices.Clone(d.namespaces[:d.rootNamespaces]), d.rootURI
	content.view = d.view
	return content
}

func (d *document) readContent() ([]attribute, error) {
	if err := d.xml.startTag(); err != nil {
		return nil, err
	}
	attrs := slices.Clone(d.xml.attrs)
	initial := initialStyle(&d.rules)
	f := frame{ctm: scaling(1, 1), opacity: 1, namespaces: len(d.namespaces)}
	d.applyStyle(&f, patternName, &initial)
	d.frames = append(d.frames, f)
	for len(d.frames) > 0 {
		if _, err := d.step(); err != nil {
			return nil, err
		}
	}
	return attrs, nil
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
func (t *tile) layout(view viewport, box outline.Rect) (tiling, bool) {
	size := viewport{width: box.MaxX - box.MinX, height: box.MaxY - box.MinY}
	origin, unit, whole := outline.Point{X: box.MinX, Y: box.MinY}, size, viewport{width: 1, height: 1}
	if value, _ := findAttribute(t.attrs, "patternUnits"); value == userSpace {
		origin, unit, whole = outline.Point{}, viewport{width: 1, height: 1}, view
	}
	var x, y, w, h float64
	r := shapeReader{attrs: t.attrs}
	err := r.lengths(
		lengthAttribute{"x", whole.width, &x}, lengthAttribute{"y", whole.height, &y},
		lengthAttribute{widthName, whole.width, &w}, lengthAttribute{heightName, whole.height, &h},
	)
	if err != nil || !(w > 0 && h > 0) {
		return tiling{}, false
	}
	x, y, w, h = origin.X+x*unit.width, origin.Y+y*unit.height, w*unit.width, h*unit.height
	out := tiling{box: outline.Rect{MinX: x, MinY: y, MaxX: x + w, MaxY: y + h}, content: scaling(1, 1)}
	transform, _ := findAttribute(t.attrs, "patternTransform")
	if out.transform, err = parseTransform(transform); err != nil {
		return tiling{}, false
	}
	if s, ok := findAttribute(t.attrs, viewBoxName); ok {
		origin, view, err := parseViewBox(s)
		if err != nil {
			return tiling{}, false
		}
		ratio, _ := findAttribute(t.attrs, "preserveAspectRatio")
		place, _ := fit(ratio, view, viewport{width: w, height: h})
		out.content = place.mul(translation(-origin.X, -origin.Y))
	} else if value, _ := findAttribute(t.attrs, "patternContentUnits"); value == "objectBoundingBox" {
		out.content = scaling(size.width, size.height)
	}
	return out, true
}

const userSpace = "userSpaceOnUse"

// s は塗る図形。画像を描けなければ、べた塗りにすると見た目と違うので、図形ごと省いて警告する
func (d *document) addTiles(f *frame, local string, s shape, t *tile) error {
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
	layout, ok := t.layout(d.view, box)
	if !ok {
		d.warn(WarnImage)
		return nil
	}
	size := outline.Rect{MaxX: layout.box.MaxX - layout.box.MinX, MaxY: layout.box.MaxY - layout.box.MinY}
	if !d.clippable(t.raster.image) {
		return nil
	}
	rings := t.raster.rings().move(layout.content.mul(t.raster.place)).clip(size)
	offsets, ok := layout.offsets(box, rings.points(), int(d.images.points))
	if !ok {
		d.warn(WarnImageTooLarge)
		return nil
	}
	var all imageRings
	for _, at := range offsets {
		one := rings.move(f.ctm.mul(layout.transform).mul(translation(at.X, at.Y)))
		all.dark = append(all.dark, one.dark...)
		all.opaque = append(all.opaque, one.opaque...)
	}
	return d.addRaster(t.raster, all, s)
}

// 図形の範囲にかかるタイルの左上。1 枚に n 点あるとして、most 点を超えるなら偽
func (l tiling) offsets(box outline.Rect, n, most int) ([]outline.Point, bool) {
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
	var out []outline.Point
	// left と top は、1 を足しても変わらないほど大きいことがあるので、数えるのは整数でする
	for row := range int(rows) {
		for column := range int(columns) {
			x, y := left+float64(column), top+float64(row)
			out = append(out, outline.Point{X: l.box.MinX + x*w, Y: l.box.MinY + y*h})
		}
	}
	return out, true
}

func (m matrix) inverse() (matrix, bool) {
	det := m.a*m.d - m.b*m.c
	if det == 0 || math.IsNaN(1/det) || math.IsInf(1/det, 0) {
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
	var box bounds
	for _, sub := range b.subpaths {
		from := sub.start
		box.add(from)
		for _, seg := range sub.segs {
			box.add(seg.end)
			for _, t := range seg.extremes(from) {
				box.add(seg.at(from, t))
			}
			from = seg.end
		}
	}
	return box.Rect, nil
}

// 曲線が横か縦に折り返す所
func (s segment) extremes(from outline.Point) []float64 {
	if !s.curve {
		return nil
	}
	x := turns(from.X, s.c1.X, s.c2.X, s.end.X)
	return slices.DeleteFunc(append(x, turns(from.Y, s.c1.Y, s.c2.Y, s.end.Y)...), func(t float64) bool {
		return !(t > 0 && t < 1)
	})
}

// 3 次ベジェの 1 つの座標の、微分が 0 になる所
func turns(p0, p1, p2, p3 float64) []float64 {
	// 微分は a t² + 2 b t + c の 3 倍
	a, b, c := p3-3*(p2-p1)-p0, p0-2*p1+p2, p1-p0
	root := math.Sqrt(b*b - a*c)
	// 桁落ちしない解き方。範囲の外や NaN は呼び出し側が捨てる
	q := -(b + math.Copysign(root, b))
	return []float64{q / a, c / q}
}
