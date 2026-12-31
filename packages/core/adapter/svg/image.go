package svg

import (
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/png"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

const (
	// 切り取るために見る輪郭の点の合計。切り取ると何も残らない絵は points を減らさないので、別に数える
	maxClipped = 1 << 23
	// 切り取る前の輪郭の点の合計。置いた後の点が少なくても、切り取る前の輪郭はメモリに残る
	maxTraced = 4 * maxPoints
)

// パターンの中身を読む document と、その外側の document で分け合う
type imageStore struct {
	definitions definitions
	// ファイル全体の画像で、あと何画素まで復号してよいか
	pixels int64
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
	p.paid = file.Fits(d.images.pixels)
	if p.paid {
		d.images.pixels -= file.Pixels()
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
