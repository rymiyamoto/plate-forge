package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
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

// 呼ばれたものを「場所: 環境 コマンド」の形で並べて覚える偽物（引数の中の最上位は {root} にする）。
// 流すものは先頭に「> 」を付ける。
// 答えは replies から引き、無ければ空の出力で成功にする
type fakeCommand struct {
	mu      sync.Mutex
	root    string
	replies map[string]reply
	calls   []string
	// 呼ばれたときに走らせる。TinyGo や go が成果物を書くのを真似る
	effects map[string]func()
}

func (f *fakeCommand) command(_ context.Context, c command.Call) (string, error) {
	dir := strings.TrimPrefix(strings.TrimPrefix(c.Dir, f.root), "/")
	key := strings.Join(append(append([]string{dir + ":"}, c.Env...), c.String()), " ")
	key = strings.ReplaceAll(key, f.root, "{root}")
	if c.Stream {
		key = "> " + key
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, key)
	if e, ok := f.effects[key]; ok {
		e()
	}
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

type result struct {
	code        int
	out, errOut string
	calls       []string
}

func runIn(t *testing.T, root string, args []string, replies map[string]reply) result {
	t.Helper()
	f := &fakeCommand{root: root, replies: replies}
	var out, errOut bytes.Buffer
	code := run(t.Context(), args, testDeps(root, f), ui.New(&out, &errOut, false), &errOut)

	return result{code: code, out: out.String(), errOut: errOut.String(), calls: f.calls}
}

// 手順で止まったときは、理由の始まり（前の字下げを除く）と「途中で止めた」で終わることを見る。
// 通ったときは標準エラーに何も書かない
func checkStages(t *testing.T, got result, wantCode int, wantOut, wantErr string) {
	t.Helper()
	okErr := got.errOut == ""
	if wantCode != 0 {
		okErr = strings.HasPrefix(got.errOut, "      "+wantErr) && strings.HasSuffix(got.errOut, stopped)
	}
	if got.code != wantCode || got.out != wantOut || !okErr {
		t.Errorf("= %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q で始まる", got.code, got.out, got.errOut, wantCode, wantOut, wantErr)
	}
}

func checkList(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n%s\nwant:\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
