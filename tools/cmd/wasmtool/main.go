// make wasm・wasm-std・wasm-gc・smoke・smoke-std・check-gc・wasm-size・clean の中身。
// packages/core を WASM にし、入口を Node で、大きさを上限と比べて確かめる。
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
	"slices"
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
		getwd:    os.Getwd,
		home:     home,
		lookPath: exec.LookPath,
		command:  command.New(os.Environ(), os.Stdout, os.Stderr),
	})
	stop()
	os.Exit(code)
}

// main から os のものを受け取るだけにして、端末の見分けや引数の扱いもテストで確かめられるようにする
type deps struct {
	getwd    func() (string, error)
	home     string
	lookPath func(string) (string, error)
	command  command.Func
}

func cli(ctx context.Context, args []string, stdout, stderr *os.File, getenv func(string) string, d deps) int {
	decorated := ui.Decorated(ui.IsTerminal(stdout) && ui.IsTerminal(stderr), getenv)

	return run(ctx, args[1:], d, ui.New(stdout, stderr, decorated), stderr)
}

// flag と同じく、使い方の誤りは 2 で終わる
const exitUsage = 2

const usageLine = "使い方: go -C tools run ./cmd/wasmtool " +
	"<build|build-std|build-gc|smoke|smoke-std|check-gc|size|clean> [フラグ]（ふだんは make wasm などから呼ぶ）\n"

const (
	subBuild = "build"
	nodeFlag = "node"
	nodeVar  = "NODE"
)

// 消す場所を決めるので、置き場所はこの 2 つに限る（Makefile の WASM_DIR_BIN・WASM_DIR_WEB）
func wasmDirs() []string { return []string{"bin/wasm", "apps/web/public/wasm"} }

type options struct {
	tool, dir string
}

type action struct {
	do func(*builder, context.Context, options) int
	// ツールのフラグの名前と、Makefile の変数の名前。空ならツールを使わない
	toolFlag, toolVar string
	probe             command.Probe
	needDir           bool
}

func actions() map[string]action {
	return map[string]action{
		subBuild: {
			do: (*builder).build, toolFlag: "tinygo", toolVar: "TINYGO", probe: command.TinyGoVersion(), needDir: true,
		},
		"build-std": {do: (*builder).buildStd, toolFlag: "go", toolVar: "GO", probe: command.GoVersion()},
		"build-gc":  {do: (*builder).buildGC, toolFlag: "tinygo", toolVar: "TINYGO", probe: command.TinyGoVersion()},
		"smoke": {
			do: (*builder).smoke, toolFlag: nodeFlag, toolVar: nodeVar, probe: command.NodeVersion(), needDir: true,
		},
		"smoke-std": {do: (*builder).smokeStd, toolFlag: nodeFlag, toolVar: nodeVar, probe: command.NodeVersion()},
		"check-gc":  {do: (*builder).checkGC, toolFlag: nodeFlag, toolVar: nodeVar, probe: command.NodeVersion()},
		"size":      {do: (*builder).size, needDir: true},
		"clean":     {do: (*builder).clean, needDir: true},
	}
}

func parse(sub string, a action, args []string, usage io.Writer) (options, int, bool) {
	var o options
	fs := flag.NewFlagSet("wasmtool "+sub, flag.ContinueOnError)
	fs.SetOutput(usage)
	fs.Usage = func() {
		_, _ = io.WriteString(usage, usageLine)
		fs.PrintDefaults()
	}
	if a.toolFlag != "" {
		fs.StringVar(&o.tool, a.toolFlag, a.toolFlag, a.toolFlag+"（Makefile の "+a.toolVar+"。絶対パスか PATH 上のコマンド名）")
	}
	if a.needDir {
		fs.StringVar(&o.dir, "dir", "", "置き場所（Makefile の WASM_DIR。bin/wasm か apps/web/public/wasm）")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return o, 0, false
		}

		return o, exitUsage, false
	}
	if fs.NArg() != 0 {
		fs.Usage()

		return o, exitUsage, false
	}
	if a.needDir && !slices.Contains(wasmDirs(), o.dir) {
		_, _ = fmt.Fprintf(usage, "-dir は bin/wasm か apps/web/public/wasm: %q\n", o.dir)

		return o, exitUsage, false
	}

	return o, 0, true
}

func run(ctx context.Context, args []string, d deps, p *ui.Printer, usage io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(usage, usageLine)

		return exitUsage
	}
	sub := args[0]
	a, ok := actions()[sub]
	if !ok {
		_, _ = fmt.Fprintf(usage, "知らない処理: %s\n%s", sub, usageLine)

		return exitUsage
	}
	o, code, ok := parse(sub, a, args[1:], usage)
	if !ok {
		return code
	}
	b, err := newBuilder(ctx, d, p, a, o)
	if err != nil {
		p.Fail(err.Error())

		return 1
	}

	return a.do(b, ctx, o)
}

type builder struct {
	root    string
	tool    string
	command command.Func
	p       *ui.Printer
}

func newBuilder(ctx context.Context, d deps, p *ui.Printer, a action, o options) (*builder, error) {
	cwd, err := d.getwd()
	if err != nil {
		return nil, fmt.Errorf("今いるディレクトリを読めない: %w", err)
	}
	root, err := repo.Root(cwd)
	if err != nil {
		return nil, fmt.Errorf("最上位を決められない: %w", err)
	}
	b := &builder{root: root, command: d.command, p: p}
	if a.toolFlag != "" {
		b.tool, err = command.Resolve(o.tool, d.home, d.lookPath)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", a.toolVar, err)
		}
		if err := command.CheckVersion(ctx, d.command, root, b.tool, a.probe); err != nil {
			return nil, fmt.Errorf("%s: %w", a.toolVar, err)
		}
	}

	return b, nil
}
