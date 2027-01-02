package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
)

func TestClean(t *testing.T) {
	t.Parallel()
	const (
		stageLink   = "置き場所にシンボリックリンクが無い（bin/wasm・bin）"
		stageRemove = "成果物を消す"
		stageRmdir  = "空になった置き場所を消す（bin/wasm・bin）"
		cleaned     = "OK WASM の成果物を消した\n"
	)
	all := map[string]string{
		"bin/core-std.wasm": "w", "bin/wasm_exec-std.js": "js", "bin/wasm_exec-std.js.tmp": "t",
		"bin/wasm/core.wasm": "w", "bin/wasm/wasm_exec.js": "js", "bin/wasm/wasm_exec.js.tmp": "t",
		"bin/core-gc.wasm": "w", "bin/wasm_exec-gc.js": "js", "bin/wasm_exec-gc.js.tmp": "t",
		"bin/tinygo-gc/src/a.go": "link:../../../packages/core/go.mod",
	}
	tests := []struct {
		name string
		dir  string
		tree map[string]string
		// 消したあとに残る成果物の置き場所の中身
		wantFiles []string
		wantOut   string
		// 前に付く「      」を除いた、落ちた理由の始まり
		wantErr string
	}{
		{
			name: "すべて消して空の置き場所も消す", dir: "bin/wasm", tree: all,
			wantOut: ok3(1, stageLink) + ok3(2, stageRemove) + ok3(3, stageRmdir) + cleaned,
		},
		{name: "何も無くても通る", dir: "bin/wasm", wantOut: ok3(1, stageLink) + ok3(2, stageRemove) + ok3(3, stageRmdir) + cleaned},
		{
			name: "ほかのファイルがある置き場所は残す", dir: "bin/wasm",
			tree:      map[string]string{"bin/wasm/core.wasm": "w", "bin/keep": "k"},
			wantFiles: []string{"bin/", "bin/keep=k"},
			wantOut:   ok3(1, stageLink) + ok3(2, stageRemove) + ok3(3, stageRmdir) + cleaned,
		},
		{
			name: "web の置き場所の上は消さない", dir: "apps/web/public/wasm",
			tree: map[string]string{
				"apps/web/public/wasm/core.wasm": "w", "apps/web/public/wasm/wasm_exec.js": "js", "bin/wasm/core.wasm": "w",
			},
			wantFiles: []string{"apps/", "apps/web/", "apps/web/public/", "bin/", "bin/wasm/", "bin/wasm/core.wasm=w"},
			wantOut: ok3(1, "置き場所にシンボリックリンクが無い（apps/web/public/wasm・bin）") + ok3(2, stageRemove) +
				ok3(3, "空になった置き場所を消す（apps/web/public/wasm・bin）") + cleaned,
		},
		{
			name: "置き場所がファイルなら止める", dir: "apps/web/public/wasm",
			tree:      map[string]string{"apps/web/public/wasm": "x", "bin/core-std.wasm": "w"},
			wantFiles: []string{"apps/", "apps/web/", "apps/web/public/", "apps/web/public/wasm=x", "bin/"},
			wantOut:   ok3(1, "置き場所にシンボリックリンクが無い（apps/web/public/wasm・bin）") + ng3(2, stageRemove),
			wantErr:   "消すものを確かめられない: ",
		},
		{
			name: "bin がリンク", dir: "bin/wasm", tree: map[string]string{"bin": "link:elsewhere", "elsewhere/core-std.wasm": "w"},
			wantFiles: []string{"bin@"},
			wantOut:   ng3(1, stageLink), wantErr: "bin がシンボリックリンクなので止める",
		},
		{
			name: "web の置き場所を消すときも bin のリンクで止める", dir: "apps/web/public/wasm",
			tree:      map[string]string{"bin": "link:elsewhere", "elsewhere/core-std.wasm": "w"},
			wantFiles: []string{"bin@"},
			wantOut:   ng3(1, "置き場所にシンボリックリンクが無い（apps/web/public/wasm・bin）"),
			wantErr:   "bin がシンボリックリンクなので止める",
		},
		{
			name: "置き場所がリンク", dir: "bin/wasm",
			tree:      map[string]string{"bin/wasm": "link:../elsewhere", "elsewhere/core.wasm": "w"},
			wantFiles: []string{"bin/", "bin/wasm@"},
			wantOut:   ng3(1, stageLink), wantErr: "bin/wasm がシンボリックリンクなので止める",
		},
		{
			name: "web の置き場所がリンクなら bin も消さない", dir: "apps/web/public/wasm",
			tree: map[string]string{
				"apps/web/public": "link:../../elsewhere", "elsewhere": "dir", "bin/core-std.wasm": "w",
			},
			wantFiles: []string{"apps/", "apps/web/", "apps/web/public@", "bin/", "bin/core-std.wasm=w"},
			wantOut:   ng3(1, "置き場所にシンボリックリンクが無い（apps/web/public/wasm・bin）"),
			wantErr:   "apps/web/public がシンボリックリンクなので止める",
		},
		{
			name: "成果物の名前のディレクトリは消さず、ほかは消す", dir: "bin/wasm",
			tree:      map[string]string{"bin/wasm/core.wasm": "dir", "bin/core-std.wasm": "w"},
			wantFiles: []string{"bin/", "bin/wasm/", "bin/wasm/core.wasm/"},
			wantOut:   ok3(1, stageLink) + ng3(2, stageRemove),
			wantErr:   "{root}/bin/wasm/core.wasm はファイルでなくディレクトリなので消さない",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			writeTree(t, root, tt.tree)
			got := runIn(t, root, []string{"clean", "-dir", tt.dir}, nil)
			wantCode := 0
			if tt.wantErr != "" {
				wantCode = 1
			}
			checkStages(t, got, wantCode, tt.wantOut, strings.ReplaceAll(tt.wantErr, "{root}", root))
			checkList(t, "clean が起動したもの", got.calls, nil)
			checkList(t, "残ったもの", outputs(t, root), tt.wantFiles)
		})
	}
}

// [ -d ] と同じくリンクの先を見て、ディレクトリでなければ何もしない
func TestRemoveEmptyDir(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		tree map[string]string
		// 消そうとする場所。空なら bin
		rel     string
		want    []string
		wantErr string
	}{
		{name: "無い", want: nil},
		{
			name: "途中がファイル", tree: map[string]string{"bin": "x"}, rel: "bin/wasm", want: []string{"bin=x"},
			wantErr: "置き場所を確かめられない: ",
		},
		{name: "空", tree: map[string]string{"bin": "dir"}, want: nil},
		{name: "中にある", tree: map[string]string{"bin/.keep": ""}, want: []string{"bin/", "bin/.keep="}},
		{name: "ファイル", tree: map[string]string{"bin": "x"}, want: []string{"bin=x"}},
		{name: "ファイルへのリンク", tree: map[string]string{"bin": "link:f", "f": "x"}, want: []string{"bin@", "f=x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeTree(t, root, tt.tree)
			rel := tt.rel
			if rel == "" {
				rel = "bin"
			}
			err := (&builder{root: root}).removeEmptyDir(rel)
			if got := errString(err); !strings.HasPrefix(got, tt.wantErr) || (got == "") != (tt.wantErr == "") {
				t.Errorf("removeEmptyDir() = %q, want %q で始まる", got, tt.wantErr)
			}
			if got := listTree(t, root); !slices.Equal(got, tt.want) {
				t.Errorf("残ったもの = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRemoveEmptyDirUnreadable(t *testing.T) {
	t.Parallel()
	root := repotest.NewRoot(t)
	writeTree(t, root, map[string]string{"bin": "dir"})
	if err := os.Chmod(filepath.Join(root, "bin"), 0); err != nil {
		t.Fatal(err)
	}
	// 空のまま残るので、権限を戻さなくても後で消せる
	if _, err := os.ReadDir(filepath.Join(root, "bin")); err == nil {
		t.Skip("権限を外しても読める（root で実行している）")
	}
	err := (&builder{root: root}).removeEmptyDir("bin")
	if err == nil || !strings.HasPrefix(err.Error(), "置き場所を読めない: ") {
		t.Errorf("removeEmptyDir() = %v, want 読めない", err)
	}
}
