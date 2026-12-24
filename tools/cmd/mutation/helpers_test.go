package main

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

type reply = commandtest.Reply

const (
	goVersion    = ": /p/go version"
	goVersionOut = "go version go1.26.0 linux/amd64\n"
	// 一時の場所は最上位の下の tmp に作るので、呼んだものの中では {root}/tmp になる
	tmpEnv     = "TMPDIR={root}/tmp/t"
	gomuBin    = "{root}/tmp/bin/gomu"
	installKey = "> : GOENV=off GOSUMDB=sum.golang.org GONOSUMDB= GOPRIVATE= GOINSECURE= GOFLAGS= " +
		"GOBIN={root}/tmp/bin " + tmpEnv + " /p/go install " + gomuPackage
	goFlagsKey   = ": /p/go env GOFLAGS"
	testCoreKey  = "> packages/core: " + testEnvKey + " /p/go test ./..."
	testToolsKey = "> tools: " + testEnvKey + " /p/go test ./..."
	testFlags    = `-timeout=20s "-exec=sh '{root}/tmp/limit'"`
	testEnvKey   = tmpEnv + " GOFLAGS=" + testFlags + quotePathEnv
	gomuEnvKey   = tmpEnv + " GOFLAGS=" + testFlags + " -failfast" + quotePathEnv
	quotePathEnv = " GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.quotePath GIT_CONFIG_VALUE_0=false"
	gomuRunArgs  = " run . --ci-mode --threshold 85 --workers 4 --output text"
)

// 手順が 5 つのときに、gomu の前の手順がすべて通った出力
const preparedOut = "[1/5] OK " + installTitle + "\n[2/5] OK " + testTitle + "\n[3/5] OK " + scopeTitle + "\n"

// rel で gomu をかけるときの呼び出し
func gomuKey(rel string, flags string) string {
	dir := rel
	if rel == "." {
		dir = ""
	}

	return "> " + dir + ": " + gomuEnvKey + " " + gomuBin + gomuRunArgs + flags
}

// 呼ばれたあとにファイルを書くなど、偽物の答えの後で起こすこと
type effect func(t *testing.T, root string)

// 偽物の go install が一時の場所に gomu を置く
func installEffect(t *testing.T, root string) {
	t.Helper()
	writeFile(t, filepath.Join(root, "tmp", "bin", "gomu"), "", 0o700)
}

const okReport = `{"files":{"a":{"filePath":"a.go","totalMutants":1,"killedMutants":1,"notViable":0}}}`

// gomu が rel に text のレポートと、どのファイルも通る json のレポートを書く
func reportEffect(rel, text string) effect {
	return func(t *testing.T, root string) {
		t.Helper()
		writeFile(t, filepath.Join(root, rel, textReportFile), text, 0o600)
		writeFile(t, filepath.Join(root, rel, jsonReportFile), okReport, 0o600)
	}
}

func writeFile(t *testing.T, p, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	t       *testing.T
	root    string
	fake    *commandtest.Fake
	effects map[string]effect
	env     map[string]string
	// この呼び出しを答えたあとに cancel を呼ぶ（止められたことにする）
	cancelAt string
	cancel   context.CancelFunc
	// 変異が無くてよいファイル
	noMutants []string
}

// rel で対象の抜けを確かめるときの dry-run の呼び出し
func scopeKey(rel string) string {
	return rel + ": " + gomuEnvKey + " " + gomuBin + " run . --dry-run " + notIncremental
}

// どちらのモジュールも a.go だけが対象だと答える
const scopeOut = "a.go (1 mutants)\n\nTotal: 1 mutant(s) across 1 file(s)\n"

// 既定の go の版と、対象の抜けの確かめの答えだけを入れておく
func newFixture(t *testing.T, replies map[string]reply, effects map[string]effect) *fixture {
	t.Helper()
	root := repotest.NewRoot(t)
	all := map[string]reply{
		goVersion: {Out: goVersionOut}, scopeKey("packages/core"): {Out: scopeOut}, scopeKey("tools"): {Out: scopeOut},
	}
	maps.Copy(all, replies)

	return &fixture{
		t: t, root: root, fake: &commandtest.Fake{Root: root, Replies: all}, effects: effects, env: map[string]string{},
	}
}

// 答えは偽物が覚えた呼び出しから引く（偽物の答えと同じもの）
func (f *fixture) command(ctx context.Context, c command.Call) (string, error) {
	_, _ = f.fake.Command(ctx, c)
	calls := f.fake.Calls()
	key := calls[len(calls)-1]
	if e := f.effects[key]; e != nil {
		e(f.t, f.root)
	}
	if key == f.cancelAt {
		f.cancel()
	}
	r := f.fake.Replies[key]

	return r.Out, r.Err
}

func (f *fixture) deps() deps {
	return deps{
		getwd:    func() (string, error) { return filepath.Join(f.root, "tools"), nil },
		getenv:   func(k string) string { return f.env[k] },
		home:     "/home/u",
		lookPath: commandtest.LookPath,
		command:  f.command,
		mkdirTemp: func(string, string) (string, error) {
			p := filepath.Join(f.root, "tmp")

			return p, os.Mkdir(p, 0o700)
		},
		noMutants: f.noMutants,
	}
}

type result struct {
	code        int
	out, errOut string
	calls       []string
}

func (f *fixture) run(args ...string) result {
	f.t.Helper()

	return f.runWith(f.command, args...)
}

func (f *fixture) runWith(c command.Func, args ...string) result {
	f.t.Helper()
	d := f.deps()
	d.command = c
	var out, errOut bytes.Buffer
	code := run(f.context(), args, d, ui.New(&out, &errOut, false), &out, &errOut)

	return result{code: code, out: out.String(), errOut: errOut.String(), calls: f.fake.Calls()}
}

// cancelAt の呼び出しで取り消される ctx
func (f *fixture) context() context.Context {
	ctx, cancel := context.WithCancel(f.t.Context())
	f.t.Cleanup(cancel)
	f.cancel = cancel

	return ctx
}

// 一時の場所を作ったあとの runner（withTemp を通さずに手順を 1 つずつ確かめる）
func (f *fixture) runner() (*runner, *bytes.Buffer) {
	f.t.Helper()
	var out bytes.Buffer
	r, err := newRunner(f.t.Context(), f.deps(), ui.New(&out, &out, false), &out, "all", "go")
	if err != nil {
		f.t.Fatal(err)
	}
	r.tmp = filepath.Join(f.root, "tmp")
	r.gomu = filepath.Join(r.tmp, "bin", "gomu")
	r.goFlags = strings.ReplaceAll(testFlags, "{root}", f.root)
	if err := os.MkdirAll(r.tmpDir(r.tmp), 0o700); err != nil {
		f.t.Fatal(err)
	}

	return r, &out
}

func checkList(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n%s\nwant:\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
