// CI は道具の版と sha256 を tool-pin.sh で mise.toml・mise.lock から読むので、
// ここでは mise.toml の形、mise.lock の中身、mise が読むほかの設定ファイル、
// workflow・Makefile での版の直書き、mise.toml の版を書き写したファイルとの整合、
// lefthook の設定ファイルを見る。git の作業ツリーの中で動かし、最上位は git に聞く
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

func main() {
	os.Exit(cli(context.Background(), os.Args, os.Stdout, os.Stderr, os.Getenv, newCommander(os.Environ())))
}

// main から os のものを受け取るだけにして、端末の見分けや引数の扱いもテストで確かめられるようにする。
// git は今いるディレクトリ（exec.Cmd の Dir が空）で流す
func cli(
	ctx context.Context, args []string, stdout, stderr *os.File, getenv func(string) string, command commander,
) int {
	decorated := ui.Decorated(ui.IsTerminal(stdout) && ui.IsTerminal(stderr), getenv)

	return run(ctx, args[1:], "", ui.New(stdout, stderr, decorated), stderr, command)
}

type step struct {
	title string
	check func(r *repo, miseTOML string) []string
}

func steps() []step {
	return []step{
		{"mise.toml の形", func(_ *repo, miseTOML string) []string { return checkMiseTOML(miseTOML) }},
		{"mise.lock の中身（tool-pin.sh）", checkPins},
		{"mise が読むほかの設定ファイル", func(r *repo, _ string) []string { return checkOtherMiseFiles(r.files) }},
		{"workflow・Makefile・tools/ の Go・go.mod での版の直書きと入れ方", func(r *repo, _ string) []string { return checkHardcoded(r) }},
		{"mise.toml の版とほかのファイルの整合", func(r *repo, _ string) []string { return checkConsistency(r) }},
		{"lefthook の設定ファイル", func(r *repo, _ string) []string { return checkLefthookFiles(r) }},
	}
}

// flag と同じく、使い方の誤りは 2 で終わる
const exitUsage = 2

const (
	miseTOMLFile    = "mise.toml"
	nodeVersionFile = ".node-version"
)

func run(ctx context.Context, args []string, dir string, p *ui.Printer, usage io.Writer, command commander) int {
	fs := flag.NewFlagSet("check-mise-versions", flag.ContinueOnError)
	fs.SetOutput(usage)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(usage, "使い方: go -C tools run ./cmd/%s（引数なし。リポジトリの中のどこからでも流せる）\n", fs.Name())
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}

		return exitUsage
	}
	if fs.NArg() != 0 {
		fs.Usage()

		return exitUsage
	}

	r, err := openRepo(ctx, dir, command)
	if err != nil {
		p.Fail(err.Error())

		return 1
	}

	return check(r, p)
}

func check(r *repo, p *ui.Printer) int {
	for _, f := range []string{miseTOMLFile, "mise.lock", nodeVersionFile} {
		if !r.exists(f) {
			p.Fail("mise.toml・mise.lock・.node-version が無い: " + r.root)

			return 1
		}
	}
	miseTOML, err := r.read(miseTOMLFile)
	if err != nil {
		p.Fail(err.Error())

		return 1
	}

	all := steps()
	progress := p.Steps(len(all))
	failed := 0
	for _, s := range all {
		if !progress.Report(s.title, s.check(r, miseTOML)) {
			failed++
		}
	}
	if failed > 0 {
		p.Fail(fmt.Sprintf("%d 個の検査で落ちた", failed))

		return 1
	}
	p.Succeed("mise.toml・mise.lock と CI の道具の入れ方は揃っている")

	return 0
}
