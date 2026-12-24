package svg

import "strings"

const (
	imageName   = "image"
	patternName = "pattern"
	hrefName    = "href"
)

// ほかから参照される image か pattern。入力から切り出した文字列や id の写しをこの数だけ持つと、TinyGo の GC が
// とても遅くなるので、id はハッシュにして、数だけを持つ
type definition struct {
	id    idHash
	image bool
	// 開始タグの位置
	pos int
	// slots の同じ所に入る次のもの。list の番号に 1 を足したもので、0 はなし
	next int
	// 初めて使うときに読む。何度使っても 1 回にする
	picture *picture
	pattern *pattern
}

// 組み込みの map も、数が増えると TinyGo ではとても遅い
type definitions struct {
	list  []definition
	slots []int
}

// FNV-1a。id がなければ 0
type idHash uint64

func hashID(id string) idHash {
	const (
		offset = 0xcbf29ce484222325
		prime  = 0x100000001b3
	)
	if id == "" {
		return 0
	}
	hash := idHash(offset)
	for i := range len(id) {
		hash = (hash ^ idHash(id[i])) * prime
	}
	return hash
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
		if (local == imageName || local == patternName) && id != "" {
			out.list = append(out.list, definition{id: hashID(id), image: local == imageName, pos: r.tagPos})
		}
	}
	out.slots = make([]int, len(out.list)+1)
	// 同じ id がいくつもあれば最初のものを使うので、後ろから入れる
	for i := len(out.list) - 1; i >= 0; i-- {
		e := &out.list[i]
		slot := &out.slots[e.id%idHash(len(out.slots))]
		e.next, *slot = *slot, i+1
	}
	return out
}

// なければ nil
func (d definitions) find(id idHash) *definition {
	if id == 0 || len(d.slots) == 0 {
		return nil
	}
	for i := d.slots[id%idHash(len(d.slots))]; i > 0; i = d.list[i-1].next {
		if e := &d.list[i-1]; e.id == id {
			return e
		}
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

// 同じファイルの中への参照でなければ 0
func hrefID(attrs []attribute) idHash {
	id, ok := strings.CutPrefix(href(attrs), "#")
	if !ok {
		return 0
	}
	return hashID(id)
}
