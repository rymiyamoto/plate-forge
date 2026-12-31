// make worktree-clean・worktree-clean-check の中身。
// マージ済みの PR の linked worktree とブランチを消す。
// 消したものは戻しにくいので、消してよいと言い切れないもの（調べられなかったものも）はすべて残す
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	code := cli(ctx, os.Args, os.Stdout, os.Stderr, os.Getenv, deps{
		getwd: os.Getwd,
		now:   time.Now,
		// hook の GIT_DIR などを引き継ぐと、-C で渡した worktree でなくそのリポジトリを調べてしまう
		command: command.New(command.WithoutGitEnv(os.Environ()), os.Stdout, os.Stderr),
	})
	stop()
	os.Exit(code)
}

// main から os のものを受け取るだけにして、端末の見分けや引数の扱いもテストで確かめられるようにする
type deps struct {
	getwd   func() (string, error)
	now     func() time.Time
	command command.Func
}

func cli(ctx context.Context, args []string, stdout, stderr *os.File, getenv func(string) string, d deps) int {
	decorated := ui.Decorated(ui.IsTerminal(stdout) && ui.IsTerminal(stderr), getenv)

	return run(ctx, args[1:], d, ui.New(stdout, stderr, decorated), stdout, stderr)
}

// flag と同じく、使い方の誤りは 2 で終わる
const exitUsage = 2

const usageLine = "使い方: go -C tools run ./cmd/worktrees <clean|check> [-timeout 時間]" +
	"（ふだんは make worktree-clean・make worktree-clean-check から呼ぶ。check は何も消さない）\n"

type options struct {
	dryRun  bool
	timeout time.Duration
}

func parse(args []string, usage io.Writer) (options, int, bool) {
	var o options
	if len(args) == 0 {
		_, _ = io.WriteString(usage, usageLine)

		return o, exitUsage, false
	}
	switch args[0] {
	case "clean":
	case "check":
		o.dryRun = true
	default:
		_, _ = fmt.Fprintf(usage, "知らない処理: %s\n%s", args[0], usageLine)

		return o, exitUsage, false
	}
	fs := flag.NewFlagSet("worktrees "+args[0], flag.ContinueOnError)
	fs.SetOutput(usage)
	fs.Usage = func() {
		_, _ = io.WriteString(usage, usageLine)
		fs.PrintDefaults()
	}
	fs.DurationVar(&o.timeout, "timeout", 0, "過ぎたら次の worktree に進まない（0 なら止めない）")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return o, 0, false
		}

		return o, exitUsage, false
	}
	if fs.NArg() != 0 {
		fs.Usage()

		return o, exitUsage, false
	}

	return o, 0, true
}

func run(ctx context.Context, args []string, d deps, p *ui.Printer, out, usage io.Writer) int {
	o, code, ok := parse(args, usage)
	if !ok {
		return code
	}
	if o.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.timeout)
		defer cancel()
	}
	c, err := newCleaner(ctx, d, p, out, o.dryRun)
	if err != nil {
		p.Fail(err.Error())

		return 1
	}

	return c.clean(ctx)
}

func newCleaner(ctx context.Context, d deps, p *ui.Printer, out io.Writer, dryRun bool) (*cleaner, error) {
	cwd, err := d.getwd()
	if err != nil {
		return nil, fmt.Errorf("今いるディレクトリを読めない: %w", err)
	}
	root, err := repo.Root(cwd)
	if err != nil {
		return nil, fmt.Errorf("最上位を決められない: %w", err)
	}
	c := &cleaner{root: root, now: d.now, command: d.command, p: p, out: out, dryRun: dryRun}
	if c.dirs, err = c.readGitDirs(ctx, root); err != nil {
		return nil, err
	}

	return c, nil
}
