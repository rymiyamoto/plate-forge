package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

func TestRunArgs(t *testing.T) {
	t.Parallel()
	const usage = usageLine
	tests := []struct {
		name     string
		args     []string
		getwdErr bool
		notRoot  bool
		wantCode int
		// 使い方などの出力の始まり
		wantOut string
	}{
		{name: "引数なし", wantCode: 2, wantOut: usage},
		{name: "知らない検査", args: []string{"lint"}, wantCode: 2, wantOut: "知らない検査: lint\n" + usage},
		{name: "フラグが先", args: []string{"-go", "go", "vet"}, wantCode: 2, wantOut: "知らない検査: -go\n" + usage},
		{name: "使い方", args: []string{"vet", "-h"}, wantCode: 0, wantOut: usage + "  -go string\n"},
		{name: "知らないフラグ", args: []string{"vet", "-x"}, wantCode: 2, wantOut: "flag provided but not defined: -x\n" + usage},
		{name: "vet は -- の後ろを取らない", args: []string{"vet", "--", "-run", "x"}, wantCode: 2, wantOut: usage},
		{name: "test は -- が無ければ go test のフラグを取らない", args: []string{"test", "-run", "x"}, wantCode: 2,
			wantOut: "flag provided but not defined: -run\n" + usage},
		{name: "test は -golangci-minor を取らない", args: []string{"test", "-golangci-minor", "2.16"}, wantCode: 2,
			wantOut: "flag provided but not defined: -golangci-minor\n" + usage},
		{name: "golangci は -- の後ろを取らない", args: []string{"golangci", "-golangci-minor", "2.16", "--", "x"}, wantCode: 2,
			wantOut: usage},
		{name: "引数は取らない", args: []string{"fmt", "a"}, wantCode: 2, wantOut: usage},
		{name: "空の引数も取らない", args: []string{"fmt", ""}, wantCode: 2, wantOut: usage},
		{name: "golangci は系列が要る", args: []string{"golangci"}, wantCode: 2, wantOut: usage},
		{name: "golangci の系列が空", args: []string{"golangci", "-golangci-minor", ""}, wantCode: 2, wantOut: usage},
		{name: "今いる場所を読めない", args: []string{"fmt"}, getwdErr: true, wantCode: 1,
			wantOut: "NG 今いるディレクトリを読めない: not found\n"},
		{name: "最上位でない", args: []string{"fmt"}, notRoot: true, wantCode: 1,
			wantOut: "NG 最上位を決められない: リポジトリの最上位で実行する（make -C <repo>）: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			f := newFake(root, nil)
			d := testDeps(root, f)
			if tt.getwdErr {
				d.getwd = func() (string, error) { return "", commandtest.ErrNotFound }
			}
			if tt.notRoot {
				d.getwd = func() (string, error) { return root, nil }
			}
			var out bytes.Buffer
			code := run(t.Context(), tt.args, d, ui.New(&out, &out, false), &out)
			if code != tt.wantCode || !strings.HasPrefix(out.String(), tt.wantOut) || len(f.Calls()) != 0 {
				t.Errorf("run(%q) = %d, %q（%d 回呼んだ）, want %d で %q で始まる", tt.args, code, out.String(),
					len(f.Calls()), tt.wantCode, tt.wantOut)
			}
		})
	}
}

// /dev/null は文字デバイスなので端末として扱われる。端末でないほうの一時ファイルに書かれたものを見る
func TestCLI(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		args           []string
		terminalStdout bool
		wantCode       int
		want           string
	}{
		{name: "標準エラーだけが端末なら飾らない", args: []string{"prog", "test"}, want: "[1/3] OK go test（packages/core）\n"},
		{name: "標準出力だけが端末なら飾らない", args: []string{"prog", "test", "-go", ""}, terminalStdout: true,
			wantCode: 1, want: "NG GO: 空\n"},
		{name: "最初の引数はプログラムの名前", args: []string{"prog", "-h"}, terminalStdout: true, wantCode: 2,
			want: "知らない検査: -h\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			terminal, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = terminal.Close() })
			plain, err := os.CreateTemp(t.TempDir(), "out")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = plain.Close() })
			stdout, stderr := plain, terminal
			if tt.terminalStdout {
				stdout, stderr = terminal, plain
			}
			code := cli(t.Context(), tt.args, stdout, stderr, func(string) string { return "" },
				testDeps(root, newFake(root, nil)))
			if _, err = plain.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(plain)
			if err != nil {
				t.Fatal(err)
			}
			if code != tt.wantCode || !strings.HasPrefix(string(got), tt.want) {
				t.Errorf("cli(%q) = %d, %q, want %d で %q で始まる", tt.args, code, got, tt.wantCode, tt.want)
			}
		})
	}
}

// 止められたら残りの手順を実行せず、落ちた数でなく止められたことを出す
func TestCanceled(t *testing.T) {
	t.Parallel()
	const (
		coreTest  = "> packages/core: /p/go test ./..."
		toolsTest = "> tools: /p/go test ./..."
		freshTest = "> tools: /p/go test -count=1 ./cmd/check-mise-versions"
		coreFmt   = "packages/core: /goroot/bin/gofmt -l ."
	)
	runCases(t, []runCase{
		{
			name: "最初の手順で止められる", args: []string{"test"}, cancelAt: coreTest,
			wantCalls: []string{goVersion, coreTest},
			wantOut:   "[1/3] OK go test（packages/core）\n",
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
		{
			name: "最後の手順で止められる", args: []string{"test"}, cancelAt: toolsTest,
			wantCalls: []string{goVersion, coreTest, freshTest, toolsTest},
			wantOut: "[1/3] OK go test（packages/core）\n" +
				"[2/3] OK go test（tools の check-mise-versions、キャッシュなし）\n[3/3] OK go test（tools）\n",
			wantErr: "NG 止められた\n", wantCode: 1,
		},
		{
			name: "止められた手順が落ちても落ちた数は出さない", args: []string{"test"}, cancelAt: coreTest,
			replies:   map[string]reply{coreTest: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, coreTest},
			wantOut:   "[1/3] NG go test（packages/core）\n",
			wantErr:   "      exit status 1\nNG 止められた\n", wantCode: 1,
		},
		{
			name: "gofmt の途中で止められる", args: []string{"fmt"}, cancelAt: coreFmt,
			replies:   map[string]reply{"packages/core: /p/go env GOROOT": {Out: "/goroot\n"}},
			wantCalls: []string{goVersion, "packages/core: /p/go env GOROOT", coreFmt},
			wantOut:   "[1/2] OK gofmt（packages/core）\n",
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
		{
			name: "golangci の途中で止められる", args: []string{"golangci", "-golangci-minor", "2"},
			cancelAt: "> packages/core: GOOS=darwin GOARCH=arm64 /p/golangci-lint run --config ../../.golangci.yml ./...",
			replies: map[string]reply{
				hostEnv: {Out: darwin}, "packages/core: /p/golangci-lint version --short": {Out: "2.1.0\n"},
			},
			wantCalls: []string{
				goVersion, "packages/core: /p/golangci-lint version --short", hostEnv,
				"> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml",
				"> packages/core: GOOS=darwin GOARCH=arm64 /p/golangci-lint run --config ../../.golangci.yml ./...",
			},
			wantOut: "[1/4] OK golangci-lint の設定（config verify）\n[2/4] OK golangci-lint（packages/core、darwin/arm64）\n",
			wantErr: "NG 止められた\n", wantCode: 1,
		},
		{
			name: "go のバージョンの確認で止められたら落ちた理由は出さない", args: []string{"test"}, cancelAt: goVersion,
			replies:   map[string]reply{goVersion: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion},
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
		{
			name: "手元の OS・CPU を調べるところで止められる", args: []string{"vet"}, cancelAt: hostEnv,
			replies:   map[string]reply{hostEnv: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, hostEnv},
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
		{
			name: "golangci-lint のバージョンの確認で止められる", args: []string{"golangci", "-golangci-minor", "2"},
			cancelAt:  "packages/core: /p/golangci-lint version --short",
			replies:   map[string]reply{"packages/core: /p/golangci-lint version --short": {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, "packages/core: /p/golangci-lint version --short"},
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
		{
			name: "config verify で止められる", args: []string{"golangci", "-golangci-minor", "2"},
			cancelAt: "> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml",
			replies: map[string]reply{
				hostEnv: {Out: darwin}, "packages/core: /p/golangci-lint version --short": {Out: "2.1.0\n"},
				"> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml": {Err: commandtest.ErrExit},
			},
			wantCalls: []string{
				goVersion, "packages/core: /p/golangci-lint version --short", hostEnv,
				"> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml",
			},
			wantOut: "[1/4] NG golangci-lint の設定（config verify）\n",
			wantErr: "      exit status 1\nNG 止められた\n", wantCode: 1,
		},
	})
}
