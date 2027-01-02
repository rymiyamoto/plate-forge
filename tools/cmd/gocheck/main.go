// make fmt・vet・golangci・go-build・test・govulncheck と、
// make ci-lint・sh-fmt・lychee の中身。packages/core と tools/ の Go、
// GitHub Actions の workflow、シェルスクリプト、Markdown のリンクを検査する。
// make でも手動で実行する go -C tools run でも tools/ で動くので、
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
	"strings"
	"syscall"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

func main() {
	// ツールだけにシグナルが来たときも子を止めるよう、ctx を取り消す（子へは command.New が SIGINT を送る）
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	home, _ := os.UserHomeDir()
	code := cli(ctx, os.Args, os.Stdout, os.Stderr, os.Getenv, deps{
		getwd:     os.Getwd,
		home:      home,
		lookPath:  exec.LookPath,
		command:   command.New(os.Environ(), os.Stdout, os.Stderr),
		mkdirTemp: func() (string, error) { return os.MkdirTemp("", "plate-forge-govulncheck.") },
	})
	stop()
	os.Exit(code)
}

// main から os のものを受け取るだけにして、端末の見分けや引数の扱いもテストで確かめられるようにする
type deps struct {
	getwd     func() (string, error)
	home      string
	lookPath  func(string) (string, error)
	command   command.Func
	mkdirTemp func() (string, error)
}

func cli(ctx context.Context, args []string, stdout, stderr *os.File, getenv func(string) string, d deps) int {
	decorated := ui.Decorated(ui.IsTerminal(stdout) && ui.IsTerminal(stderr), getenv)

	return run(ctx, args[1:], d, ui.New(stdout, stderr, decorated), stderr)
}

// flag と同じく、使い方の誤りは 2 で終わる
const exitUsage = 2

const usageLine = "使い方: go -C tools run ./cmd/gocheck " +
	"<fmt|vet|golangci|build|test|actionlint|shellcheck|shfmt|shfmt-write|zizmor|lychee|govulncheck> " +
	"[フラグ] [-- go test に足すフラグ]" +
	"（ふだんは make fmt などから呼ぶ）\n"

const (
	subTest      = "test"
	subGolangci  = "golangci"
	golangciLint = "golangci-lint"
)

type options struct {
	goName, golangciLint, golangciMinor string
	// Makefile の GO_TEST_FLAGS を、make のシェルが空白で分けて引用符を解いたもの
	testFlags []string
}

func parse(sub string, args []string, usage io.Writer) (options, int, bool) {
	var o options
	fs := flag.NewFlagSet("gocheck "+sub, flag.ContinueOnError)
	fs.SetOutput(usage)
	fs.Usage = func() {
		_, _ = io.WriteString(usage, usageLine)
		fs.PrintDefaults()
	}
	fs.StringVar(&o.goName, "go", "go", "go（Makefile の GO。絶対パスか PATH 上のコマンド名）")
	if sub == subGolangci {
		fs.StringVar(&o.golangciLint, golangciLint, golangciLint,
			"golangci-lint（Makefile の GOLANGCI_LINT。絶対パスか PATH 上のコマンド名）")
		fs.StringVar(&o.golangciMinor, "golangci-minor", "", "使う golangci-lint の系列（Makefile の GOLANGCI_LINT_MINOR）")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return o, 0, false
		}

		return o, exitUsage, false
	}
	switch {
	case sub == subTest:
		o.testFlags = fs.Args()
	case fs.NArg() != 0 || sub == subGolangci && o.golangciMinor == "":
		fs.Usage()

		return o, exitUsage, false
	default:
	}

	return o, 0, true
}

func run(ctx context.Context, args []string, d deps, p *ui.Printer, usage io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(usage, usageLine)

		return exitUsage
	}
	sub := args[0]
	check, ok := map[string]func(*checker, context.Context, options) int{
		"fmt":          (*checker).fmt,
		"vet":          (*checker).vet,
		subGolangci:    (*checker).golangci,
		"build":        (*checker).build,
		subTest:        (*checker).test,
		subActionlint:  (*checker).actionlint,
		subShellcheck:  (*checker).shellcheck,
		subShfmt:       (*checker).shfmt,
		subShfmtWrite:  (*checker).shfmtWrite,
		subZizmor:      (*checker).zizmor,
		subLychee:      (*checker).lychee,
		subGovulncheck: (*checker).govulncheck,
	}[sub]
	if !ok {
		_, _ = fmt.Fprintf(usage, "知らない検査: %s\n%s", sub, usageLine)

		return exitUsage
	}
	o, code, ok := parse(sub, args[1:], usage)
	if !ok {
		return code
	}
	c, err := newChecker(ctx, d, p, o.goName)
	if err != nil {
		return fail(ctx, p, err.Error())
	}

	return check(c, ctx, o)
}

type checker struct {
	root      string
	goBin     string
	home      string
	lookPath  func(string) (string, error)
	command   command.Func
	mkdirTemp func() (string, error)
	p         *ui.Printer
}

func newChecker(ctx context.Context, d deps, p *ui.Printer, goName string) (*checker, error) {
	cwd, err := d.getwd()
	if err != nil {
		return nil, fmt.Errorf("今いるディレクトリを読めない: %w", err)
	}
	root, err := repo.Root(cwd)
	if err != nil {
		return nil, fmt.Errorf("最上位を決められない: %w", err)
	}
	goBin, err := command.Resolve(goName, d.home, d.lookPath)
	if err != nil {
		return nil, fmt.Errorf("GO: %w", err)
	}
	if err := command.CheckVersion(ctx, d.command, root, goBin, command.GoVersion()); err != nil {
		return nil, fmt.Errorf("GO: %w", err)
	}

	return &checker{
		root: root, goBin: goBin, home: d.home, lookPath: d.lookPath, command: d.command, mkdirTemp: d.mkdirTemp, p: p,
	}, nil
}

func (c *checker) dir(rel string) string { return filepath.Join(c.root, filepath.FromSlash(rel)) }

func (c *checker) output(ctx context.Context, dir, name string, args ...string) (string, error) {
	return c.command(ctx, command.Call{Dir: c.dir(dir), Name: name, Args: args})
}

// 1 つの手順。落ちても残りは実行し、最後にまとめて落とす
type job struct {
	title string
	dir   string
	env   []string
	name  string
	args  []string
}

func (c *checker) jobs(ctx context.Context, all []job, success string) int {
	return c.finish(ctx, c.runJobs(ctx, c.p.Steps(len(all)), all), success)
}

// 落ちた手順の数を返す。止められたら残りは実行しない
func (c *checker) runJobs(ctx context.Context, progress *ui.Steps, all []job) int {
	failed := 0
	for _, j := range all {
		if ctx.Err() != nil {
			break
		}
		_, err := c.command(ctx, command.Call{Dir: c.dir(j.dir), Env: j.env, Name: j.name, Args: j.args, Stream: true})
		var problems []string
		if err != nil {
			problems = append(problems, err.Error())
		}
		if !progress.Report(j.title, problems) {
			failed++
		}
	}

	return failed
}

// 手順の外で落ちたとき、止められたのならその理由でなく止められたことを出す
func fail(ctx context.Context, p *ui.Printer, msg string) int {
	if ctx.Err() != nil {
		msg = "止められた"
	}
	p.Fail(msg)

	return 1
}

// 止められたら、落ちた数でなく止められたことを出す（実行しなかった手順は数えていない）
func (c *checker) finish(ctx context.Context, failed int, success string) int {
	if ctx.Err() != nil {
		c.p.Fail("止められた")

		return 1
	}
	if failed > 0 {
		c.p.Fail(fmt.Sprintf("%d 個の検査で落ちた", failed))

		return 1
	}
	c.p.Succeed(success)

	return 0
}

const (
	coreDir     = "packages/core"
	toolsDir    = "tools"
	allPackages = "./..."
	configFlag  = "--config"
)

type target struct {
	env   []string
	label string
}

var errHostTarget = errors.New("go env GOHOSTOS GOHOSTARCH を読めない")

// 環境変数の GOOS・GOARCH を引き継ぐと手元向けのつもりの回も js/wasm 向けになるので、手元の OS・CPU を明示する
func (c *checker) host(ctx context.Context) (target, error) {
	out, err := c.output(ctx, coreDir, c.goBin, "env", "GOHOSTOS", "GOHOSTARCH")
	if err != nil {
		return target{}, fmt.Errorf("%w: %w", errHostTarget, err)
	}
	parts := strings.Split(command.TrimOutput(out), "\n")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return target{}, fmt.Errorf("%w: %q", errHostTarget, out)
	}

	return target{env: []string{"GOOS=" + parts[0], "GOARCH=" + parts[1]}, label: parts[0] + "/" + parts[1]}, nil
}

func jsWasm() []string { return []string{"GOOS=js", "GOARCH=wasm"} }
