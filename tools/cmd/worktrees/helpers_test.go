package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

type reply = commandtest.Reply

const (
	mainKept = "残す: {root}（main）: 最初の checkout\n"
	wtKept   = mainKept + "残す: {root}/wt（feat/a）: "
	wtLine   = "{root}/wt feat/a " + sha + " PR #7\n"
	stamp    = "2026-12-28T12:00:00Z "
)

const (
	sha      = "1111111111111111111111111111111111111111"
	otherSHA = "2222222222222222222222222222222222222222"

	gitKey     = "git --no-optional-locks "
	dirsArgs   = gitKey + "rev-parse --path-format=absolute --git-dir --git-common-dir"
	rootDirs   = ": " + dirsArgs
	listKey    = ": " + gitKey + "worktree list --porcelain -z"
	dirsKey    = "wt: " + dirsArgs
	statusKey  = "wt: " + gitKey + "status --porcelain -z --untracked-files=all --ignore-submodules=none"
	trackedKey = "wt: " + gitKey + "ls-files -v -z"
	ignoredKey = "wt: " + gitKey + "ls-files --others --ignored --exclude-standard -z"
	ghKey      = ": GH_REPO= GH_PROMPT_DISABLED=1 gh pr list --head feat/a --state all --limit 100 " +
		"--json number,state,headRefName,headRefOid,isCrossRepository"
	processKey = "wt: sh -c " + cwdScript
	removeKey  = ": sh -c " + removeScript + " sh {root}/wt feat/a " + sha
	refKey     = ": " + gitKey + "rev-parse --verify refs/heads/feat/a"
	// 調べるためのシェル（10）と lsof（11）、別の場所にいるプロセス（12）
	processOut = "10\np10\nR1\nfcwd\nn/r/wt\np11\nR10\nfcwd\nn/r/wt\np12\nR1\nfcwd\nn/r\nstatus 0\n"

	mainItem = "worktree {root}\x00HEAD " + otherSHA + "\x00branch refs/heads/main\x00\x00"
	wtItem   = "worktree {root}/wt\x00HEAD " + sha + "\x00branch refs/heads/feat/a\x00"
	mergedPR = `{"number":7,"state":"MERGED","headRefName":"feat/a","headRefOid":"` + sha + `"}`
)

func testNow() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }

func writeFile(t *testing.T, p, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

func setTime(t *testing.T, p string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

// 消してよい worktree が 1 つだけある状態を作り、replies で答えの一部を差し替える（{root} は最上位）
type fixture struct {
	root, gitDir string
	fake         *commandtest.Fake
}

func newFixture(t *testing.T, replies map[string]reply) *fixture {
	t.Helper()
	root := repotest.NewRoot(t)
	common := filepath.Join(root, ".git")
	gitDir := filepath.Join(common, "worktrees", "wt")
	for _, name := range []string{"HEAD", "index", "logs/HEAD"} {
		p := filepath.Join(gitDir, name)
		writeFile(t, p, "", 0o600)
		setTime(t, p, testNow().Add(-idle))
	}
	all := map[string]reply{
		rootDirs:   {Out: "{root}/.git\n{root}/.git\n"},
		listKey:    {Out: mainItem + wtItem + "\x00"},
		dirsKey:    {Out: "{root}/.git/worktrees/wt\n{root}/.git\n"},
		trackedKey: {Out: "H a.go\x00H b.go\x00"},
		ghKey:      {Out: "[" + mergedPR + "]"},
		processKey: {Out: processOut},
		refKey:     {Err: commandtest.ErrExit},
	}
	maps.Copy(all, replies)
	for k, r := range all {
		r.Out = string(bytes.ReplaceAll([]byte(r.Out), []byte("{root}"), []byte(root)))
		all[k] = r
	}

	return &fixture{root: root, gitDir: gitDir, fake: &commandtest.Fake{Root: root, Replies: all}}
}

type result struct {
	code        int
	out, errOut string
}

func (f *fixture) run(t *testing.T, cmd command.Func, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	d := deps{
		getwd:   func() (string, error) { return filepath.Join(f.root, "tools"), nil },
		now:     testNow,
		command: cmd,
	}
	code := run(t.Context(), args, d, ui.New(&out, &errOut, false), &out, &errOut)
	short := func(b bytes.Buffer) string {
		return string(bytes.ReplaceAll(b.Bytes(), []byte(f.root), []byte("{root}")))
	}

	return result{code: code, out: short(out), errOut: short(errOut)}
}

func readLog(t *testing.T, common string) string {
	t.Helper()
	b, err := fs.ReadFile(os.DirFS(common), logFile)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	return string(b)
}

func discard() *ui.Printer { return ui.New(io.Discard, io.Discard, false) }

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
