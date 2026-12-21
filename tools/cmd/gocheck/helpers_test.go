package main

import (
	"path/filepath"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

type reply = commandtest.Reply

// 版を尋ねられたら、どの go でも go の形で答える
func newFake(root string, replies map[string]reply) *commandtest.Fake {
	return &commandtest.Fake{Root: root, Replies: replies, Fallback: func(c command.Call) reply {
		if c.String() == c.Name+" version" {
			return reply{Out: "go version go1.26.0 linux/amd64\n"}
		}

		return reply{}
	}}
}

func testDeps(root string, f *commandtest.Fake) deps {
	return deps{
		getwd:    func() (string, error) { return filepath.Join(root, "tools"), nil },
		home:     "/home/u",
		lookPath: commandtest.LookPath,
		command:  f.Command,
	}
}
