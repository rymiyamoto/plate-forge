// CI はツールを mise-install.sh で mise.toml・mise.lock のとおりに入れるので、
// ここでは mise.toml の形、mise.lock の中身、mise が読むほかの設定ファイル、
// workflow・Makefile でのバージョンの直書き、mise.toml のバージョンを書き写したファイルとの整合、
// lefthook の設定ファイル、PR check から呼ぶ検査の書き漏れを見る。git の作業ツリーの中で動かし、最上位は git に聞く
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/rymiyamoto/plate-forge/tools/internal/misepin"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

func main() {
	os.Exit(cli(context.Background(), os.Args, os.Stdout, os.Stderr, os.Getenv, newCommander(os.Environ())))
}

// main から os のものを受け取るだけにして、端末の見分けや引数の扱いもテストで確かめられるようにする。
// git は今いるディレクトリ（exec.Cmd の Dir が空）で実行する
func cli(
	ctx context.Context, args []string, stdout, stderr *os.File, getenv func(string) string, command commander,
) int {
	decorated := ui.Decorated(ui.IsTerminal(stdout) && ui.IsTerminal(stderr), getenv)

	return run(ctx, args[1:], "", ui.New(stdout, stderr, decorated), stderr, command)
}

type step struct {
	title string
	check func(r *repo) []string
}

func steps(miseTOML string) []step {
	series, problems := misepin.ReadTOML(miseTOML)

	return []step{
		{"mise.toml の形", func(*repo) []string { return problems }},
		{"mise.lock の中身", func(r *repo) []string { return checkPins(r, series) }},
		{"mise が読むほかの設定ファイル", checkOtherMiseFiles},
		{"workflow・Makefile・tools/ の Go・go.mod でのバージョンの直書きと入れ方", checkHardcoded},
		{"mise.toml のバージョンとほかのファイルの整合", func(r *repo) []string { return checkConsistency(r, series) }},
		{"lefthook の設定ファイル", checkLefthookFiles},
		{"PR check から呼ぶ検査", checkPRCheck},
	}
}

// flag と同じく、使い方の誤りは 2 で終わる
const exitUsage = 2

const (
	miseTOMLFile = "mise.toml"
	miseLockFile = "mise.lock"
)

func run(ctx context.Context, args []string, dir string, p *ui.Printer, usage io.Writer, command commander) int {
	fs := flag.NewFlagSet("check-mise-versions", flag.ContinueOnError)
	fs.SetOutput(usage)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(usage, "使い方: go -C tools run ./cmd/%s（引数なし。リポジトリの中のどこからでも実行できる）\n", fs.Name())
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
	for _, f := range []string{miseTOMLFile, miseLockFile} {
		if !r.exists(f) {
			p.Fail("mise.toml・mise.lock が無い: " + r.root)

			return 1
		}
	}
	miseTOML, err := r.read(miseTOMLFile)
	if err != nil {
		p.Fail(err.Error())

		return 1
	}

	all := steps(miseTOML)
	progress := p.Steps(len(all))
	failed := 0
	for _, s := range all {
		if !progress.Report(s.title, s.check(r)) {
			failed++
		}
	}
	if failed > 0 {
		p.Fail(fmt.Sprintf("%d 個の検査で落ちた", failed))

		return 1
	}
	p.Succeed("mise.toml・mise.lock と CI のツールの入れ方は揃っている")

	return 0
}
