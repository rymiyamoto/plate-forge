package svg

import (
	"cmp"
	"slices"
	"sort"
	"strings"
)

const (
	imageName   = "image"
	patternName = "pattern"
	hrefName    = "href"
)

// ほかから参照される image か pattern
type definition struct {
	id    string
	local string
	// 開始タグの位置
	pos int
	// 初めて使うときに読む。何度使っても、中身の読み取りと復号は 1 回にする
	read  bool
	attrs []attribute
	image loadedImage
	// pattern の中身が画像 1 枚なら、その画像
	raster *raster
	// pattern の中身がない
	empty bool
}

type definitions struct {
	list []definition
	// id の順に並べた、list の番号。list を並べ替えると、WASM がその型の並べ替えの分だけ増える
	order []int
}

// 参照は、参照される側より先に書かれることも多いので、先に集めておく
func define(s string) definitions {
	// 画像がなければ、もう 1 度読む手間をかけない
	if !strings.Contains(s, imageName) {
		return definitions{}
	}
	var out definitions
	r := xmlReader{s: s}
	for {
		ev, err := r.next()
		// 誤りは、図形を読むときにもう一度見つかって報告される
		if err != nil || ev == eventEOF {
			break
		}
		if ev == eventEnd {
			continue
		}
		local := r.name[strings.IndexByte(r.name, ':')+1:]
		id, _ := findAttribute(r.attrs, "id")
		if (local == imageName || local == patternName) && id != "" && len(id) <= maxIDBytes {
			// 切り出した文字列を並べて持つと、TinyGo の GC がその数だけ入力の先頭までたどる
			out.order = append(out.order, len(out.list))
			out.list = append(out.list, definition{id: strings.Clone(id), local: local, pos: r.tagPos})
		}
	}
	// 同じ id がいくつもあれば、最初のものを使う
	slices.SortFunc(out.order, func(i, j int) int {
		return cmp.Or(strings.Compare(out.list[i].id, out.list[j].id), cmp.Compare(i, j))
	})
	return out
}

// なければ nil
func (d definitions) find(id, local string) *definition {
	i := sort.Search(len(d.order), func(i int) bool { return d.list[d.order[i]].id >= id })
	if i == len(d.order) {
		return nil
	}
	if e := &d.list[d.order[i]]; e.id == id && e.local == local {
		return e
	}
	return nil
}

// xlink の接頭辞は何でもよい
func href(attrs []attribute) string {
	if v, ok := findAttribute(attrs, hrefName); ok {
		return strings.Trim(v, spaces)
	}
	for _, a := range attrs {
		if strings.HasSuffix(a.name, ":"+hrefName) {
			return strings.Trim(a.value, spaces)
		}
	}
	return ""
}

// 同じファイルの中への参照でなければ空
func hrefID(attrs []attribute) string {
	id, ok := strings.CutPrefix(href(attrs), "#")
	if !ok {
		return ""
	}
	return id
}
