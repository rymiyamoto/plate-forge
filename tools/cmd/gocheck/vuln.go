package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

const subGovulncheck = "govulncheck"

// バージョンはここだけで決め、Renovate が上げる（renovate.json の customManagers）。
// tools/go.mod の tool 行に置くと、x/vuln に合わせて go 行が 1.26.0 になり、
// CI の setup-go がその古いパッチを入れる
const govulncheckPackage = "golang.org/x/vuln/cmd/govulncheck@v1.11.0"

// コアは WASM にもするので、js/wasm 向けでも調べる（ビルドタグと OS で入るコードが変わる）
func (c *checker) govulncheck(ctx context.Context, o options) int {
	// govulncheck は GO でなく PATH の go を呼ぶ
	if o.goName != "go" {
		if err := c.samePathGo(subGovulncheck); err != nil {
			return fail(ctx, c.p, err.Error())
		}
	}
	host, err := c.host(ctx)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}
	tmp, err := c.mkdirTemp()
	if err != nil {
		return fail(ctx, c.p, "一時ディレクトリを作れない: "+err.Error())
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	bin, err := c.installGovulncheck(ctx, tmp, host)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}
	args := []string{allPackages}

	return c.jobs(ctx, []job{
		{title: "govulncheck（packages/core、" + host.label + "）", dir: coreDir, env: host.env, name: bin, args: args},
		{title: "govulncheck（packages/core、js/wasm）", dir: coreDir, env: jsWasm(), name: bin, args: args},
		{title: "govulncheck（tools、" + host.label + "）", dir: toolsDir, env: host.env, name: bin, args: args},
	}, "知られている脆弱性は無い")
}

// 取ってくるものを sum.golang.org の記録と照合するよう、照合を外せる手元の設定を効かせない
func (c *checker) installGovulncheck(ctx context.Context, tmp string, host target) (string, error) {
	env := append([]string{
		"GOENV=off", "GOSUMDB=sum.golang.org", "GONOSUMDB=", "GOPRIVATE=", "GOINSECURE=", "GOFLAGS=", "GOBIN=" + tmp,
	}, host.env...)
	_, err := c.command(ctx, command.Call{
		Dir: c.root, Env: env, Name: c.goBin, Args: []string{"install", govulncheckPackage}, Stream: true,
	})

	return filepath.Join(tmp, subGovulncheck), err
}
