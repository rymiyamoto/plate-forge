package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

type reply = commandtest.Reply

const (
	stageLinkBin  = "置き場所にシンボリックリンクが無い（bin/wasm）"
	stageFindTG   = "TinyGo の wasm_exec.js を探す"
	stageBuildTG  = "TinyGo でビルドする（bin/wasm/core.wasm）"
	stageCopyTG   = "wasm_exec.js を写す（bin/wasm/wasm_exec.js）"
	stageLinkStd  = "置き場所にシンボリックリンクが無い（bin）"
	stageFindGo   = "Go の wasm_exec.js を探す"
	stageBuildStd = "go build で js/wasm にする（bin/core-std.wasm）"
	stageCopyStd  = "wasm_exec.js を写す（bin/wasm_exec-std.js）"
	stopped       = "NG 途中で止めた\n"
)

const (
	goVersionOut     = "go version go1.26.0 linux/amd64\n"
	tinygoVersionOut = "tinygo version 0.42.0 linux/amd64 (using go version go1.26.0 and LLVM version 22.1.4)\n"
	nodeVersionOut   = "v26.0.0\n"
)

// 既定の道具（PATH の go・tinygo・node）の版だけを答えに入れておく。フラグで渡した道具の版はテストごとに
// 答えを書き、書き忘れたら空の出力になって版の確かめで落ちるようにする
func newFake(root string, replies map[string]reply) *commandtest.Fake {
	all := map[string]reply{
		": /p/go version":     {Out: goVersionOut},
		": /p/tinygo version": {Out: tinygoVersionOut},
		": /p/node --version": {Out: nodeVersionOut},
	}
	maps.Copy(all, replies)

	return &commandtest.Fake{Root: root, Replies: all}
}

// 道具を決めたら手順の前に版を確かめるので、呼ぶものの先頭にそれを足す。道具はフラグで渡したものか既定のもの
func withVersion(args, calls []string) []string {
	tool := map[string]struct{ flag, name, version string }{
		"build":     {flag: "-tinygo", name: "/p/tinygo", version: "version"},
		"build-std": {flag: "-go", name: "/p/go", version: "version"},
		"smoke":     {flag: "-node", name: "/p/node", version: "--version"},
		"smoke-std": {flag: "-node", name: "/p/node", version: "--version"},
	}[args[0]]
	if i := slices.Index(args, tool.flag); i >= 0 {
		tool.name, _ = commandtest.LookPath(args[i+1])
	}

	return append([]string{": " + tool.name + " " + tool.version}, calls...)
}

func testDeps(root string, f *commandtest.Fake) deps {
	return deps{
		getwd:    func() (string, error) { return filepath.Join(root, "tools"), nil },
		home:     "/home/u",
		lookPath: commandtest.LookPath,
		command:  f.Command,
	}
}

type result struct {
	code        int
	out, errOut string
	calls       []string
}

func runIn(t *testing.T, root string, args []string, replies map[string]reply) result {
	t.Helper()
	f := newFake(root, replies)
	var out, errOut bytes.Buffer
	code := run(t.Context(), args, testDeps(root, f), ui.New(&out, &errOut, false), &errOut)

	return result{code: code, out: out.String(), errOut: errOut.String(), calls: f.Calls()}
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

// 成果物の置き場所（bin・apps）の下だけを並べる
func outputs(t *testing.T, root string) []string {
	t.Helper()
	var got []string
	for _, e := range listTree(t, root) {
		if strings.HasPrefix(e, "bin") || strings.HasPrefix(e, "apps") {
			got = append(got, e)
		}
	}

	return got
}

// 木を作る。中身が "dir" ならディレクトリ、"link:<先>" ならシンボリックリンク、ほかはその中身のファイル
func writeTree(t *testing.T, root string, tree map[string]string) {
	t.Helper()
	for name, content := range tree {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		var err error
		switch {
		case content == "dir":
			err = os.MkdirAll(p, 0o750)
		case strings.HasPrefix(content, "link:"):
			err = os.Symlink(strings.TrimPrefix(content, "link:"), p)
		default:
			err = os.WriteFile(p, []byte(content), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// root の下のファイルとディレクトリを「名前=中身」か「名前/」で並べる。リンクは「名前@」
func listTree(t *testing.T, root string) []string {
	t.Helper()
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dir.Close() })
	var got []string
	err = fs.WalkDir(dir.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case p == ".":
		case d.Type()&fs.ModeSymlink != 0:
			got = append(got, p+"@")
		case d.IsDir():
			got = append(got, p+"/")
		default:
			b, err := dir.ReadFile(p)
			if err != nil {
				return fmt.Errorf("読めない: %w", err)
			}
			got = append(got, p+"="+string(b))
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return got
}

func ok3(i int, title string) string { return fmt.Sprintf("[%d/3] OK %s\n", i, title) }

func ng3(i int, title string) string { return fmt.Sprintf("[%d/3] NG %s\n", i, title) }

// packages/core の下のすべてと成果物の時刻を決める。newer に挙げたものだけを成果物より新しくする
func setTimes(t *testing.T, root string, artifact string, newer map[string]time.Duration) {
	t.Helper()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var all []string
	err := filepath.WalkDir(filepath.Join(root, "packages", "core"), func(p string, _ fs.DirEntry, err error) error {
		all = append(all, p)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range all {
		if err := os.Chtimes(p, base, base); err != nil {
			t.Fatal(err)
		}
	}
	for name, d := range newer {
		at := base.Add(time.Hour + d)
		if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(name)), at, at); err != nil {
			t.Fatal(err)
		}
	}
	at := base.Add(time.Hour)
	if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(artifact)), at, at); err != nil {
		t.Fatal(err)
	}
}
