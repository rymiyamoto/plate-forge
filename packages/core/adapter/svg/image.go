package svg

import (
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/png"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/trace"
)

const (
	// ファイル全体の画像の画素数の合計。4096×4096 の 1 枚で、読む間のメモリは 100 MB ほど
	maxPixels = 1 << 24
	// 復号には 2 行分のメモリも使うので、画素数のわりに横に長いものを断る
	maxWidth = 1 << 16
	// 切り取るために見る輪郭の点の合計。切り取ると何も残らない絵は points を減らさないので、別に数える
	maxClipped = 1 << 23
)

// パターンの中身を読む document と、その外側の document で分け合う
type imageStore struct {
	definitions definitions
	pixels      int64
	// 置いた画像の輪郭の点。同じ画像を何度も置いて膨らまないように数える
	points budget
	// 切り取るために、あと何点まで見てよいか
	clippable int
	// pattern の中身を、あと何バイト読んでよいか
	readable int
}

type image struct {
	width, height float64
	rings         imageRings
	points        int
}

type loadedImage struct {
	// 読めなければ nil
	image *image
	// なければ空
	warning string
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

func (d *document) loadImage(uri string) loadedImage {
	data, ok := dataURI(uri)
	if !ok {
		return loadedImage{warning: WarnImage}
	}
	file, err := png.Open(data)
	if err != nil {
		return loadedImage{warning: WarnImage}
	}
	pixels := int64(file.Width) * int64(file.Height)
	if file.Width > maxWidth || pixels > d.images.pixels {
		return loadedImage{warning: WarnImageTooLarge}
	}
	d.images.pixels -= pixels
	img, err := file.Decode()
	if err != nil {
		return loadedImage{warning: WarnImage}
	}
	shapes, err := trace.Trace(img, maxPoints)
	if err != nil {
		return loadedImage{warning: WarnImageTooLarge}
	}
	rings := imageRings{dark: shapes.Dark, opaque: shapes.Opaque}
	out := loadedImage{image: &image{
		width: float64(file.Width), height: float64(file.Height), rings: rings, points: rings.points(),
	}}
	if shapes.Toned {
		out.warning = WarnImageTones
	}
	return out
}

func (d *document) startImage(f *frame) error {
	if f.style[propVisibility] == valueHidden {
		return nil
	}
	id, _ := findAttribute(d.xml.attrs, "id")
	def := d.images.definitions.find(id, imageName)
	if def == nil || def.pos != d.xml.tagPos {
		// 参照されないので、読むのはここだけ
		return d.addImage(f, d.loadImage(href(d.xml.attrs)))
	}
	if err := d.readImage(def); err != nil {
		return err
	}
	return d.addImage(f, def.image)
}

// 参照先が画像でなければ、描かずに警告する
func (d *document) startUse(f *frame) error {
	def := d.images.definitions.find(hrefID(d.xml.attrs), imageName)
	if def == nil {
		if f.style[propVisibility] != valueHidden {
			d.warn(WarnUse)
		}
		return nil
	}
	var x, y float64
	r := shapeReader{view: d.view, attrs: d.xml.attrs}
	placed := r.lengths(lengthAttribute{"x", d.view.width, &x}, lengthAttribute{"y", d.view.height, &y}) == nil
	if !placed || d.transform(f) != nil {
		d.warn(WarnImage)
		return nil
	}
	f.ctm = f.ctm.mul(translation(x, y))

	outer := d.xml.attrs
	defer func() { d.xml.attrs = outer }()
	if err := d.readImage(def); err != nil {
		return err
	}
	d.xml.attrs = def.attrs
	d.applyStyle(f, imageName, &f.style)
	if f.skip || f.style[propVisibility] == valueHidden {
		return nil
	}
	return d.addImage(f, def.image)
}

func (d *document) readImage(def *definition) error {
	if def.read {
		return nil
	}
	tag := xmlReader{s: d.xml.s, pos: def.pos}
	if err := tag.startTag(); err != nil {
		return err
	}
	def.image, def.read = d.loadImage(href(tag.attrs)), true
	def.attrs = tag.attrs
	return nil
}

// d.xml.attrs は image のもの
func (d *document) addImage(f *frame, loaded loadedImage) error {
	d.imageCount++
	if loaded.warning != "" {
		d.warn(loaded.warning)
	}
	img := loaded.image
	if img == nil {
		return nil
	}
	if f.entity {
		d.warn(WarnEntity)
	}
	place, visible, ok := d.imageBox(img)
	if moved := d.transform(f) == nil; !moved || !ok {
		d.warn(WarnImage)
		return nil
	}
	if f.displaced {
		d.warn(WarnCSSGeometry)
	}
	r := raster{
		image: img, place: f.ctm.mul(place), visible: visible, faint: f.opacity < seeThrough, clipped: f.clipped,
	}
	if d.content {
		d.rasters = append(d.rasters, r)
		return nil
	}
	return d.placeImage(r)
}

func (d *document) placeImage(r raster) error {
	if r.visible != nil && !d.clippable(r.image) {
		return nil
	}
	rings := r.rings()
	// 移すと全部の点を写すので、先に数を確かめる
	if rings.points() > int(d.images.points) {
		d.warn(WarnImageTooLarge)
		return nil
	}
	return d.addRaster(r, rings.move(r.place), shape{})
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
func (d *document) imageBox(img *image) (matrix, *outline.Rect, bool) {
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
		w, h = img.width, img.height
	case w < 0:
		w = h * img.width / img.height
	case h < 0:
		h = w * img.height / img.width
	default:
	}
	ratio, _ := findAttribute(d.xml.attrs, "preserveAspectRatio")
	place, visible := fit(ratio, viewport{width: img.width, height: img.height}, viewport{width: w, height: h})
	return translation(x, y).mul(place), visible, true
}

// 左上が原点の from を to に収める行列（preserveAspectRatio）と、to からはみ出すときに from の座標で見える範囲
func fit(ratio string, from, to viewport) (matrix, *outline.Rect) {
	words := strings.Fields(ratio)
	if len(words) > 0 && words[0] == "defer" { // SVG 1.1
		words = words[1:]
	}
	if len(words) == 0 {
		words = []string{"xMidYMid"}
	}
	align := words[0]
	sx, sy := to.width/from.width, to.height/from.height
	if align == paintNone {
		return scaling(sx, sy), nil
	}
	slice := len(words) > 1 && words[1] == "slice"
	scale := min(sx, sy)
	if slice {
		scale = max(sx, sy)
	}
	x := shift(to.width-from.width*scale, align, "xMin", "xMax")
	y := shift(to.height-from.height*scale, align, "YMin", "YMax")
	place := translation(x, y).mul(scaling(scale, scale))
	if !slice || scale <= 0 {
		return place, nil
	}
	return place, &outline.Rect{
		MinX: -x / scale, MinY: -y / scale, MaxX: (to.width - x) / scale, MaxY: (to.height - y) / scale,
	}
}

// 余り（はみ出すなら負）のうち、手前に置く分
func shift(rest float64, align, low, high string) float64 {
	const half = 0.5
	switch {
	case strings.Contains(align, low):
		return 0
	case strings.Contains(align, high):
		return rest
	default:
		return rest * half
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

// rings は置いた先の座標。mask に subpaths があれば、その形で切り取る
func (d *document) addRaster(r raster, rings imageRings, mask shape) error {
	if rings.points() > int(d.images.points) {
		d.warn(WarnImageTooLarge)
		return nil
	}
	common := shape{image: true, stroke: paintNone, clipped: r.clipped || mask.clipped}
	// 明るい所は白い塗りと同じく、下を切り抜く。その上に暗い所を描く
	light, dark := common, common
	light.color, light.cutout, light.faint = colorWhite, true, r.faint || mask.faint
	dark.color = colorBlack
	if err := d.addImageShape(light, rings.opaque, mask); err != nil {
		return err
	}
	return d.addImageShape(dark, rings.dark, mask)
}

func (d *document) addImageShape(s shape, rings []outline.Ring, mask shape) error {
	b := builder{ctm: scaling(1, 1), points: &d.images.points}
	for _, ring := range rings {
		b.moveTo(ring[0])
		for _, p := range ring[1:] {
			b.lineTo(p)
		}
	}
	if b.err != nil || len(b.subpaths) == 0 {
		return b.err
	}
	s.subpaths = b.subpaths
	if len(mask.subpaths) > 0 && !mask.contains(b.subpaths) {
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
