package svg

import (
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/png"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

const (
	// ファイル全体の画像の画素数の合計。4096×4096 の 1 枚で、読む間のメモリは 130 MB ほど
	maxPixels = 1 << 24
	// 復号には 2 行分のメモリも使うので、画素数のわりに横に長いものを断る
	maxWidth = 1 << 16
	// 切り取るために見る輪郭の点の合計。切り取ると何も残らない絵は points を減らさないので、別に数える
	maxClipped = 1 << 23
	// 切り取る前の輪郭の点の合計。置いた後の点が少なくても、切り取る前の輪郭はメモリに残る
	maxTraced = 4 * maxPoints
)

// パターンの中身を読む document と、その外側の document で分け合う
type imageStore struct {
	definitions definitions
	pixels      int64
	// 置いた画像の輪郭の点。同じ画像を何度も置いて膨らまないように数える
	points budget
	// 切り取るために、あと何点まで見てよいか
	clippable int
	// 切り取る画像の輪郭を、あと何点まで取ってよいか
	traceable int
	// pattern の中身を、あと何バイト読んでよいか
	readable int
}

type image struct {
	rings  imageRings
	points int
	// 暗い所が細かすぎて、すべて落ちた
	specks bool
}

// image 要素を読んだもの
type picture struct {
	look

	// 描けなければ nil
	image *image
	// なければ空
	warning string
	// 点の残りが足りずに省いた。直接置くときと pattern の中とでは上限が別なので、もう一方では 1 回だけ読み直す
	short bool
	// 最後に読んだのは pattern の中
	content bool
	// 画素を数えた
	paid bool
	// visibility は、参照する側のものを使う
	inherited bool
	// 画素の座標から、要素を置く座標へ
	place matrix
	// 画素の座標で、見える範囲。はみ出していなければ nil
	visible *outline.Rect
}

// 要素の属性から決まる、画像の置き方
type raster struct {
	image *image
	// 画素の座標から、要素を置いた先の座標へ
	place matrix
	// 画素の座標で、見える範囲。はみ出していなければ nil
	visible *outline.Rect
	faint   bool
	clipped bool
}

func (d *document) readPicture(def *definition) *picture {
	if def.picture == nil {
		def.picture = &picture{}
		d.parsePicture(def.picture, def.pos)
	} else if p := def.picture; p.short && p.content != d.content {
		d.parsePicture(p, def.pos)
	}
	return def.picture
}

func (d *document) parsePicture(p *picture, pos int) {
	p.warning = WarnImage
	tag := xmlReader{s: d.xml.s, pos: pos}
	if err := tag.startTag(); err != nil {
		return
	}
	outer := d.xml.attrs
	d.xml.attrs = tag.attrs

	parent := initialStyle(&d.rules)
	parent[propVisibility] = ""
	f := frame{ctm: scaling(1, 1), look: look{opacity: 1}}
	d.applyStyle(&f, imageName, &parent)
	f.skip = f.skip || f.style[propVisibility] == valueHidden
	p.inherited = f.style[propVisibility] == ""
	if !f.skip && d.transform(&f) == nil {
		p.place = f.ctm
		p.warning = d.loadImage(p)
	}
	p.look, d.xml.attrs = f.look, outer
}

// 警告のコードを返す。なければ空
func (d *document) loadImage(p *picture) string {
	file, err := png.Open(dataURI(href(d.xml.attrs)))
	if err != nil {
		return WarnImage
	}
	place, visible, ok := d.imageBox(float64(file.Width), float64(file.Height))
	if !ok {
		return WarnImage
	}
	p.place, p.visible = p.place.mul(place), visible
	return d.traceImage(p, file)
}

func (d *document) traceImage(p *picture, file *png.File) string {
	limit := int(d.images.points)
	if d.cuts(p) {
		limit = min(maxPoints, d.images.traceable)
	}
	short := !p.short && p.visible == nil && limit < maxPoints
	p.short, p.content = false, d.content
	if limit == 0 {
		p.short = short
		return WarnImageTooLarge
	}
	if !d.pay(p, file) {
		return WarnImageTooLarge
	}
	img, err := file.Decode()
	if err != nil {
		return WarnImage
	}
	shapes, err := trace.Trace(img, limit)
	if err != nil {
		p.short = short
		return WarnImageTooLarge
	}
	rings := imageRings{dark: shapes.Dark, opaque: shapes.Opaque}
	p.image = &image{rings: rings, points: rings.points(), specks: shapes.Specks}
	if d.cuts(p) {
		d.images.traceable -= p.image.points
	}
	if shapes.Toned {
		return WarnImageTones
	}
	return ""
}

// pattern はタイルの大きさで切り取る
func (d *document) cuts(p *picture) bool { return p.visible != nil || d.content }

// 画素が多すぎれば偽
func (d *document) pay(p *picture, file *png.File) bool {
	if p.paid {
		return true
	}
	pixels := int64(file.Width) * int64(file.Height)
	p.paid = file.Width <= maxWidth && pixels <= d.images.pixels
	if p.paid {
		d.images.pixels -= pixels
	}
	return p.paid
}

func (d *document) startImage(f *frame) error {
	if f.style[propVisibility] == valueHidden {
		return nil
	}
	id, _ := findAttribute(d.xml.attrs, "id")
	def := d.images.definitions.find(hashID(id))
	if def == nil || def.pos != d.xml.tagPos {
		// 参照されないので、読むのはここだけ
		def = &definition{pos: d.xml.tagPos}
	}
	return d.addImage(f, d.readPicture(def))
}

// 参照先が画像でなければ、描かずに警告する
func (d *document) startUse(f *frame) error {
	def := d.images.definitions.find(hrefID(d.xml.attrs))
	if def == nil || !def.image {
		if f.style[propVisibility] != valueHidden {
			d.warn(WarnUse)
		}
		return nil
	}
	var x, y float64
	r := shapeReader{view: d.view, attrs: d.xml.attrs}
	placed := r.lengths(lengthAttribute{"x", d.view.width, &x}, lengthAttribute{"y", d.view.height, &y}) == nil
	if moved := d.transform(f) == nil; !placed || !moved {
		d.warn(WarnImage)
		return nil
	}
	f.ctm = f.ctm.mul(translation(x, y))

	p := d.readPicture(def)
	if p.skip || (p.inherited && f.style[propVisibility] == valueHidden) {
		return nil
	}
	f.opacity *= p.opacity
	return d.addImage(f, p)
}

func (d *document) addImage(f *frame, p *picture) error {
	if p.warning != "" {
		d.warn(p.warning)
	}
	if p.image != nil {
		d.warnUnread(look{entity: f.entity || p.entity, displaced: f.displaced || p.displaced})
	}
	r := raster{
		image: p.image, place: f.ctm.mul(p.place), visible: p.visible,
		faint: f.opacity < seeThrough, clipped: f.clipped || p.clipped,
	}
	if d.content {
		d.rasters = append(d.rasters, r)
		return nil
	}
	if r.image == nil || (r.visible != nil && !d.clippable(r.image)) {
		return nil
	}
	return d.addRaster(r, r.rings(), []matrix{r.place}, shape{})
}

func (d *document) warnUnread(l look) {
	if l.entity {
		d.warn(WarnEntity)
	}
	if l.displaced {
		d.warn(WarnCSSGeometry)
	}
}

// 偽なら警告してある
func (d *document) clippable(img *image) bool {
	if img.points > d.images.clippable {
		d.warn(WarnImageTooLarge)
		return false
	}
	d.images.clippable -= img.points
	return true
}

// 書かれていない幅と高さは、画像の寸法と縦横比で決まる
func (d *document) imageBox(width, height float64) (matrix, *outline.Rect, bool) {
	x, y, w, h := 0.0, 0.0, unset, unset
	r := shapeReader{view: d.view, attrs: d.xml.attrs}
	err := r.lengths(
		lengthAttribute{"x", d.view.width, &x}, lengthAttribute{"y", d.view.height, &y},
		lengthAttribute{widthName, d.view.width, &w}, lengthAttribute{heightName, d.view.height, &h},
	)
	switch {
	case err != nil:
		return matrix{}, nil, false
	case w < 0 && h < 0:
		w, h = width, height
	case w < 0:
		w = h * width / height
	case h < 0:
		h = w * height / width
	default:
	}
	ratio, _ := findAttribute(d.xml.attrs, aspectName)
	place, visible := parseAspect(ratio).fit(viewport{width: width, height: height}, viewport{width: w, height: h})
	return translation(x, y).mul(place), visible, true
}

// mode の値。0 は meet
const (
	aspectSlice = 1
	aspectNone  = 2
)

// preserveAspectRatio。x と y は、余り（はみ出すなら負）のうち手前に置く割合
type aspect struct {
	x, y float64
	mode float64
}

func parseAspect(s string) aspect {
	a := aspect{x: portion(s, "xMin", "xMax"), y: portion(s, "YMin", "YMax")}
	if strings.Contains(s, "slice") {
		a.mode = aspectSlice
	}
	if strings.Contains(s, paintNone) {
		a.mode = aspectNone
	}
	return a
}

const center = 0.5

func portion(align, low, high string) float64 {
	switch {
	case strings.Contains(align, low):
		return 0
	case strings.Contains(align, high):
		return 1
	default:
		return center
	}
}

// 左上が原点の from を to に収める行列と、to からはみ出すときに from の座標で見える範囲
func (a aspect) fit(from, to viewport) (matrix, *outline.Rect) {
	sx, sy := to.width/from.width, to.height/from.height
	if a.mode == aspectNone {
		return scaling(sx, sy), nil
	}
	scale := min(sx, sy)
	if a.mode == aspectSlice {
		scale = max(sx, sy)
	}
	x, y := (to.width-from.width*scale)*a.x, (to.height-from.height*scale)*a.y
	place := translation(x, y).mul(scaling(scale, scale))
	if a.mode != aspectSlice || scale <= 0 {
		return place, nil
	}
	return place, &outline.Rect{
		MinX: -x / scale, MinY: -y / scale, MaxX: (to.width - x) / scale, MaxY: (to.height - y) / scale,
	}
}

func clipRings(rings []outline.Ring, box outline.Rect) []outline.Ring {
	var out []outline.Ring
	for _, r := range rings {
		if r = box.Clip(r); len(r) > 0 {
			out = append(out, r)
		}
	}
	return out
}

func (m matrix) applyAll(rings []outline.Ring) []outline.Ring {
	out := make([]outline.Ring, len(rings))
	for i, r := range rings {
		out[i] = make(outline.Ring, len(r))
		for k, p := range r {
			out[i][k] = m.apply(p)
		}
	}
	return out
}

// 画像から取った、盛り上げる所と不透明な所
type imageRings struct{ dark, opaque []outline.Ring }

// 見える範囲の輪郭を、画素の座標で返す
func (r raster) rings() imageRings {
	if r.visible == nil {
		return r.image.rings
	}
	return r.image.rings.clip(*r.visible)
}

func (r imageRings) clip(box outline.Rect) imageRings {
	return imageRings{dark: clipRings(r.dark, box), opaque: clipRings(r.opaque, box)}
}

func (r imageRings) move(m matrix) imageRings {
	return imageRings{dark: m.applyAll(r.dark), opaque: m.applyAll(r.opaque)}
}

func (r imageRings) points() int {
	n := 0
	for _, rings := range [...][]outline.Ring{r.dark, r.opaque} {
		for _, ring := range rings {
			n += len(ring)
		}
	}
	return n
}

// rings を at のそれぞれで変換して置く。at が 2 つ以上なら、点の数は places が確かめてある。
// mask に subpaths があれば、その形で切り取る
func (d *document) addRaster(r raster, rings imageRings, at []matrix, mask shape) error {
	if rings.points() > int(d.images.points) {
		d.warn(WarnImageTooLarge)
		return nil
	}
	common := shape{image: true, stroke: paintNone, clipped: r.clipped || mask.clipped}
	// 明るい所は白い塗りと同じく、下を切り抜く。その上に暗い所を描く
	light, dark := common, common
	light.color, light.cutout, light.faint = colorWhite, true, r.faint || mask.faint
	// 図形を塗った pattern なら、白だけでも図形の形が残る
	light.specks = r.image.specks && len(mask.subpaths) == 0
	dark.color = colorBlack
	if err := d.addImageShape(light, rings.opaque, at, mask); err != nil {
		return err
	}
	return d.addImageShape(dark, rings.dark, at, mask)
}

func (d *document) addImageShape(s shape, rings []outline.Ring, at []matrix, mask shape) error {
	b := builder{points: &d.images.points}
	for _, b.ctm = range at {
		for _, ring := range rings {
			b.moveTo(ring[0])
			for _, p := range ring[1:] {
				b.lineTo(p)
			}
		}
	}
	if b.err != nil || len(b.subpaths) == 0 {
		return b.err
	}
	s.subpaths = b.subpaths
	if !mask.contains(b.subpaths) {
		s.mask, s.maskRule = mask.subpaths, mask.rule
	}
	d.shapes = append(d.shapes, s)
	return nil
}

// 軸に沿った四角で、中にすべて入っているか
func (s shape) contains(subpaths []subpath) bool {
	if len(s.subpaths) != 1 {
		return false
	}
	box, ok := s.subpaths[0].box()
	// 変換を重ねた丸めの分
	const rounding = 1e-9
	slack := longSide(box) * rounding
	return ok && !slices.ContainsFunc(subpaths, func(sub subpath) bool {
		var b bounds
		b.addSubpath(sub)
		return b.MinX < box.MinX-slack || b.MinY < box.MinY-slack ||
			b.MaxX > box.MaxX+slack || b.MaxY > box.MaxY+slack
	})
}
