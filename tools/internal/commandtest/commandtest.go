// tools/cmd の道具のテストで、go・golangci-lint・tinygo・node を起こす代わりに使う偽物
// （net/http/httptest と同じく、テストのための部品を別のパッケージに置く）
package commandtest

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExit     = errors.New("exit status 1")
)

type Reply struct {
	Out string
	Err error
}

// 呼ばれたものを「場所: 環境 コマンド」の形で並べて覚える（引数の中の Root は {root} にする）。
// 流すもの（Stream）は先頭に「> 」を付ける。答えは Replies から引く
type Fake struct {
	Root    string
	Replies map[string]Reply
	// Replies に無いときの答え（版の確かめのように、どのテストでも同じもの）。nil なら空の出力で成功にする
	Fallback func(c command.Call) Reply

	mu    sync.Mutex
	calls []string
}

func (f *Fake) Command(_ context.Context, c command.Call) (string, error) {
	dir := strings.TrimPrefix(strings.TrimPrefix(c.Dir, f.Root), "/")
	key := strings.Join(append(append([]string{dir + ":"}, c.Env...), c.String()), " ")
	key = strings.ReplaceAll(key, f.Root, "{root}")
	if c.Stream {
		key = "> " + key
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, key)
	r, ok := f.Replies[key]
	if !ok && f.Fallback != nil {
		r = f.Fallback(c)
	}

	return r.Out, r.Err
}

func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

// PATH 上の名前は /p/ の下で見つかったことにする。「missing」だけは見つからない
func LookPath(name string) (string, error) {
	if strings.HasPrefix(name, "/") {
		return name, nil
	}
	if name == "missing" {
		return "", ErrNotFound
	}

	return "/p/" + name, nil
}
