package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

// Makefile と 2 つの go.mod だけを置いた最上位を作る
func newRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, f := range []string{"Makefile", "packages/core/go.mod", "tools/go.mod"} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

type reply struct {
	out string
	err error
}

// 呼ばれたものを「場所: 環境 コマンド」の形で並べて覚える偽物。流すものは先頭に「> 」を付ける。
// 答えは replies から引き、無ければ空の出力で成功にする
type fakeCommand struct {
	mu      sync.Mutex
	root    string
	replies map[string]reply
	calls   []string
}

func (f *fakeCommand) command(_ context.Context, c command.Call) (string, error) {
	dir := strings.TrimPrefix(strings.TrimPrefix(c.Dir, f.root), "/")
	key := strings.Join(append(append([]string{dir + ":"}, c.Env...), c.String()), " ")
	if c.Stream {
		key = "> " + key
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, key)
	r := f.replies[key]

	return r.out, r.err
}

// PATH 上の名前は /p/ の下で見つかったことにする
func fakeLookPath(name string) (string, error) {
	if strings.HasPrefix(name, "/") {
		return name, nil
	}
	if name == "missing" {
		return "", errNotFound
	}

	return "/p/" + name, nil
}

var (
	errNotFound = errors.New("not found")
	errExit     = errors.New("exit status 1")
)

func testDeps(root string, f *fakeCommand) deps {
	return deps{
		getwd:    func() (string, error) { return filepath.Join(root, "tools"), nil },
		home:     "/home/u",
		lookPath: fakeLookPath,
		command:  f.command,
	}
}
