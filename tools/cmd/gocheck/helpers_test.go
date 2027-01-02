package main

import (
	"bytes"
	"cmp"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

const pinnedTOML = `[tools]
actionlint = "1.7.12"
shellcheck = "0.12.0"
shfmt = "3.15.0"
zizmor = "1.33.1"
lychee = "0.24.2"

[settings]
lockfile = true
locked = true
`

func writeMiseTOML(t *testing.T, root, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "mise.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

type reply = commandtest.Reply

const goVersionOut = "go version go1.26.0 linux/amd64\n"

// 既定の go のバージョンだけを答えに入れておく。ほかの go（-go で渡したもの）のバージョンはテストごとに答えを書き、
// 書き忘れたら空の出力になってバージョンの確認で落ちるようにする
func newFake(root string, replies map[string]reply) *commandtest.Fake {
	all := map[string]reply{goVersion: {Out: goVersionOut}}
	maps.Copy(all, replies)

	return &commandtest.Fake{Root: root, Replies: all}
}

func testDeps(root string, f *commandtest.Fake) deps {
	return deps{
		getwd:    func() (string, error) { return filepath.Join(root, "tools"), nil },
		home:     "/home/u",
		lookPath: commandtest.LookPath,
		command:  f.Command,
		mkdirTemp: func() (string, error) {
			tmp := filepath.Join(root, "tmp")

			return tmp, os.Mkdir(tmp, 0o700)
		},
	}
}

const (
	hostEnv   = "packages/core: /p/go env GOHOSTOS GOHOSTARCH"
	goVersion = ": /p/go version"
	darwin    = "darwin\narm64\n"
)

type runCase struct {
	name    string
	args    []string
	replies map[string]reply
	// 呼ばれるものの並び
	wantCalls []string
	wantOut   string
	wantErr   string
	wantCode  int
	// この呼び出しの最中に止められたことにする（空なら止めない）
	cancelAt string
	// 空ならバージョンのそろった pinnedTOML を置く
	miseTOML string
}

func runCases(t *testing.T, tests []runCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			writeMiseTOML(t, root, cmp.Or(tt.miseTOML, pinnedTOML))
			f := newFake(root, tt.replies)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			d := testDeps(root, f)
			d.command = func(c context.Context, call command.Call) (string, error) {
				// 答えはフェイクが覚えた呼び出しから引く（フェイクの答えと同じもの）
				_, _ = f.Command(c, call)
				calls := f.Calls()
				key := calls[len(calls)-1]
				if key == tt.cancelAt {
					cancel()
				}
				r := f.Replies[key]

				return r.Out, r.Err
			}
			var out, errOut bytes.Buffer
			code := run(ctx, tt.args, d, ui.New(&out, &errOut, false), &errOut)
			if code != tt.wantCode || out.String() != tt.wantOut || errOut.String() != tt.wantErr {
				t.Errorf("run(%q) = %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q",
					tt.args, code, out.String(), errOut.String(), tt.wantCode, tt.wantOut, tt.wantErr)
			}
			if !slices.Equal(f.Calls(), tt.wantCalls) {
				t.Errorf("呼んだもの:\n%s\nwant:\n%s", strings.Join(f.Calls(), "\n"), strings.Join(tt.wantCalls, "\n"))
			}
		})
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
