package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

type reply = commandtest.Reply

const (
	revParse = ": git rev-parse --verify --quiet --end-of-options main^{commit}"
	lsBase   = ": git ls-tree -r -z --name-only abc"
	lsHead   = ": git ls-tree -r -z --name-only HEAD"
	lsTree   = ": git ls-tree -r -z HEAD"
	diffKey  = ": git diff -z --no-renames --name-only abc HEAD"
	renKey   = ": git diff -z --raw --no-abbrev -M90% --diff-filter=R abc HEAD"
)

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

// 本物の gomu と同じく、流した場所の下のすべてか --base-sha からの差分のファイルを対象にする偽物
type fakeGomu struct {
	t    *testing.T
	root string
	// 最上位からのパスごとの変異の数
	mutants map[string]int
	// 流すときだけ黙って飛ばすファイル
	skip string
	// 最上位から差分だけを流すときに、対象から外れるファイル
	lostAtRoot string
	// 生き残らせる変異の数
	survived map[string]int
	// 流したファイルごとの回数
	ran map[string]int
	// dry-run と流すのを落とす
	dryErr, runErr error
	// 流す直前に起こすこと
	beforeRun func()
}

func (g *fakeGomu) targets(ctx context.Context, c command.Call) []string {
	g.t.Helper()
	i := slices.Index(c.Args, "--base-sha")
	if i < 0 {
		return slices.DeleteFunc(slices.Sorted(maps.Keys(g.mutants)), func(name string) bool {
			return !strings.HasPrefix(filepath.Join(g.root, filepath.FromSlash(name)), c.Dir+"/")
		})
	}
	if _, err := os.Stat(filepath.Join(c.Dir, historyFile)); err == nil {
		return nil
	}
	out, err := command.New(gitEnv(), nil, nil)(ctx, command.Call{
		Dir: g.root, Name: "git", Args: []string{"diff", "--name-only", c.Args[i+1], "HEAD"},
	})
	if err != nil {
		g.t.Fatal(err)
	}

	return slices.DeleteFunc(strings.Split(out, "\n"), func(name string) bool { return name == g.lostAtRoot })
}

func (g *fakeGomu) command(ctx context.Context, c command.Call) (string, error) {
	g.t.Helper()
	names := slices.DeleteFunc(g.targets(ctx, c), func(name string) bool { return g.mutants[name] == 0 })
	if slices.Contains(c.Args, "--dry-run") {
		return g.dryRun(c.Dir, names), g.dryErr
	}
	if g.beforeRun != nil {
		g.beforeRun()
	}
	files := map[string]fileScore{}
	for _, name := range names {
		if name == g.skip {
			continue
		}
		p, n, none := filepath.Join(g.root, filepath.FromSlash(name)), g.mutants[name], 0
		killed := n - g.survived[name]
		files[p] = fileScore{FilePath: p, TotalMutants: &n, KilledMutants: &killed, NotViable: &none}
		g.ran[name]++
	}
	report, err := json.Marshal(map[string]any{"files": files})
	if err != nil {
		g.t.Fatal(err)
	}
	writeFile(g.t, filepath.Join(c.Dir, textReportFile), "report\n", 0o600)
	writeFile(g.t, filepath.Join(c.Dir, jsonReportFile), string(report), 0o600)

	return "", g.runErr
}

func (g *fakeGomu) dryRun(dir string, names []string) string {
	g.t.Helper()
	var table strings.Builder
	sum := 0
	for _, name := range names {
		rel, err := filepath.Rel(dir, filepath.Join(g.root, filepath.FromSlash(name)))
		if err != nil {
			g.t.Fatal(err)
		}
		_, _ = fmt.Fprintf(&table, "\n%s (%d mutants)\n", rel, g.mutants[name])
		sum += g.mutants[name]
	}
	_, _ = fmt.Fprintf(&table, "\nTotal: %d mutant(s) across %d file(s)\n", sum, len(names))

	return table.String()
}

// git は本物で、gomu は g で、ほかは f で起こす
func (g *fakeGomu) mixed(f *fixture) command.Func {
	mixed := mixedCommand(command.New(gitEnv(), nil, nil), f)

	return func(ctx context.Context, c command.Call) (string, error) {
		if filepath.Base(c.Name) != "gomu" {
			return mixed(ctx, c)
		}
		// 外れるファイルの確かめは一時の場所の木で流すので、そこも同じ中身として答える
		if rel, ok := strings.CutPrefix(c.Dir, filepath.Join(f.root, "tmp")+"/"); ok {
			_, dir, _ := strings.Cut(rel, "/")
			c.Dir = filepath.Join(f.root, dir)

			return (&fakeGomu{t: g.t, root: g.root, mutants: g.mutants}).command(ctx, c)
		}

		return g.command(ctx, c)
	}
}

func shardFixture(t *testing.T, head map[string]string) (*fixture, *fakeGomu, string) {
	t.Helper()
	f := newFixture(t, nil, nil)
	git(t, f.root, "init", "-q")
	base := commit(t, f.root, withMods(map[string]string{
		"packages/core/a.go": "package x\n", "packages/core/b/b.go": "package b\n", "packages/core/none.go": "package x\n",
		"tools/c.go": "package y\n", "tools/d/d.go": "package d\n", "tools/d/d_test.go": "package d\n",
	}))
	commit(t, f.root, head)
	f.noMutants = []string{"packages/core/none.go"}

	return f, &fakeGomu{t: t, root: f.root, ran: map[string]int{}, mutants: map[string]int{
		"packages/core/a.go": 5, "packages/core/b/b.go": 3, "packages/core/none.go": 0, "tools/c.go": 4, "tools/d/d.go": 1,
	}}, base
}

// git を本物で流す。手元の設定（diff.renames など）が効かないようにする
func gitEnv() []string {
	return append(command.WithoutGitEnv(os.Environ()),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@example.com", "GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@example.com")
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}

	return strings.TrimSpace(string(out))
}

// files を書いて（空の中身は消して）コミットし、そのコミットを返す
func commit(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if files[name] == "" {
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}

			continue
		}
		writeFile(t, p, files[name], 0o600)
	}
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "x")

	return git(t, root, "rev-parse", "HEAD")
}

// 1 ファイルのレポート
func fileJSON(path string, total, killed, notViable int) string {
	return `{"filePath":"` + path + `","totalMutants":` + strconv.Itoa(total) +
		`,"killedMutants":` + strconv.Itoa(killed) + `,"notViable":` + strconv.Itoa(notViable) + `}`
}

func reportJSON(files ...string) string {
	entries := make([]string, len(files))
	for i, f := range files {
		entries[i] = `"k` + strconv.Itoa(i) + `":` + f
	}

	return `{"totalMutants":1,"files":{` + strings.Join(entries, ",") + `}}`
}

func symlink(t *testing.T, target, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
}

// tree の d で流す dry-run の呼び出しと、その答え。gomu に足すフラグは空か --include-generated
func dry(tree, d, flag string, files ...string) (string, reply) {
	dir := "tmp/" + tree
	if d != "." {
		dir += "/" + d
	}
	key := strings.TrimSuffix(dir+": "+gomuEnvKey+" "+gomuBin+" run . --dry-run --incremental=false "+flag, " ")
	out := make([]string, 0, 1+3*len(files))
	out = append(out, "Dry run: analyzing")
	for _, f := range files {
		out = append(out, "", f+" (1 mutants)", "  L1:1  x  y")
	}

	return key, reply{Out: strings.Join(out, "\n") + "\n"}
}

func replies(pairs ...func() (string, reply)) map[string]reply {
	m := map[string]reply{}
	for _, p := range pairs {
		k, v := p()
		m[k] = v
	}

	return m
}

func dr(tree, d, flag string, files ...string) func() (string, reply) {
	return func() (string, reply) { return dry(tree, d, flag, files...) }
}

// 比べる 4 つの dry-run（h・b・gi・gn）
func lists(d string, h, b, gi, gn []string) []func() (string, reply) {
	return []func() (string, reply){
		dr("h", d, "", h...), dr("b", d, includeGenerated, b...), dr("g", d, includeGenerated, gi...), dr("g", d, "", gn...),
	}
}

// git を本物で、gomu は偽物で起こす
func mixedCommand(gitCommand command.Func, f *fixture) command.Func {
	return func(ctx context.Context, c command.Call) (string, error) {
		if c.Name == "git" {
			return gitCommand(ctx, c)
		}

		return f.command(ctx, c)
	}
}

func repoFixture(t *testing.T, replies map[string]reply) (*fixture, *runner) {
	t.Helper()
	f := newFixture(t, replies, nil)
	git(t, f.root, "init", "-q")
	r, _ := f.runner()
	r.command = mixedCommand(command.New(gitEnv(), nil, nil), f)

	return f, r
}

// 2 つの go.mod に files を足したもの
func withMods(files map[string]string) map[string]string {
	m := map[string]string{"packages/core/go.mod": "module x\n", "tools/go.mod": "module y\n"}
	maps.Copy(m, files)

	return m
}
