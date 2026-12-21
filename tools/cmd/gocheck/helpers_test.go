package main

import (
	"path/filepath"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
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
