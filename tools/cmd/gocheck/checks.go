package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

// go.mod による toolchain の切り替えに揃えるため、それぞれのモジュールの中で調べた GOROOT の gofmt を使う
func (c *checker) fmt(ctx context.Context, _ options) int {
	mods := []string{coreDir, toolsDir}
	progress := c.p.Steps(len(mods))
	failed := 0
	for _, m := range mods {
		if ctx.Err() != nil {
			break
		}
		if !progress.Report("gofmt（"+m+"）", c.gofmt(ctx, m)) {
			failed++
		}
	}

	return c.finish(ctx, failed, "gofmt にかけてある")
}

func (c *checker) gofmt(ctx context.Context, mod string) []string {
	goroot, err := c.output(ctx, mod, c.goBin, "env", "GOROOT")
	if err != nil {
		return []string{err.Error()}
	}
	goroot = command.TrimOutput(goroot)
	if goroot == "" {
		return []string{"go env GOROOT が空"}
	}
	out, err := c.output(ctx, mod, filepath.Join(goroot, "bin", "gofmt"), "-l", ".")
	if err != nil {
		return []string{err.Error()}
	}
	if out != "" {
		return []string{"gofmt にかけていないファイルがある:\n" + command.TrimOutput(out)}
	}

	return nil
}

// コアは WASM にもするので、js/wasm 向けでも vet する。tools/ は手元と CI で動かすだけなので手元の OS・CPU 向けだけ
func (c *checker) vet(ctx context.Context, _ options) int {
	host, err := c.host(ctx)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}
	vet := []string{"vet", allPackages}

	return c.jobs(ctx, []job{
		{title: "go vet（packages/core、" + host.label + "）", dir: coreDir, env: host.env, name: c.goBin, args: vet},
		{title: "go vet（packages/core、js/wasm）", dir: coreDir, env: jsWasm(), name: c.goBin, args: vet},
		{title: "go vet（tools、" + host.label + "）", dir: toolsDir, env: host.env, name: c.goBin, args: vet},
	}, "go vet は通った")
}

// タグの無いファイルが main パッケージに混ざると、vet は通ってもネイティブのビルドが壊れる
func (c *checker) build(ctx context.Context, _ options) int {
	host, err := c.host(ctx)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}

	return c.jobs(ctx, []job{{
		title: "go build（packages/core、" + host.label + "）", dir: coreDir, env: host.env, name: c.goBin,
		args: []string{"build", allPackages},
	}}, "go build は通った")
}

func (c *checker) test(ctx context.Context, o options) int {
	args := append(append([]string{subTest}, o.testFlags...), allPackages)
	// lefthook.yml や mise.toml は tools/ の外なのでテストのキャッシュのキーに入らず、変えても前の結果が返る。
	// -coverprofile などの出力は後の job が上書きするので、全体の分が残るよう全体より先に実行する
	fresh := append(append([]string{subTest, "-count=1"}, o.testFlags...), "./cmd/check-mise-versions")

	return c.jobs(ctx, []job{
		{title: "go test（packages/core）", dir: coreDir, name: c.goBin, args: args},
		{title: "go test（tools の check-mise-versions、キャッシュなし）", dir: toolsDir, name: c.goBin, args: fresh},
		{title: "go test（tools）", dir: toolsDir, name: c.goBin, args: args},
	}, "go test は通った")
}

var (
	errPathGo          = errors.New("GO と PATH の go を揃える")
	errGolangciVersion = errors.New("golangci-lint のバージョンが違う")
	// バージョンは数字と . だけの 1 行で比べる（後ろに別の行が続く出力を通さない）
	versionShort = regexp.MustCompile(`^[0-9.]*$`)
)

const verifyTitle = "golangci-lint の設定（config verify）"

// vet と同じく js/wasm 向けでも調べる。設定は上の階層から探させず、リポジトリのものに決める。
// run は設定のキーの綴り違いを黙って読み飛ばすので、先に config verify で止める
func (c *checker) golangci(ctx context.Context, o options) int {
	gl, err := c.golangciReady(ctx, o)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}
	host, err := c.host(ctx)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}
	core := []string{"run", configFlag, "../../.golangci.yml", allPackages}
	runs := []job{
		{title: "golangci-lint（packages/core、" + host.label + "）", dir: coreDir, env: host.env, name: gl, args: core},
		{title: "golangci-lint（packages/core、js/wasm）", dir: coreDir, env: jsWasm(), name: gl, args: core},
		{
			title: "golangci-lint（tools、" + host.label + "）", dir: toolsDir, env: host.env, name: gl,
			args: []string{"run", configFlag, "../.golangci.yml", allPackages},
		},
	}
	progress := c.p.Steps(1 + len(runs))
	_, err = c.command(ctx, command.Call{
		Dir: c.dir(coreDir), Name: gl, Args: []string{"config", "verify", configFlag, "../../.golangci.yml"}, Stream: true,
	})
	if err != nil {
		progress.Report(verifyTitle, []string{err.Error()})

		return fail(ctx, c.p, "設定を確かめられないので、検査は実行しない")
	}
	progress.Report(verifyTitle, nil)

	return c.finish(ctx, c.runJobs(ctx, progress, runs), "golangci-lint は通った")
}

// バージョンを確かめたものと同じものを実行するよう、最初に絶対パスに決める
func (c *checker) golangciReady(ctx context.Context, o options) (string, error) {
	gl, err := command.Resolve(o.golangciLint, c.home, c.lookPath)
	if err != nil {
		return "", fmt.Errorf("GOLANGCI_LINT: %w", err)
	}
	// golangci-lint は GO でなく PATH の go を呼ぶ
	if o.goName != "go" {
		if goErr := c.samePathGo(golangciLint); goErr != nil {
			return "", goErr
		}
	}
	v, err := c.output(ctx, coreDir, gl, "version", "--short")
	if err != nil {
		return "", fmt.Errorf("golangci-lint を動かせない: %s: %w", gl, err)
	}
	v = command.TrimOutput(v)
	if !versionShort.MatchString(v) || !strings.HasPrefix(v, o.golangciMinor+".") {
		return "", fmt.Errorf("%w: %s.x を使う（いまは %s）: %s", errGolangciVersion, o.golangciMinor, v, gl)
	}

	return gl, nil
}

// tool は GO を渡せず PATH の go を呼ぶツール
func (c *checker) samePathGo(tool string) error {
	pathGo, err := c.lookPath("go")
	if err != nil {
		return fmt.Errorf("%s は PATH の go を使うので、%w: PATH に go が無い: %w", tool, errPathGo, err)
	}
	a, errA := filepath.EvalSymlinks(c.goBin)
	b, errB := filepath.EvalSymlinks(pathGo)
	if errors.Join(errA, errB) != nil || a != b {
		return fmt.Errorf("%s は PATH の go を使うので、%w: GO は %s、PATH の go は %s", tool, errPathGo, c.goBin, pathGo)
	}

	return nil
}
