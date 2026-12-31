package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

func discard() *ui.Printer { return ui.New(io.Discard, io.Discard, false) }

func TestParseWorktrees(t *testing.T) {
	t.Parallel()
	out := "worktree /r\x00bare\x00\x00" +
		"worktree /a b\nc\x00HEAD 1\x00branch refs/heads/feat/a\x00\x00" +
		"worktree /d\x00HEAD 2\x00detached\x00\x00" +
		"worktree /l\x00HEAD 3\x00branch refs/heads/l\x00locked 理由\x00\x00" +
		"worktree /p\x00HEAD 4\x00branch refs/heads/p\x00prunable gitdir file points to non-existent location\x00\x00"
	want := []worktree{
		{path: "/r", main: true},
		{path: "/a b\nc", head: "1", branch: "feat/a"},
		{path: "/d", head: "2"},
		{path: "/l", head: "3", branch: "l", locked: true},
		{path: "/p", head: "4", branch: "p", prunable: true},
	}
	if got := parseWorktrees(out); !slices.Equal(got, want) {
		t.Errorf("= %+v\nwant %+v", got, want)
	}
	if got := parseWorktrees("HEAD 1\x00"); got != nil {
		t.Errorf("worktree の前の項目 = %+v", got)
	}
}

func TestListedReason(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		w    worktree
		want string
	}{
		{name: "調べる", w: worktree{branch: "a"}},
		{name: "最初の checkout", w: worktree{branch: "a", main: true}, want: "最初の checkout"},
		{name: "lock", w: worktree{branch: "a", locked: true}, want: "lock されている"},
		{
			name: "ディレクトリが無い", w: worktree{branch: "a", prunable: true},
			want: "ディレクトリが無い（git worktree prune で一覧から消せる）",
		},
		{name: "detached", w: worktree{}, want: "ブランチを指していない"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := listedReason(tt.w); got != tt.want {
				t.Errorf("= %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPrunableReason(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	left := ".git が無く、中身だけが残っている。要るものが無ければ " + dir + " を消し、git worktree prune"
	tests := []struct {
		name string
		w    worktree
		want string
	}{
		{name: "無い", w: worktree{path: dir + "/x"}, want: "ディレクトリが無い（git worktree prune で一覧から消せる）"},
		{name: "残っている", w: worktree{path: dir, branch: "a"}, want: left + " を実行する。ブランチ a は、コミットがマージ済みか push 済みかを確かめてから消す"},
		{name: "detached が残っている", w: worktree{path: dir}, want: left + " を実行する"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := prunableReason(tt.w); got != tt.want {
				t.Errorf("= %q, want %q", got, tt.want)
			}
		})
	}
}

func TestProcessInside(t *testing.T) {
	t.Parallel()
	entry := func(pid, parent, cwd string) string { return "p" + pid + "\nR" + parent + "\nfcwd\nn" + cwd + "\n" }
	self := entry("10", "1", `/r/w a\nb`)
	const noLsof, noBase = "使っているプロセスを読めない（lsof が無い・動かないなど）: ", "調べる場所が出力に無い"
	tests := []struct {
		name, out, status string
		want, wantErr     string
	}{
		{name: "いない", out: self, status: "0"},
		{name: "同じ場所", out: self + entry("20", "1", `/r/w a\nb`), status: "0", want: "20"},
		{name: "下", out: entry("20", "1", `/r/w a\nb/c`) + self, status: "0", want: "20"},
		{name: "名前の前だけが同じ隣", out: self + entry("20", "1", `/r/w a\nb2`), status: "0"},
		{name: "上", out: self + entry("20", "1", "/r"), status: "0"},
		{name: "調べるための子と孫", out: self + entry("11", "10", `/r/w a\nb`) + entry("12", "11", `/r/w a\nb`), status: "0"},
		{name: "一部を読めない", out: self + entry("20", "1", `/r/w a\nb`), status: "1", want: "20"},
		{name: "途中で落ちた", out: self, status: "2", wantErr: noLsof + "status 2"},
		{name: "手本が無い", out: entry("20", "1", "/r"), status: "0", wantErr: noLsof + noBase},
		{name: "手本の場所を読めない", out: "p10\nR1\nfcwd\n", status: "1", wantErr: noLsof + noBase},
		{name: "プロセスの前の項目", out: "n/x\n" + self, status: "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := processInside("10\n" + tt.out + "status " + tt.status + "\n")
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if got != tt.want || gotErr != tt.wantErr {
				t.Errorf("= %q, %q, want %q, %q", got, gotErr, tt.want, tt.wantErr)
			}
		})
	}
}

func TestMerged(t *testing.T) {
	t.Parallel()
	w := worktree{branch: "feat/a", head: sha}
	ok := pull{Number: 7, State: "MERGED", HeadRefName: "feat/a", HeadRefOid: sha}
	with := func(change func(*pull)) pull {
		p := ok
		change(&p)

		return p
	}
	open := with(func(p *pull) { p.Number, p.State = 8, "OPEN" })
	moved := with(func(p *pull) { p.Number, p.HeadRefOid = 6, otherSHA })
	const none = "マージ済みの PR が無い"
	tests := []struct {
		name       string
		list       []pull
		want       int
		wantReason string
	}{
		{name: "マージ済み", list: []pull{ok}, want: 7},
		{name: "無い", wantReason: none},
		{name: "閉じただけ", list: []pull{with(func(p *pull) { p.State = "CLOSED" })}, wantReason: none},
		{name: "fork からの PR", list: []pull{with(func(p *pull) { p.IsCrossRepository = true })}, wantReason: none},
		{name: "別のブランチ", list: []pull{with(func(p *pull) { p.HeadRefName = "feat/ab" })}, wantReason: none},
		{name: "SHA が違う", list: []pull{moved}, wantReason: "マージした PR（#6）と HEAD が違う"},
		{name: "前の PR は SHA が違う", list: []pull{ok, moved}, want: 7},
		{name: "開いている PR もある", list: []pull{ok, open}, wantReason: "開いている PR がある（#8）"},
		{name: "開いている PR が先", list: []pull{open, ok}, wantReason: "開いている PR がある（#8）"},
		{name: "別のブランチの開いている PR", list: []pull{ok, with(func(p *pull) {
			p.HeadRefName, p.State = "feat/ab", "OPEN"
		})}, want: 7},
		{name: "上限の 1 つ前", list: slices.Repeat([]pull{ok}, 99), want: 7},
		{
			name: "上限ちょうど", list: slices.Repeat([]pull{ok}, 100),
			wantReason: "同じブランチ名の PR が多すぎて、すべてを調べられない",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, reason := merged(tt.list, w); got != tt.want || reason != tt.wantReason {
				t.Errorf("= %d, %q, want %d, %q", got, reason, tt.want, tt.wantReason)
			}
		})
	}
}

func TestRebuildable(t *testing.T) {
	t.Parallel()
	tests := map[string]bool{
		"bin/wasm/core.wasm":                    true,
		"bin/trial-print/stand.stl":             false,
		"x/bin/wasm/core.wasm":                  false,
		"apps/web/public/wasm/wasm_exec.js":     true,
		"apps/web/public/a.wasm":                false,
		"apps/web/.cloudflare/output/a":         true,
		"apps/web/.cloudflare/types/index.d.ts": true,
		"apps/web/.cloudflare/state/v3/d1/a":    false,
		"apps/web/reports/a":                    true,
		"apps/web/.stryker-tmp/a":               true,
		"apps/web/test-results/a":               true,
		"apps/web/playwright-report/a":          true,
		"apps/web/blob-report/a":                true,
		"apps/web/node_modules/a/.env":          true,
		"apps/web/node_modules/a/":              false,
		"node_modules/a":                        false,
		"apps/.DS_Store":                        true,
		"packages/core/.gomu_history.json":      true,
		"mutation-report.txt":                   true,
		"tools/mutation-report.json":            true,
		"apps/web/.dev.vars":                    false,
		".env":                                  false,
		".env.local":                            false,
		"mise.local.toml":                       false,
		".claude/worktrees/a/":                  false,
		"debug.log":                             false,
	}
	for file, want := range tests {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			if got := rebuildable(file); got != want {
				t.Errorf("= %t, want %t", got, want)
			}
		})
	}
}

func TestUsage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{name: "引数なし", code: exitUsage, want: usageLine},
		{name: "知らない処理", args: []string{"remove"}, code: exitUsage, want: "知らない処理: remove\n" + usageLine},
		{name: "余分な引数", args: []string{"clean", "a"}, code: exitUsage, want: usageLine},
		{
			name: "知らないフラグ", args: []string{"check", "-force"}, code: exitUsage,
			want: "flag provided but not defined: -force\n",
		},
		{name: "ヘルプ", args: []string{"clean", "-h"}, want: usageLine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, nil)
			got := f.run(t, f.fake.Command, tt.args...)
			if got.code != tt.code || !strings.HasPrefix(got.errOut, tt.want) || len(f.fake.Calls()) != 0 {
				t.Errorf("= %+v, 呼んだもの %q\nwant %d, %q", got, f.fake.Calls(), tt.code, tt.want)
			}
		})
	}
}

func TestCLIRoot(t *testing.T) {
	t.Parallel()
	errWd := errors.New("wd")
	root := repotest.NewRoot(t)
	tests := []struct {
		name  string
		getwd func() (string, error)
		want  string
	}{
		{name: "場所を読めない", getwd: func() (string, error) { return "", errWd }, want: "NG 今いるディレクトリを読めない: wd\n"},
		{
			name: "最上位でない", getwd: func() (string, error) { return root, nil },
			want: fmt.Sprintf("NG 最上位を決められない: リポジトリの最上位で実行する（make -C <repo>）: %s\n", filepath.Dir(root)),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			errOut, err := os.Create(filepath.Join(t.TempDir(), "err"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = errOut.Close() }()
			f := newFixture(t, nil)
			d := deps{getwd: tt.getwd, now: testNow, command: f.fake.Command}
			code := cli(t.Context(), []string{"worktrees", "clean"}, errOut, errOut, os.Getenv, d)
			got, err := os.ReadFile(errOut.Name())
			if err != nil {
				t.Fatal(err)
			}
			if code != 1 || string(got) != tt.want {
				t.Errorf("= %d, %q, want 1, %q", code, got, tt.want)
			}
		})
	}
}
