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

// 呼ばれた引数を calls に書いて code で終わるフェイクを bin に置く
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

const hookTarget = "worktree-clean-hook"

type hookJob struct {
	Run string `yaml:"run"`
}

// lefthook.yml の片付けのジョブの run を、{files} を埋めて返す
func prePushRun(t *testing.T) string {
	t.Helper()
	var conf map[string]yaml.Node
	if err := yaml.Unmarshal([]byte(readRepoFile(t, "lefthook.yml")), &conf); err != nil {
		t.Fatal(err)
	}
	var hook struct {
		Jobs []hookJob `yaml:"jobs"`
	}
	node := conf["pre-push"]
	if err := node.Decode(&hook); err != nil {
		t.Fatal(err)
	}
	var runs []string
	for _, j := range hook.Jobs {
		if strings.Contains(j.Run, hookTarget) {
			runs = append(runs, j.Run)
		}
	}
	if len(runs) != 1 {
		t.Fatalf("pre-push に片付けのジョブが 1 つでない: %q", runs)
	}
	// 無いと、push するファイルが無いときに lefthook がジョブを飛ばす
	const files = "{files}"
	if !strings.Contains(runs[0], files) {
		t.Errorf("run に %s が無い: %q", files, runs[0])
	}

	return strings.ReplaceAll(runs[0], files, "lefthook.yml")
}

func TestPrePush(t *testing.T) {
	t.Parallel()
	run := prePushRun(t)
	tests := []struct {
		name, makeCode string
	}{
		{name: "片付いた", makeCode: "0"},
		{name: "片付けが失敗した", makeCode: "2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			bin := t.TempDir()
			fakeTool(t, bin, "make", tt.makeCode)
			want := shResult{calls: "make -s -f Makefile " + hookTarget + "\n"}
			if got := sh(t, bin, bin, run); got != want {
				t.Errorf("= %+v, want %+v", got, want)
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
			got := sh(t, root, bin, "make -s "+hookTarget, "CI="+tt.ci)
			if got != (shResult{calls: tt.want}) {
				t.Errorf("= %+v, want 0, 出力なし, 呼んだもの %q", got, tt.want)
			}
		})
	}
}

// 片付く worktree の中から push しても、その worktree は残る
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
	// used2 は、名前の先頭が used と同じ、隣の worktree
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
	r.git("", "init", "-q", "--bare", r.path("remote"))
	// lefthook の代わりに、lefthook.yml の run をそのまま実行する
	hook := "#!/bin/sh\n" + prePushRun(t) + "\n"
	writeFile(t, filepath.Join(r.root(), ".git", "hooks", "pre-push"), hook, 0o700)
	link := filepath.Join(bin, "link")
	if err := os.Symlink(r.path("used"), link); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=" + os.DevNull}
	steps := []struct {
		dir, push string
		want      []string
	}{
		{dir: filepath.Join(link, "tools"), push: "new1", want: []string{"feat/used", "main"}},
		{dir: r.root(), push: "new2", want: []string{"main"}},
	}
	for _, s := range steps {
		got := sh(t, s.dir, bin, "git push -q '"+r.path("remote")+"' HEAD:refs/heads/"+s.push, env...)
		if got.code != 0 {
			t.Errorf("%s = %+v", s.push, got)
		}
		if branches := r.branches(); !slices.Equal(branches, s.want) {
			t.Errorf("%s のあとのブランチ = %q, want %q\n%s", s.push, branches, s.want, got.out)
		}
		r.git("", "ls-remote", "--exit-code", r.path("remote"), s.push)
	}
}
