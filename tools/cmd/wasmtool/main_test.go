package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

func TestRunArgs(t *testing.T) {
	t.Parallel()
	const usage = usageLine
	tests := []struct {
		name     string
		args     []string
		getwdErr bool
		notRoot  bool
		wantCode int
		// 出力の始まり
		wantOut string
	}{
		{name: "引数なし", wantCode: 2, wantOut: usage},
		{name: "知らない処理", args: []string{"wasm"}, wantCode: 2, wantOut: "知らない処理: wasm\n" + usage},
		{name: "フラグが先", args: []string{"-dir", "bin/wasm", "build"}, wantCode: 2, wantOut: "知らない処理: -dir\n" + usage},
		{name: "使い方", args: []string{"build", "-h"}, wantCode: 0, wantOut: usage + "  -dir string\n"},
		{name: "知らないフラグ", args: []string{"build", "-x"}, wantCode: 2, wantOut: "flag provided but not defined: -x\n" + usage},
		{
			name: "build-std は -dir を取らない", args: []string{"build-std", "-dir", "bin/wasm"}, wantCode: 2,
			wantOut: "flag provided but not defined: -dir\n" + usage,
		},
		{
			name: "build は -go を取らない", args: []string{"build", "-go", "go", "-dir", "bin/wasm"}, wantCode: 2,
			wantOut: "flag provided but not defined: -go\n" + usage,
		},
		{
			name: "smoke は -tinygo を取らない", args: []string{"smoke", "-tinygo", "x", "-dir", "bin/wasm"}, wantCode: 2,
			wantOut: "flag provided but not defined: -tinygo\n" + usage,
		},
		{
			name: "clean は道具を取らない", args: []string{"clean", "-node", "node", "-dir", "bin/wasm"}, wantCode: 2,
			wantOut: "flag provided but not defined: -node\n" + usage,
		},
		{
			name: "size は道具を取らない", args: []string{"size", "-node", "node", "-dir", "bin/wasm"}, wantCode: 2,
			wantOut: "flag provided but not defined: -node\n" + usage,
		},
		{
			name: "size も -dir が要る", args: []string{"size"}, wantCode: 2,
			wantOut: "-dir は bin/wasm か apps/web/public/wasm: \"\"\n",
		},
		{name: "引数は取らない", args: []string{"smoke-std", "a"}, wantCode: 2, wantOut: usage},
		{name: "空の引数も取らない", args: []string{"clean", "-dir", "bin/wasm", ""}, wantCode: 2, wantOut: usage},
		{name: "-dir が無い", args: []string{"build"}, wantCode: 2, wantOut: "-dir は bin/wasm か apps/web/public/wasm: \"\"\n"},
		{
			name: "-dir が bin", args: []string{"clean", "-dir", "bin"}, wantCode: 2,
			wantOut: "-dir は bin/wasm か apps/web/public/wasm: \"bin\"\n",
		},
		{
			name: "-dir の後ろに /", args: []string{"smoke", "-dir", "bin/wasm/"}, wantCode: 2,
			wantOut: "-dir は bin/wasm か apps/web/public/wasm: \"bin/wasm/\"\n",
		},
		{
			name: "-dir が上の階層", args: []string{"clean", "-dir", "../bin/wasm"}, wantCode: 2,
			wantOut: "-dir は bin/wasm か apps/web/public/wasm: \"../bin/wasm\"\n",
		},
		{name: "今いる場所を読めない", args: []string{"build-std"}, getwdErr: true, wantCode: 1,
			wantOut: "NG 今いるディレクトリを読めない: not found\n"},
		{name: "最上位でない", args: []string{"smoke-std"}, notRoot: true, wantCode: 1,
			wantOut: "NG 最上位を決められない: リポジトリの最上位で実行する（make -C <repo>）: "},
		{name: "道具が見つからない", args: []string{"smoke-std", "-node", "missing"}, wantCode: 1,
			wantOut: "NG NODE: 見つからない: missing: not found\n"},
		{name: "道具が空", args: []string{"build", "-dir", "bin/wasm", "-tinygo", ""}, wantCode: 1, wantOut: "NG TINYGO: 空\n"},
		{name: "go が相対パス", args: []string{"build-std", "-go", "./go"}, wantCode: 1,
			wantOut: "NG GO: 流す場所がリポジトリの最上位と違うので、絶対パスか PATH 上のコマンド名で渡す: ./go\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			f := newFake(root, nil)
			d := testDeps(root, f)
			if tt.getwdErr {
				d.getwd = func() (string, error) { return "", commandtest.ErrNotFound }
			}
			if tt.notRoot {
				d.getwd = func() (string, error) { return root, nil }
			}
			var out bytes.Buffer
			code := run(t.Context(), tt.args, d, ui.New(&out, &out, false), &out)
			if code != tt.wantCode || !strings.HasPrefix(out.String(), tt.wantOut) || len(f.Calls()) != 0 {
				t.Errorf("run(%q) = %d, %q（%d 回呼んだ）, want %d で %q で始まる", tt.args, code, out.String(),
					len(f.Calls()), tt.wantCode, tt.wantOut)
			}
		})
	}
}

// /dev/null は文字デバイスなので端末として扱われる。端末でないほうの一時ファイルに書かれたものを見る
func TestCLI(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		args           []string
		terminalStdout bool
		wantCode       int
		want           string
	}{
		{name: "標準エラーだけが端末なら飾らない", args: []string{"prog", "clean", "-dir", "bin/wasm"}, want: "[1/3] OK "},
		{name: "標準出力だけが端末なら飾らない", args: []string{"prog", "smoke-std", "-node", ""}, terminalStdout: true,
			wantCode: 1, want: "NG NODE: 空\n"},
		{name: "最初の引数はプログラムの名前", args: []string{"prog", "-h"}, terminalStdout: true, wantCode: 2,
			want: "知らない処理: -h\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			terminal, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = terminal.Close() })
			plain, err := os.CreateTemp(t.TempDir(), "out")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = plain.Close() })
			stdout, stderr := plain, terminal
			if tt.terminalStdout {
				stdout, stderr = terminal, plain
			}
			code := cli(t.Context(), tt.args, stdout, stderr, func(string) string { return "" },
				testDeps(root, newFake(root, nil)))
			if _, err = plain.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(plain)
			if err != nil {
				t.Fatal(err)
			}
			if code != tt.wantCode || !strings.HasPrefix(string(got), tt.want) {
				t.Errorf("cli(%q) = %d, %q, want %d で %q で始まる", tt.args, code, got, tt.wantCode, tt.want)
			}
		})
	}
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

// 道具を決めたら、手順の前に版の出力の形を確かめる（GO=true のようなものを通さない）
func TestToolVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		args    []string
		replies map[string]reply
		wantErr string
	}{
		{
			name: "TINYGO に go を渡した", args: []string{"build", "-dir", "bin/wasm", "-tinygo", "go"},
			wantErr: "NG TINYGO: 版の出力の形が違う: /p/go version: \"go version go1.26.0 linux/amd64\"\n",
		},
		{
			name: "GO が何も出さない", args: []string{"build-std", "-go", "true"},
			replies: map[string]reply{": /p/true version": {}},
			wantErr: "NG GO: 版の出力の形が違う: /p/true version: \"\"\n",
		},
		{
			name: "NODE が動かない", args: []string{"smoke-std"},
			replies: map[string]reply{": /p/node --version": {Err: commandtest.ErrExit}},
			wantErr: "NG NODE: 版を読めない: exit status 1\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			got := runIn(t, root, tt.args, tt.replies)
			if got.code != 1 || got.out != "" || got.errOut != tt.wantErr {
				t.Errorf("run(%q) = %d, %q, %q, want 1, %q", tt.args, got.code, got.out, got.errOut, tt.wantErr)
			}
			checkList(t, "呼んだもの", got.calls, withVersion(tt.args, nil))
		})
	}
}
