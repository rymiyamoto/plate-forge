package main

import (
	"maps"
	"path/filepath"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

type reply = commandtest.Reply

var goVersionReply = reply{Out: "go version go1.26.0 linux/amd64\n"}

// 既定の go の版だけを答えに入れておく。ほかの go（-go で渡したもの）の版はテストごとに答えを書き、
// 書き忘れたら空の出力になって版の確かめで落ちるようにする
func newFake(root string, replies map[string]reply) *commandtest.Fake {
	all := map[string]reply{goVersion: goVersionReply}
	maps.Copy(all, replies)

	return &commandtest.Fake{Root: root, Replies: all}
}

func testDeps(root string, f *commandtest.Fake) deps {
	return deps{
		getwd:    func() (string, error) { return filepath.Join(root, "tools"), nil },
		home:     "/home/u",
		lookPath: commandtest.LookPath,
		command:  f.Command,
	}
}
