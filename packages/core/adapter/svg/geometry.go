package svg

import (
	"slices"
	"strings"
)

// style に書いた変換・位置・寸法は属性に勝つが、読まない。絵が変わりうるものがあれば真
func ignoredGeometry(local string, attrs []attribute) bool {
	css, ok := findAttribute(attrs, styleName)
	if !ok {
		return false
	}
	_, transformed := findAttribute(attrs, attrTransform)
	transforms := strings.Fields("transform translate rotate scale")
	names := slices.Concat(transforms, sizeProperties(local))
	// 同じ名前は後に書いたものが勝つ
	ignored := make([]bool, len(names))
	eachDeclaration(css, func(name, value string) {
		i := slices.Index(names, name)
		value = strings.Trim(value, spaces)
		if i < 0 || value == "" {
			return
		}
		none := i < len(transforms) && lower(value) == paintNone
		// transform:none も、属性の transform を打ち消すなら絵が変わる
		ignored[i] = !none || (name == attrTransform && transformed)
	})
	return slices.Contains(ignored, true)
}

// svg の width・height は書き出しによくあり、絵の形を変えないので含めない
func sizeProperties(local string) []string {
	for _, line := range [...]string{
		"path d",
		"rect x y width height rx ry",
		"circle cx cy r",
		"ellipse cx cy rx ry",
		"image x y width height",
	} {
		if names := strings.Fields(line); names[0] == local {
			return names[1:]
		}
	}
	return nil
}

// 初期値の原点のままなら偽
func movedOrigin(attrs []attribute) bool {
	const property = "transform-origin"
	origin, _ := findAttribute(attrs, property)
	if css, ok := findAttribute(attrs, styleName); ok {
		eachDeclaration(css, func(name, value string) {
			if name == property {
				origin = value
			}
		})
	}
	// 切り出した文字列を並べて持つと、TinyGo の GC がその数だけ入力の先頭までたどり、長い値では終わらなくなる
	for v := range strings.FieldsSeq(origin) {
		if n, err := parseLength(v, 1); err != nil || n != 0 {
			return true
		}
	}
	return false
}
