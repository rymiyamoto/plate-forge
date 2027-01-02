package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

const (
	installVuln = "> : GOENV=off GOSUMDB=sum.golang.org GONOSUMDB= GOPRIVATE= GOINSECURE= GOFLAGS= GOBIN={root}/tmp " +
		"GOOS=darwin GOARCH=arm64 /p/go install " + govulncheckPackage
	vulnCore  = "> packages/core: GOOS=darwin GOARCH=arm64 {root}/tmp/govulncheck ./..."
	vulnWasm  = "> packages/core: GOOS=js GOARCH=wasm {root}/tmp/govulncheck ./..."
	vulnTools = "> tools: GOOS=darwin GOARCH=arm64 {root}/tmp/govulncheck ./..."
)

func TestGovulncheck(t *testing.T) {
	t.Parallel()
	failed := reply{Err: commandtest.ErrExit}
	all := []string{goVersion, hostEnv, installVuln, vulnCore, vulnWasm, vulnTools}
	runCases(t, []runCase{
		{
			name: "見つからない", args: []string{subGovulncheck},
			replies: map[string]reply{hostEnv: {Out: darwin}}, wantCalls: all,
			wantOut: "[1/3] OK govulncheck（packages/core、darwin/arm64）\n[2/3] OK govulncheck（packages/core、js/wasm）\n" +
				"[3/3] OK govulncheck（tools、darwin/arm64）\nOK 知られている脆弱性は無い\n",
		},
		{
			name: "js/wasm だけで見つかっても残りを実行して落ちる", args: []string{subGovulncheck},
			replies: map[string]reply{hostEnv: {Out: darwin}, vulnWasm: failed}, wantCalls: all, wantCode: 1,
			wantOut: "[1/3] OK govulncheck（packages/core、darwin/arm64）\n[2/3] NG govulncheck（packages/core、js/wasm）\n" +
				"[3/3] OK govulncheck（tools、darwin/arm64）\n",
			wantErr: "      exit status 1\nNG 1 個の検査で落ちた\n",
		},
		{
			name: "入れられなければ実行しない", args: []string{subGovulncheck},
			replies:   map[string]reply{hostEnv: {Out: darwin}, installVuln: failed},
			wantCalls: []string{goVersion, hostEnv, installVuln}, wantCode: 1, wantErr: "NG exit status 1\n",
		},
		{
			name: "手元の OS を読めない", args: []string{subGovulncheck},
			replies: map[string]reply{hostEnv: failed}, wantCalls: []string{goVersion, hostEnv}, wantCode: 1,
			wantErr: "NG go env GOHOSTOS GOHOSTARCH を読めない: exit status 1\n",
		},
	})
}

func TestGovulncheckTemp(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		mkdirErr error
		// 入れるところで落ちる
		installErr error
		wantCode   int
	}{
		{name: "通ったら消す", wantCode: 0},
		{name: "落ちても消す", installErr: commandtest.ErrExit, wantCode: 1},
		{name: "作れなければ実行しない", mkdirErr: commandtest.ErrExit, wantCode: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			f := newFake(root, map[string]reply{hostEnv: {Out: darwin}, installVuln: {Err: tt.installErr}})
			d := testDeps(root, f)
			if tt.mkdirErr != nil {
				d.mkdirTemp = func() (string, error) { return "", tt.mkdirErr }
			}
			code := run(t.Context(), []string{subGovulncheck}, d, ui.New(io.Discard, io.Discard, false), io.Discard)
			if code != tt.wantCode {
				t.Errorf("run() = %d, want %d", code, tt.wantCode)
			}
			if _, err := os.Stat(filepath.Join(root, "tmp")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("一時ディレクトリが残っている: %v", err)
			}
			if got := slices.Contains(f.Calls(), installVuln); got != (tt.mkdirErr == nil) {
				t.Errorf("入れたか = %v, 呼んだもの: %q", got, f.Calls())
			}
		})
	}
}

// govulncheck は PATH の go を呼ぶので、GO だけを変えて別の go で調べたつもりにさせない
func TestGovulncheckSameGo(t *testing.T) {
	t.Parallel()
	runCases(t, []runCase{{
		name: "GO が PATH の go と違う", args: []string{subGovulncheck, "-go", "/other/go"},
		replies: map[string]reply{": /other/go version": {Out: goVersionOut}}, wantCalls: []string{": /other/go version"},
		wantCode: 1,
		wantErr: "NG govulncheck は PATH の go を使うので、GO と PATH の go を揃える: " +
			"GO は /other/go、PATH の go は /p/go\n",
	}})
}
