// make mutation・mutation-diff の中身。packages/core と tools/ の Go を gomu にかけ、
// ファイルごとのスコアとしきい値、対象から抜けたファイルが無いか、ゲートの対象から外れるファイルが増えていないかを確かめる。
// make 経由でも、手動の go -C tools run でも、tools/ で動くので、
// tools/ の親をリポジトリの最上位として扱う
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

func main() {
	// 止められても一時ディレクトリを消してから終わるよう、シグナルで ctx を取り消して手順の外へ戻す
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	home, _ := os.UserHomeDir()
	code := cli(ctx, os.Args, os.Stdout, os.Stderr, deps{
		getwd:    os.Getwd,
		getenv:   os.Getenv,
		home:     home,
		lookPath: exec.LookPath,
		// gomu の中の git も含め、hook から渡る GIT_DIR などで別のリポジトリを読まないよう、子にはすべて渡さない。
		// gomu の go install にも効くので、GOPROXY=direct で GIT_SSH_COMMAND などに頼る取得はできない
		command:   command.New(command.WithoutGitEnv(os.Environ()), os.Stdout, os.Stderr),
		mkdirTemp: os.MkdirTemp,
		noMutants: noMutantFiles(),
	})
	stop()
	os.Exit(code)
}

// main から os のものを受け取るだけにして、端末の見分けや引数の扱いもテストで確かめられるようにする
type deps struct {
	getwd     func() (string, error)
	getenv    func(string) string
	home      string
	lookPath  func(string) (string, error)
	command   command.Func
	mkdirTemp func(dir, pattern string) (string, error)
	// 変異が無くてよいファイル（最上位からのパス）
	noMutants []string
}

func cli(ctx context.Context, args []string, stdout, stderr *os.File, d deps) int {
	decorated := ui.Decorated(ui.IsTerminal(stdout) && ui.IsTerminal(stderr), d.getenv)

	return run(ctx, args[1:], d, ui.New(stdout, stderr, decorated), stdout, stderr)
}

const (
	subDiff  = "diff"
	subMerge = "merge"
)

// flag と同じく、使い方の誤りは 2 で終わる
const exitUsage = 2

const usageLine = "使い方: go -C tools run ./cmd/mutation <all|diff|merge> [-go go]" +
	"（ふだんは make mutation・make mutation-diff・make mutation-merge から呼ぶ。diff は環境変数 MUTATION_BASE で比べるコミットを渡す。" +
	"複数のシャードに分けて実行するときは環境変数 MUTATION_SHARD に 1/4 のように渡し、" +
	"MUTATION_OUT にシャードごとの結果を書かせると、merge が突き合わせる。" +
	"MUTATION_RECORDS のファイルに前回の記録があれば、変わっていないファイルは記録で済ませる。" +
	"どちらも分けて実行するときだけ使える）\n"

func parse(sub string, args []string, usage io.Writer) (string, int, bool) {
	var goName string
	fs := flag.NewFlagSet("mutation "+sub, flag.ContinueOnError)
	fs.SetOutput(usage)
	fs.Usage = func() {
		_, _ = io.WriteString(usage, usageLine)
		fs.PrintDefaults()
	}
	fs.StringVar(&goName, "go", "go", "go（Makefile の GO。絶対パスか PATH 上のコマンド名）")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", 0, false
		}

		return "", exitUsage, false
	}
	if fs.NArg() != 0 {
		fs.Usage()

		return "", exitUsage, false
	}

	return goName, 0, true
}

func run(ctx context.Context, args []string, d deps, p *ui.Printer, out, usage io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(usage, usageLine)

		return exitUsage
	}
	sub := args[0]
	do, ok := map[string]func(*runner, context.Context) bool{
		"all":    (*runner).all,
		subDiff:  (*runner).diff,
		subMerge: (*runner).merge,
	}[sub]
	if !ok {
		_, _ = fmt.Fprintf(usage, "知らない処理: %s\n%s", sub, usageLine)

		return exitUsage
	}
	goName, code, ok := parse(sub, args[1:], usage)
	if !ok {
		return code
	}
	r, err := newRunner(ctx, d, p, out, sub, goName)
	if err != nil {
		return fail(ctx, p, err.Error())
	}

	return r.runSteps(ctx, do)
}

// 手順の途中で止められると、どこで止まっても落ちたことにする。
// ゲートを通ったと出したあと後片付けの間に止められたときは、ゲートの結果と食い違わないよう、後片付けの間だと書く
// （後片付けで落ちたならその理由は withTemp が出し、ゲートを通っても落ちたことにしている）
func (r *runner) runSteps(ctx context.Context, do func(*runner, context.Context) bool) int {
	var gate bool
	passed := r.withTemp(ctx, func(r *runner, ctx context.Context) bool {
		gate = do(r, ctx)

		return gate
	})
	if ctx.Err() != nil {
		msg := "止められた"
		if gate {
			msg = "後片付けの間に止められた"
		}
		r.p.Fail(msg)

		return 1
	}
	if !passed {
		return 1
	}

	return 0
}

// 手順の外で落ちたとき、止められたのならその理由でなく止められたことを出す
func fail(ctx context.Context, p *ui.Printer, msg string) int {
	if ctx.Err() != nil {
		msg = "止められた"
	}
	p.Fail(msg)

	return 1
}

// 手順の中で落ちたときの理由を出す。止められたのなら runSteps が止められたことを出すので、理由は出さない
func (r *runner) stop(ctx context.Context, msg string) bool {
	if ctx.Err() == nil {
		r.p.Fail(msg)
	}

	return false
}

type runner struct {
	resultFiles

	root    string
	goBin   string
	getenv  func(string) string
	command command.Func
	mkdir   func(dir, pattern string) (string, error)
	// テストで消せないときを作れるよう差し替える
	removeAll func(string) error
	p         *ui.Printer
	// 手順の見出しでない説明（gomu のレポートや、数えなかったファイル）を書く先
	out io.Writer
	// withTemp で決める一時ディレクトリと、そこに入れた gomu
	tmp, gomu string
	// 先に実行するテストに渡す GOFLAGS（gomu には stopAtFirst を足す）と、その元の手元の値（limitTests で決める）
	goFlags, userGoFlags string
	shard                shard
	noMutants            []string
}

type resultFiles struct {
	// 分けて実行したときにシャードごとの結果を書き、merge が読むディレクトリ。空なら書かない
	outDir string
	// 前回の記録。空なら使わず、残しもしない
	recordsFile string
}

func resultFilesFrom(getenv func(string) string) (resultFiles, error) {
	files := resultFiles{outDir: getenv("MUTATION_OUT"), recordsFile: getenv("MUTATION_RECORDS")}
	for _, p := range []string{files.outDir, files.recordsFile} {
		if p != "" && !filepath.IsAbs(p) {
			return resultFiles{}, fmt.Errorf("%w（渡された値は %q）", errRelativePath, p)
		}
	}

	return files, nil
}

func newRunner(ctx context.Context, d deps, p *ui.Printer, out io.Writer, sub, goName string) (*runner, error) {
	cwd, err := d.getwd()
	if err != nil {
		return nil, fmt.Errorf("今いるディレクトリを読めない: %w", err)
	}
	root, err := repo.Root(cwd)
	if err != nil {
		return nil, fmt.Errorf("最上位を決められない: %w", err)
	}
	part, err := parseShard(d.getenv("MUTATION_SHARD"))
	if err != nil {
		return nil, err
	}
	files, err := resultFilesFrom(d.getenv)
	if err != nil {
		return nil, err
	}
	if sub != subMerge && !part.split() && files != (resultFiles{}) {
		return nil, errNotSplit
	}
	goBin, err := command.Resolve(goName, d.home, d.lookPath)
	if err != nil {
		return nil, fmt.Errorf("GO: %w", err)
	}
	if err := command.CheckVersion(ctx, d.command, root, goBin, command.GoVersion()); err != nil {
		return nil, fmt.Errorf("GO: %w", err)
	}

	return &runner{
		root: root, goBin: goBin, getenv: d.getenv, command: d.command, mkdir: d.mkdirTemp, removeAll: removeAll,
		p: p, out: out, shard: part, resultFiles: files, noMutants: d.noMutants,
	}, nil
}

var (
	errRelativePath = errors.New("MUTATION_OUT と MUTATION_RECORDS は、ツールが tools/ で動くので絶対パスで渡す")
	errNotSplit     = errors.New("MUTATION_OUT と MUTATION_RECORDS は、MUTATION_SHARD で 2 シャード以上に分けたときだけ使える")
)

// gomu（gomu_overlay_*）と go（go-build*）は TMPDIR に作業場所を作り、止められると残すので、
// 一時ディレクトリの下の t を TMPDIR にして、終わったら一時ディレクトリごと消す
func (r *runner) withTemp(ctx context.Context, do func(*runner, context.Context) bool) bool {
	tmp, err := r.mkdir("", "plate-forge-mutation-")
	if err != nil {
		return r.stop(ctx, "一時ディレクトリを作れない: "+err.Error())
	}
	passed := r.inTemp(ctx, tmp, do)
	if err := r.removeAll(tmp); err != nil {
		r.p.Fail("一時ディレクトリを消せない: " + err.Error())

		return false
	}

	return passed
}

func (r *runner) inTemp(ctx context.Context, tmp string, do func(*runner, context.Context) bool) bool {
	if err := os.Mkdir(r.tmpDir(tmp), dirPerm); err != nil {
		return r.stop(ctx, "一時ディレクトリを作れない: "+err.Error())
	}
	r.tmp = tmp

	return do(r, ctx)
}

func (*runner) tmpDir(tmp string) string { return filepath.Join(tmp, "t") }

func (r *runner) tmpEnv() string { return "TMPDIR=" + r.tmpDir(r.tmp) }

const dirPerm = 0o700
