package main

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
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

// 既定の go の版だけを答えに入れておく。ほかの go（-go で渡したもの）の版はテストごとに答えを書き、
// 書き忘れたら空の出力になって版の確かめで落ちるようにする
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
