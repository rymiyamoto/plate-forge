package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

const (
	nodeSmoke    = "> : /p/node packages/core/cmd/wasm/smoke.mjs bin/wasm/wasm_exec.js bin/wasm/core.wasm"
	nodeSmokeStd = "> : /p/node packages/core/cmd/wasm/smoke.mjs bin/wasm_exec-std.js bin/core-std.wasm"
)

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

func TestSmoke(t *testing.T) {
	t.Parallel()
	built := map[string]string{"bin/wasm/core.wasm": "wasm", "bin/wasm/wasm_exec.js": "js"}
	builtStd := map[string]string{"bin/core-std.wasm": "wasm", "bin/wasm_exec-std.js": "js"}
	src := map[string]string{
		"packages/core/a.go": "", "packages/core/a_test.go": "", "packages/core/go.sum": "",
		"packages/core/x/b.go": "", "packages/core/x/README.md": "", "packages/core/x/_test.go": "",
		"packages/core/x/.go": "",
	}
	const (
		stageBuilt = "成果物がある（bin/wasm/core.wasm・bin/wasm/wasm_exec.js）"
		stageFresh = "packages/core のソースより新しい"
		stageNode  = "Node で入口を確かめる"
	)
	stale := "bin/wasm/core.wasm が packages/core のソースより古い。先に make wasm を流す。新しいもの:\n      "
	tests := []struct {
		name  string
		args  []string
		tree  map[string]string
		newer map[string]time.Duration
		// 成果物と時刻を比べないとき（成果物が無いとき）は空
		artifact  string
		replies   map[string]reply
		wantCalls []string
		wantOut   string
		// 前に付く「      」を除いた、落ちた理由
		wantErr  string
		wantCode int
	}{
		{
			name: "通る", args: []string{"smoke", "-dir", "bin/wasm"}, tree: built, artifact: "bin/wasm/core.wasm",
			wantCalls: []string{nodeSmoke},
			wantOut:   ok3(1, stageBuilt) + ok3(2, stageFresh) + ok3(3, stageNode) + "OK bin/wasm/core.wasm の入口は動いた\n",
		},
		{
			name: "同じ時刻なら新しいとみなす", args: []string{"smoke", "-dir", "bin/wasm"}, tree: built, artifact: "bin/wasm/core.wasm",
			newer:     map[string]time.Duration{"packages/core/a.go": 0, "packages/core": 0},
			wantCalls: []string{nodeSmoke},
			wantOut:   ok3(1, stageBuilt) + ok3(2, stageFresh) + ok3(3, stageNode) + "OK bin/wasm/core.wasm の入口は動いた\n",
		},
		{
			name: "テストとほかのファイルは見ない", args: []string{"smoke", "-dir", "bin/wasm"}, tree: built, artifact: "bin/wasm/core.wasm",
			newer: map[string]time.Duration{
				"packages/core/a_test.go": time.Second, "packages/core/x/README.md": time.Second,
				"packages/core/x/_test.go": time.Second,
			},
			wantCalls: []string{nodeSmoke},
			wantOut:   ok3(1, stageBuilt) + ok3(2, stageFresh) + ok3(3, stageNode) + "OK bin/wasm/core.wasm の入口は動いた\n",
		},
		{
			name: "1 ナノ秒でも新しいソースがあれば古い", args: []string{"smoke", "-dir", "bin/wasm"}, tree: built,
			artifact: "bin/wasm/core.wasm", newer: map[string]time.Duration{"packages/core/x/b.go": time.Nanosecond},
			wantOut: ok3(1, stageBuilt) + ng3(2, stageFresh), wantErr: stale + "packages/core/x/b.go", wantCode: 1,
		},
		{
			name: "go.mod・go.sum・ディレクトリ・.go も数える", args: []string{"smoke", "-dir", "bin/wasm"}, tree: built,
			artifact: "bin/wasm/core.wasm",
			newer: map[string]time.Duration{
				"packages/core/go.mod": time.Second, "packages/core/go.sum": time.Second, "packages/core/x": time.Second,
				"packages/core/x/.go": time.Second,
			},
			wantOut: ok3(1, stageBuilt) + ng3(2, stageFresh),
			wantErr: stale + "packages/core/go.mod\n      packages/core/go.sum\n      packages/core/x\n" +
				"      packages/core/x/.go",
			wantCode: 1,
		},
		{
			name: "5 件までを挙げる", args: []string{"smoke", "-dir", "bin/wasm"}, tree: built, artifact: "bin/wasm/core.wasm",
			newer: map[string]time.Duration{
				"packages/core": time.Second, "packages/core/a.go": time.Second, "packages/core/go.mod": time.Second,
				"packages/core/go.sum": time.Second, "packages/core/x": time.Second,
			},
			wantOut: ok3(1, stageBuilt) + ng3(2, stageFresh),
			wantErr: stale + "packages/core\n      packages/core/a.go\n      packages/core/go.mod\n" +
				"      packages/core/go.sum\n      packages/core/x",
			wantCode: 1,
		},
		{
			name: "6 件目からは数だけ", args: []string{"smoke", "-dir", "bin/wasm"}, tree: built, artifact: "bin/wasm/core.wasm",
			newer: map[string]time.Duration{
				"packages/core": time.Second, "packages/core/a.go": time.Second, "packages/core/go.mod": time.Second,
				"packages/core/go.sum": time.Second, "packages/core/x": time.Second, "packages/core/x/.go": time.Second,
				"packages/core/x/b.go": time.Second,
			},
			wantOut: ok3(1, stageBuilt) + ng3(2, stageFresh),
			wantErr: stale + "packages/core\n      packages/core/a.go\n      packages/core/go.mod\n" +
				"      packages/core/go.sum\n      packages/core/x\n      ほか 2 件",
			wantCode: 1,
		},
		{
			name: "core.wasm が無い", args: []string{"smoke", "-dir", "bin/wasm"},
			tree:    map[string]string{"bin/wasm/wasm_exec.js": "js"},
			wantOut: ng3(1, stageBuilt), wantErr: "成果物が無い: bin/wasm/core.wasm。先に make wasm を流す", wantCode: 1,
		},
		{
			name: "wasm_exec.js が無い", args: []string{"smoke", "-dir", "bin/wasm"},
			tree:    map[string]string{"bin/wasm/core.wasm": "w"},
			wantOut: ng3(1, stageBuilt), wantErr: "成果物が無い: bin/wasm/wasm_exec.js。先に make wasm を流す", wantCode: 1,
		},
		{
			name: "core.wasm がディレクトリ", args: []string{"smoke", "-dir", "bin/wasm"},
			tree:    map[string]string{"bin/wasm/core.wasm": "dir", "bin/wasm/wasm_exec.js": "js"},
			wantOut: ng3(1, stageBuilt), wantErr: "成果物が無い: bin/wasm/core.wasm。先に make wasm を流す", wantCode: 1,
		},
		{
			name: "Node が落ちる", args: []string{"smoke", "-dir", "bin/wasm"}, tree: built, artifact: "bin/wasm/core.wasm",
			replies:   map[string]reply{nodeSmoke: {Err: commandtest.ErrExit}},
			wantCalls: []string{nodeSmoke},
			wantOut:   ok3(1, stageBuilt) + ok3(2, stageFresh) + ng3(3, stageNode), wantErr: "exit status 1", wantCode: 1,
		},
		{
			name: "web の置き場所", args: []string{"smoke", "-dir", "apps/web/public/wasm", "-node", "/n"},
			tree:     map[string]string{"apps/web/public/wasm/core.wasm": "w", "apps/web/public/wasm/wasm_exec.js": "js"},
			artifact: "apps/web/public/wasm/core.wasm",
			wantCalls: []string{
				"> : /n packages/core/cmd/wasm/smoke.mjs apps/web/public/wasm/wasm_exec.js apps/web/public/wasm/core.wasm",
			},
			wantOut: ok3(1, "成果物がある（apps/web/public/wasm/core.wasm・apps/web/public/wasm/wasm_exec.js）") +
				ok3(2, stageFresh) + ok3(3, stageNode) + "OK apps/web/public/wasm/core.wasm の入口は動いた\n",
		},
		{
			name: "Go の成果物", args: []string{"smoke-std"}, tree: builtStd, artifact: "bin/core-std.wasm",
			wantCalls: []string{nodeSmokeStd},
			wantOut: ok3(1, "成果物がある（bin/core-std.wasm・bin/wasm_exec-std.js）") + ok3(2, stageFresh) +
				ok3(3, stageNode) + "OK bin/core-std.wasm の入口は動いた\n",
		},
		{
			name: "Go の成果物が無い", args: []string{"smoke-std"}, tree: built,
			wantOut: ng3(1, "成果物がある（bin/core-std.wasm・bin/wasm_exec-std.js）"),
			wantErr: "成果物が無い: bin/core-std.wasm。先に make wasm-std を流す", wantCode: 1,
		},
		{
			name: "Go の成果物が古い", args: []string{"smoke-std"}, tree: builtStd, artifact: "bin/core-std.wasm",
			newer:   map[string]time.Duration{"packages/core/a.go": time.Second},
			wantOut: ok3(1, "成果物がある（bin/core-std.wasm・bin/wasm_exec-std.js）") + ng3(2, stageFresh),
			wantErr: "bin/core-std.wasm が packages/core のソースより古い。先に make wasm-std を流す。新しいもの:\n" +
				"      packages/core/a.go",
			wantCode: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			writeTree(t, root, src)
			writeTree(t, root, tt.tree)
			if tt.artifact != "" {
				setTimes(t, root, tt.artifact, tt.newer)
			}
			f := newFake(root, tt.replies)
			var out, errOut bytes.Buffer
			code := run(t.Context(), tt.args, testDeps(root, f), ui.New(&out, &errOut, false), &errOut)
			wantErr := ""
			if tt.wantErr != "" {
				wantErr = "      " + tt.wantErr + "\n" + stopped
			}
			if code != tt.wantCode || out.String() != tt.wantOut || errOut.String() != wantErr {
				t.Errorf("run(%q) = %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q",
					tt.args, code, out.String(), errOut.String(), tt.wantCode, tt.wantOut, wantErr)
			}
			if !slices.Equal(f.Calls(), tt.wantCalls) {
				t.Errorf("呼んだもの:\n%s\nwant:\n%s", strings.Join(f.Calls(), "\n"), strings.Join(tt.wantCalls, "\n"))
			}
		})
	}
}

// 成果物がリンクなら、リンクの先でなくリンクそのものの時刻を比べる（find -newer と同じ）
func TestNewerSourcesLink(t *testing.T) {
	t.Parallel()
	root := repotest.NewRoot(t)
	writeTree(t, root, map[string]string{"real.wasm": "w", "bin/wasm/core.wasm": "link:../../real.wasm"})
	setTimes(t, root, "packages/core/go.mod", nil)
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(root, "real.wasm"), old, old); err != nil {
		t.Fatal(err)
	}
	// リンクそのものの時刻は作った時（ソースの時刻より後）のまま
	b := &builder{root: root}
	newer, err := b.newerSources("bin/wasm/core.wasm")
	if err != nil || len(newer) != 0 {
		t.Errorf("newerSources() = %q, %v, want 無し", newer, err)
	}
	if _, err := b.newerSources("bin/gone.wasm"); err == nil || !strings.HasPrefix(err.Error(), "成果物の時刻を読めない: ") {
		t.Errorf("newerSources() = %v, want 時刻を読めない", err)
	}
}

func TestNewerSourcesUnreadable(t *testing.T) {
	t.Parallel()
	root := repotest.NewRoot(t)
	// 空のディレクトリにして、権限を戻さなくても後で消せるようにする
	writeTree(t, root, map[string]string{"bin/core-std.wasm": "w", "packages/core/x": "dir"})
	if err := os.Chmod(filepath.Join(root, "packages/core/x"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadDir(filepath.Join(root, "packages/core/x")); err == nil {
		t.Skip("権限を外しても読める（root で流している）")
	}
	_, err := (&builder{root: root}).newerSources("bin/core-std.wasm")
	if err == nil || !strings.HasPrefix(err.Error(), "packages/core を読めない: ") {
		t.Errorf("newerSources() = %v, want 読めない", err)
	}
}
