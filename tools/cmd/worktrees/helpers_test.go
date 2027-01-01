package main

import (
	"bytes"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

type reply = commandtest.Reply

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
