package main

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

// このパッケージから見たリポジトリの最上位
const repoRoot = "../../.."

// 検査が読むファイルを、本物のリポジトリから一時ディレクトリへ写して git に載せる。
// tool-pin.sh も本物を使うので、1 回ごとに数百のプロセスを起こす。壊し方ごとの確かめは各検査のテストに任せ、
// ここでは git・tool-pin.sh とつないだときだけ見えるものに絞る
func copyRepo(t *testing.T, edit func(t *testing.T, dir *os.Root)) string {
	t.Helper()
	src, err := os.OpenRoot(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	workflows, err := fs.Glob(src.FS(), ".github/workflows/*.yml")
	if err != nil || len(workflows) == 0 {
		t.Fatalf("workflow を探せない: %v", err)
	}
	names := append([]string{
		"mise.toml", "mise.lock", ".node-version", "Makefile", "lefthook.yml",
		"packages/core/go.mod", "tools/go.mod", ".github/scripts/tool-pin.sh",
	}, workflows...)
	dir := t.TempDir()
	dst, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dst.Close() })
	for _, n := range names {
		b, err := src.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, dst, n, string(b))
	}
	if edit != nil {
		edit(t, dst)
	}
	git(t, dir, "init", "-q")
	git(t, dir, "add", "-A")

	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	// 手元の除外の設定（core.excludesFile など）で写したファイルが載らないことの無いようにする
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, dir *os.Root, name, content string) {
	t.Helper()
	if err := dir.MkdirAll(path.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := dir.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func replaceIn(name, old, replacement string) func(t *testing.T, dir *os.Root) {
	return func(t *testing.T, dir *os.Root) {
		t.Helper()
		b, err := dir.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), old) {
			t.Fatalf("%s に %q が無い", name, old)
		}
		writeFile(t, dir, name, strings.Replace(string(b), old, replacement, 1))
	}
}

func addFile(name, content string) func(t *testing.T, dir *os.Root) {
	return func(t *testing.T, dir *os.Root) {
		t.Helper()
		writeFile(t, dir, name, content)
	}
}

func TestRun(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		edit func(t *testing.T, dir *os.Root)
		// 最上位からの相対で、検査を流す場所
		sub      string
		wantCode int
		wantOut  string
	}{
		{name: "今のリポジトリは通る", wantCode: 0, wantOut: "OK mise.toml・mise.lock と CI の道具の入れ方は揃っている"},
		{name: "下の階層から流しても最上位を見る", sub: "tools", wantCode: 0, wantOut: "[6/6] OK lefthook の設定ファイル"},
		{
			name:     "mise.lock の checksum を変える",
			edit:     replaceIn("mise.lock", "sha256:6646f0fca41f", "sha256:6646f0fca41"),
			wantCode: 1, wantOut: "の checksum が sha256:<64 桁> でない",
		},
		{
			name:     "mise.lock の URL のホストを変える",
			edit:     replaceIn("mise.lock", "https://dl.google.com/go/", "https://example.com/go/"),
			wantCode: 1, wantOut: "の URL が決まった形でない",
		},
		{
			name:     "mise.toml の版と mise.lock が合わない",
			edit:     replaceIn("mise.toml", "jq = \"1.8.2\"", "jq = \"1.8.3\""),
			wantCode: 1, wantOut: "mise.lock の jq 1.8.2 が mise.toml の 1.8.3 と合わない",
		},
		{
			name:     "lefthook-local.yml をコミットする",
			edit:     addFile("lefthook-local.yml", "min_version: 0.1.0\n"),
			wantCode: 1, wantOut: "[6/6] NG lefthook の設定ファイル",
		},
		{
			name: ".node-version が無い",
			edit: func(t *testing.T, dir *os.Root) {
				t.Helper()
				if err := dir.Remove(".node-version"); err != nil {
					t.Fatal(err)
				}
			},
			wantCode: 1, wantOut: "NG mise.toml・mise.lock・.node-version が無い",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := copyRepo(t, tt.edit)
			var out bytes.Buffer
			code := run(t.Context(), nil, filepath.Join(dir, tt.sub), ui.New(&out, &out, false), &out)
			if code != tt.wantCode || !strings.Contains(out.String(), tt.wantOut) {
				t.Errorf("run() = %d, want %d で %q を含む\n%s", code, tt.wantCode, tt.wantOut, out.String())
			}
		})
	}
}

func TestRunArgs(t *testing.T) {
	t.Parallel()
	notRepo := t.TempDir()
	tests := []struct {
		name     string
		args     []string
		dir      string
		wantCode int
		wantOut  string
	}{
		{
			name: "使い方", args: []string{"-h"}, dir: notRepo,
			wantCode: 0, wantOut: "使い方: go -C tools run ./cmd/check-mise-versions",
		},
		{name: "知らないフラグ", args: []string{"-x"}, dir: notRepo, wantCode: 2, wantOut: "flag provided but not defined: -x"},
		{name: "引数は取らない", args: []string{"a"}, dir: notRepo, wantCode: 2, wantOut: "使い方:"},
		{name: "git の作業ツリーの外", dir: notRepo, wantCode: 1, wantOut: "NG git の作業ツリーの中で動かす"},
		{name: "無いディレクトリ", dir: filepath.Join(notRepo, "none"), wantCode: 1, wantOut: "NG git の作業ツリーの中で動かす"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			code := run(context.Background(), tt.args, tt.dir, ui.New(&out, &out, false), &out)
			if code != tt.wantCode || !strings.Contains(out.String(), tt.wantOut) {
				t.Errorf("run(%q) = %d, want %d で %q を含む\n%s", tt.args, code, tt.wantCode, tt.wantOut, out.String())
			}
		})
	}
}
