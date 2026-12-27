package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
)

const repoRoot = "../../.."

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(os.DirFS(repoRoot), name)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// 呼ばれた引数を calls に書いて code で終わる偽物を bin に置く
func fakeTool(t *testing.T, bin, name, code string) {
	t.Helper()
	writeFile(t, filepath.Join(bin, name), "#!/bin/sh\necho \""+name+" $*\" >>\"$CALLS\"\nexit "+code+"\n", 0o700)
}

type shResult struct {
	code       int
	out, calls string
}

func sh(t *testing.T, dir, bin, script string, env ...string) shResult {
	t.Helper()
	const log = "calls"
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", script)
	cmd.Dir = dir
	cmd.Env = append(command.WithoutGitEnv(os.Environ()),
		"PATH="+bin+":/usr/bin:/bin", "CALLS="+filepath.Join(bin, log), "CI=", "MAKEFLAGS=")
	cmd.Env = append(cmd.Env, env...)
	b, err := cmd.CombinedOutput()
	if exit := new(exec.ExitError); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	c, err := fs.ReadFile(os.DirFS(bin), log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	return shResult{code: cmd.ProcessState.ExitCode(), out: string(b), calls: string(c)}
}

type hookJob struct {
	Run string `yaml:"run"`
}

func postCheckoutRun(t *testing.T) string {
	t.Helper()
	var conf map[string]yaml.Node
	if err := yaml.Unmarshal([]byte(readRepoFile(t, "lefthook.yml")), &conf); err != nil {
		t.Fatal(err)
	}
	var hook struct {
		Jobs []hookJob `yaml:"jobs"`
	}
	node := conf["post-checkout"]
	if err := node.Decode(&hook); err != nil {
		t.Fatal(err)
	}
	if len(hook.Jobs) != 1 {
		t.Fatalf("post-checkout のジョブが 1 つでない: %+v", hook)
	}

	return hook.Jobs[0].Run
}

func TestPostCheckout(t *testing.T) {
	t.Parallel()
	run := postCheckoutRun(t)
	zero := strings.Repeat("0", len(sha))
	const called = "make -s -f Makefile worktree-clean-hook\n"
	tests := []struct {
		name, prev, flag, makeCode string
		want                       string
	}{
		{name: "worktree add", prev: zero, flag: "1", makeCode: "0", want: called},
		{name: "片付けが失敗した", prev: zero, flag: "1", makeCode: "2", want: called},
		{name: "SHA-256 のリポジトリ", prev: strings.Repeat("0", 64), flag: "1", makeCode: "0", want: called},
		{name: "switch", prev: "10" + zero[2:], flag: "1", makeCode: "0"},
		{name: "ファイルを戻す", prev: zero, flag: "0", makeCode: "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			bin := t.TempDir()
			fakeTool(t, bin, "make", tt.makeCode)
			script := strings.NewReplacer("{1}", tt.prev, "{2}", sha, "{3}", tt.flag).Replace(run)
			if got := sh(t, bin, bin, script); got != (shResult{calls: tt.want}) {
				t.Errorf("= %+v, want 0, 出力なし, 呼んだもの %q", got, tt.want)
			}
		})
	}
}

// 片付けを始めずに黙って終わるとき
func TestHookTargetSkips(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, ci, goCode string
		want             string
	}{
		{name: "CI", ci: "true", goCode: "0"},
		{name: "go を動かせない", goCode: "1", want: "go version\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			writeFile(t, filepath.Join(root, "Makefile"), readRepoFile(t, "Makefile"), 0o600)
			bin := t.TempDir()
			fakeTool(t, bin, "go", tt.goCode)
			got := sh(t, root, bin, "make -s worktree-clean-hook", "CI="+tt.ci)
			if got != (shResult{calls: tt.want}) {
				t.Errorf("= %+v, want 0, 出力なし, 呼んだもの %q", got, tt.want)
			}
		})
	}
}

// 片付く worktree の中のシェルから git worktree add しても、そのシェルのいる worktree は残る
func TestHookFromLinkedWorktree(t *testing.T) {
	t.Parallel()
	needLsof(t)
	r := newGitRepo(t)
	if err := os.CopyFS(filepath.Join(r.root(), "tools2"), os.DirFS(filepath.Join(repoRoot, "tools"))); err != nil {
		t.Fatal(err)
	}
	r.git("", "rm", "-rq", "tools")
	if err := os.Rename(filepath.Join(r.root(), "tools2"), filepath.Join(r.root(), "tools")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(r.root(), "Makefile"), readRepoFile(t, "Makefile"), 0o600)
	r.git("", "add", ".")
	r.git("", "commit", "-q", "-m", "tools")
	// used2 は、名前の前だけが同じ隣
	for _, name := range []string{"used", "used2"} {
		r.add(name)
		r.age(name, time.Now().Add(-idle))
	}
	bin := t.TempDir()
	pulls, err := json.Marshal(r.pulls)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(bin, "gh"), "#!/bin/sh\ncat <<'E'\n"+string(pulls)+"\nE\n", 0o700)
	// lefthook の代わりに、lefthook.yml の run をそのまま流す
	run := strings.NewReplacer("'", `"`, "{1}", "$1", "{2}", "$2", "{3}", "$3").Replace(postCheckoutRun(t))
	writeFile(t, filepath.Join(r.root(), ".git", "hooks", "post-checkout"), "#!/bin/sh\n"+run+"\n", 0o700)
	link := filepath.Join(bin, "link")
	if err := os.Symlink(r.path("used"), link); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=" + os.DevNull}
	steps := []struct {
		dir, add string
		want     []string
	}{
		{dir: filepath.Join(link, "tools"), add: "new1", want: []string{"feat/used", "main", "new1"}},
		{dir: r.root(), add: "new2", want: []string{"main", "new1", "new2"}},
	}
	for _, s := range steps {
		got := sh(t, s.dir, bin, "git worktree add -q '"+r.path(s.add)+"' -b "+s.add+"; echo $?", env...)
		if !strings.HasSuffix(got.out, "0\n") {
			t.Errorf("%s = %+v", s.add, got)
		}
		if branches := r.branches(); !slices.Equal(branches, s.want) {
			t.Errorf("%s のあとのブランチ = %q, want %q\n%s", s.add, branches, s.want, got.out)
		}
	}
}
