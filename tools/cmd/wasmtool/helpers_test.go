package main

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

type reply = commandtest.Reply

func newFake(root string, replies map[string]reply) *commandtest.Fake {
	return &commandtest.Fake{Root: root, Replies: replies}
}

func testDeps(root string, f *commandtest.Fake) deps {
	return deps{
		getwd:    func() (string, error) { return filepath.Join(root, "tools"), nil },
		home:     "/home/u",
		lookPath: commandtest.LookPath,
		command:  f.Command,
	}
}

type result struct {
	code        int
	out, errOut string
	calls       []string
}

func runIn(t *testing.T, root string, args []string, replies map[string]reply) result {
	t.Helper()
	f := newFake(root, replies)
	var out, errOut bytes.Buffer
	code := run(t.Context(), args, testDeps(root, f), ui.New(&out, &errOut, false), &errOut)

	return result{code: code, out: out.String(), errOut: errOut.String(), calls: f.Calls()}
}

// 手順で止まったときは、理由の始まり（前の字下げを除く）と「途中で止めた」で終わることを見る。
// 通ったときは標準エラーに何も書かない
func checkStages(t *testing.T, got result, wantCode int, wantOut, wantErr string) {
	t.Helper()
	okErr := got.errOut == ""
	if wantCode != 0 {
		okErr = strings.HasPrefix(got.errOut, "      "+wantErr) && strings.HasSuffix(got.errOut, stopped)
	}
	if got.code != wantCode || got.out != wantOut || !okErr {
		t.Errorf("= %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q で始まる", got.code, got.out, got.errOut, wantCode, wantOut, wantErr)
	}
}

func checkList(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n%s\nwant:\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
