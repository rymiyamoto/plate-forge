package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
)

// 本物の git で一時のリポジトリに worktree を作る。テストが hook の中で動いても本物のリポジトリに触れないよう、
// GIT_ で始まる環境変数を外し、手元の設定も読まない
type gitRepo struct {
	t    *testing.T
	base string
	exec command.Func
	// gh の答え
	pulls []pull
}

func newGitRepo(t *testing.T) *gitRepo {
	t.Helper()
	// macOS の一時ディレクトリはリンクの先にあり、git は解いた場所を答える
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env := append(command.WithoutGitEnv(os.Environ()),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
	r := &gitRepo{t: t, base: base, exec: command.New(env, io.Discard, io.Discard)}
	if err := os.Rename(repotest.NewRoot(t), r.root()); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(r.root(), ".gitignore"), "node_modules/\n.dev.vars\n.claude/\n", 0o600)
	r.git("", "init", "-q", "-b", "main")
	r.git("", "add", ".")
	r.git("", "commit", "-q", "-m", "init")

	return r
}

func (r *gitRepo) root() string { return filepath.Join(r.base, "repo") }

func (r *gitRepo) path(name string) string { return filepath.Join(r.base, "wt", name) }

// name が空なら最初の checkout で流す
func (r *gitRepo) git(name string, args ...string) string {
	r.t.Helper()
	dir := r.root()
	if name != "" {
		dir = r.path(name)
	}
	out, err := r.exec(r.t.Context(), command.Call{Dir: dir, Name: "git", Args: args})
	if err != nil {
		r.t.Fatal(err)
	}

	return command.TrimOutput(out)
}

// マージ済みの PR のある worktree を作る。ブランチ名は feat/<name>
func (r *gitRepo) add(name string) {
	r.t.Helper()
	r.git("", "worktree", "add", "-q", r.path(name), "-b", "feat/"+name)
	writeFile(r.t, filepath.Join(r.path(name), "a.txt"), name, 0o600)
	r.git(name, "add", ".")
	r.git(name, "commit", "-q", "-m", name)
	r.pulls = append(r.pulls, pull{
		Number: len(r.pulls) + 1, State: "MERGED", HeadRefName: "feat/" + name, HeadRefOid: r.git(name, "rev-parse", "HEAD"),
	})
}

// name の worktree の git dir を、at に最後に使ったことにする
func (r *gitRepo) age(name string, at time.Time) {
	r.t.Helper()
	dir := r.git(name, "rev-parse", "--absolute-git-dir")
	root, err := os.OpenRoot(dir)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	err = fs.WalkDir(root.FS(), ".", func(p string, _ fs.DirEntry, err error) error {
		return errors.Join(err, root.Chtimes(p, at, at))
	})
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *gitRepo) command(ctx context.Context, c command.Call) (string, error) {
	if c.Name != "gh" {
		return r.exec(ctx, c)
	}
	b, err := json.Marshal(r.pulls)

	return string(b), err
}

func (r *gitRepo) run(args ...string) result {
	r.t.Helper()

	return (&fixture{root: r.root()}).run(r.t, r.command, args...)
}

func (r *gitRepo) branches() []string {
	r.t.Helper()

	return strings.Split(r.git("", "for-each-ref", "--format=%(refname:short)", "refs/heads"), "\n")
}

type gitCase struct {
	name string
	// 空なら消える
	reason  string
	prepare func()
}

func (r *gitRepo) cases() []gitCase {
	file := func(name, rel string) func() {
		return func() { writeFile(r.t, filepath.Join(r.path(name), rel), "x", 0o600) }
	}
	const dirty = "コミットしていない変更か、追跡していないファイルがある"

	return []gitCase{
		{name: "merged", prepare: func() {}},
		{name: "rebuildable_日本語", prepare: file("rebuildable_日本語", "apps/web/node_modules/a/.env")},
		{name: "vars", reason: "作り直せるとは限らないファイルがある: apps/web/.dev.vars", prepare: file("vars", "apps/web/.dev.vars")},
		{name: "nested", reason: "作り直せるとは限らないファイルがある: .claude/worktrees/x/", prepare: func() {
			r.git("", "worktree", "add", "-q", "--detach", r.path("nested/.claude/worktrees/x"))
		}},
		{name: "changed", reason: dirty, prepare: file("changed", "a.txt")},
		{name: "untracked", reason: dirty, prepare: func() {
			// 手元の設定で隠しても見つける
			r.git("", "config", "status.showUntrackedFiles", "no")
			file("untracked", "b.txt")()
		}},
		{name: "hidden", reason: "変更を git に見せない印の付いたファイルがある: a.txt", prepare: func() {
			r.git("hidden", "update-index", "--assume-unchanged", "a.txt")
			file("hidden", "a.txt")()
		}},
		{name: "unreadable", reason: "調べられない: 無視しているファイルを読めない: " +
			"warning: could not open directory 'apps/web/node_modules/': Permission denied", prepare: func() {
			file("unreadable", "apps/web/node_modules/a")()
			r.chmod("unreadable/apps/web/node_modules", 0)
		}},
		{name: "unpushed", reason: "マージした PR（#9）と HEAD が違う", prepare: func() {
			r.git("unpushed", "commit", "-q", "--allow-empty", "-m", "x")
		}},
		{name: "locked", reason: "lock されている", prepare: func() { r.git("", "worktree", "lock", r.path("locked")) }},
		{name: "merging", reason: "git の操作の途中（MERGE_HEAD）", prepare: func() {
			r.git("merging", "merge", "-q", "--no-ff", "--no-commit", "-s", "ours", "feat/merged")
		}},
		{name: "bisecting", reason: "git の操作の途中（BISECT_LOG）", prepare: func() { r.git("bisecting", "bisect", "start") }},
	}
}

// 読めなくしたものは、テストの後片付けで消せるように戻す
func (r *gitRepo) chmod(name string, perm os.FileMode) {
	r.t.Helper()
	p := r.path(name)
	if err := os.Chmod(p, perm); err != nil {
		r.t.Fatal(err)
	}
	writable := perm | 0o700
	r.t.Cleanup(func() { _ = os.Chmod(p, writable) })
}

func (r *gitRepo) check(tt gitCase, number int, out, log string) {
	r.t.Helper()
	p, branch := r.path(tt.name), "feat/"+tt.name
	_, err := os.Stat(p)
	if tt.reason != "" {
		if want := "残す: " + p + "（" + branch + "）: " + tt.reason + "\n"; err != nil || !strings.Contains(out, want) {
			r.t.Errorf("%s: %v、出力に無い: %q", tt.name, err, want)
		}

		return
	}
	line := fmt.Sprintf("%s %s %s PR #%d\n", p, branch, r.pulls[number-1].HeadRefOid, number)
	if !os.IsNotExist(err) || !strings.Contains(out, "消した: "+line) || !strings.Contains(log, "消す: "+line) {
		r.t.Errorf("%s: %v、出力か記録に無い: %q", tt.name, err, line)
	}
}

func needLsof(t *testing.T) {
	t.Helper()
	// CI で飛ばすと、本物の git を使うテストが流れていないことに気づけない
	skip := t.Skip
	if os.Getenv("CI") != "" {
		skip = t.Fatal
	}
	if _, err := exec.LookPath("lsof"); err != nil {
		skip("lsof が無いと何も消さない: ", err)
	}
	if os.Geteuid() == 0 {
		skip("root には読めないディレクトリが無い")
	}
}

func TestCleanWithGit(t *testing.T) {
	t.Parallel()
	needLsof(t)
	r := newGitRepo(t)
	tests := r.cases()
	want := []string{"feat/recent", "main"}
	for _, tt := range tests {
		r.add(tt.name)
		tt.prepare()
		r.age(tt.name, testNow().Add(-idle))
		if tt.reason != "" {
			want = append(want, "feat/"+tt.name)
		}
	}
	r.add("recent")
	slices.Sort(want)

	all := r.branches()
	if got := r.run("check"); got.code != 0 || !slices.Equal(r.branches(), all) {
		t.Fatalf("check = %+v, ブランチ %q, want %q", got, r.branches(), all)
	}
	// check が index などの時刻を変えていれば、ここで残る
	got := r.run("clean")
	if got.code != 0 || got.errOut != "" {
		t.Errorf("clean = %+v", got)
	}
	out := strings.ReplaceAll(got.out, "{root}", r.root())
	log := readLog(t, filepath.Join(r.root(), ".git"))
	for i, tt := range tests {
		r.check(tt, i+1, out, log)
	}
	if got := r.branches(); !slices.Equal(got, want) {
		t.Errorf("残ったブランチ = %q\nwant %q", got, want)
	}
}

// 書けないディレクトリがあると git worktree remove は途中で失敗する。登録は先に消えて次からは一覧に出ないので、
// 後始末は失敗したときに出す
func TestCleanPartly(t *testing.T) {
	t.Parallel()
	needLsof(t)
	r := newGitRepo(t)
	r.add("stuck")
	writeFile(t, filepath.Join(r.path("stuck"), "apps/web/node_modules/a"), "x", 0o600)
	r.chmod("stuck/apps/web/node_modules", 0o500)
	r.age("stuck", testNow().Add(-idle))
	want := r.path("stuck") + "（feat/stuck）を消しきれなかった（残っているもの: ディレクトリ " + r.path("stuck") + "、ブランチ feat/stuck" +
		"。後始末: 要るものが無ければディレクトリを消して git worktree prune を実行する、git branch -D feat/stuck を実行する）: "
	if got := r.run("clean"); got.code != 1 || !strings.Contains(got.errOut, want) {
		t.Errorf("= %+v\nwant %q", got, want)
	}
	if got := r.branches(); !slices.Equal(got, []string{"feat/stuck", "main"}) {
		t.Errorf("ブランチ = %q", got)
	}
	if got, want := r.run("clean"), (result{out: mainKept}); got != want {
		t.Errorf("2 回目 = %+v\nwant %+v", got, want)
	}
}

// 調べたあとにブランチが動いていたら、ブランチは残す
func TestRemoveMovedBranch(t *testing.T) {
	t.Parallel()
	r := newGitRepo(t)
	r.add("moved")
	c := &cleaner{
		root: r.root(), dirs: gitDirs{common: filepath.Join(r.root(), ".git")}, now: testNow, command: r.command,
		p: discard(),
	}
	w := worktree{path: r.path("moved"), head: otherSHA, branch: "feat/moved"}
	want := w.String() + "を消しきれなかった（残っているもの: ブランチ feat/moved" +
		"。後始末: ブランチは新しいコミットが要らないと確かめてから消す）: ブランチの指すコミットが変わった"
	if err := c.remove(t.Context(), w, "x"); err == nil || err.Error() != want {
		t.Errorf("= %v\nwant %s", err, want)
	}
}

// name の worktree の files・登録・ブランチがすべて残っている
func (r *gitRepo) intact(name string, files []string) {
	r.t.Helper()
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(r.path(name), f)); err != nil {
			r.t.Errorf("中身が消えた: %v", err)
		}
	}
	if !strings.Contains(r.git("", "worktree", "list", "--porcelain"), "worktree "+r.path(name)+"\n") {
		r.t.Error("登録が消えた")
	}
	if branches := r.branches(); !slices.Contains(branches, "feat/"+name) {
		r.t.Errorf("ブランチが消えた: %q", branches)
	}
}

// 最後に確かめたあとで変わると、git が何も消さずに断る。守られたものを消す手順は出さない
func TestRemoveRefused(t *testing.T) {
	t.Parallel()
	needLsof(t)
	tests := []struct {
		name   string
		change func(r *gitRepo)
		// 残っているはずのファイル
		files []string
	}{
		{name: "追跡していないファイルができた", files: []string{"a.txt", "new.txt"}, change: func(r *gitRepo) {
			writeFile(r.t, filepath.Join(r.path("used"), "new.txt"), "x", 0o600)
		}},
		{name: "lock された", files: []string{"a.txt"}, change: func(r *gitRepo) {
			r.git("", "worktree", "lock", r.path("used"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newGitRepo(t)
			r.add("used")
			r.age("used", testNow().Add(-idle))
			cmd := func(ctx context.Context, c command.Call) (string, error) {
				if c.Detach {
					tt.change(r)
				}

				return r.command(ctx, c)
			}
			got := (&fixture{root: r.root()}).run(t, cmd, "clean")
			want := "NG " + r.path("used") + "（feat/used）を消していない（登録は残っている。次の実行で調べ直す）: fatal: "
			if got.code != 1 || !strings.HasPrefix(got.errOut, want) ||
				strings.Contains(got.errOut, "prune") || strings.Contains(got.errOut, "branch -D") {
				t.Errorf("= %+v\nwant %q", got, want)
			}
			r.intact("used", tt.files)
		})
	}
}
