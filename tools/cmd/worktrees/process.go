package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

const shell = "sh"

// lsof はパスのリンクを解き、改行や ASCII でない文字をロケールに合わせて書き換えて出す。同じ書き方のものと比べられるよう、
// 調べる worktree でシェルを動かして、そのシェルの行を比べる基準にする。基準が無ければ lsof が動いていない。
// ほかの利用者のプロセスを読めないと 1 で終わることがあるので、1 までは通す。
// macOS の lsof がある /usr/sbin は、PATH に無いことがある
const cwdScript = `PATH="$PATH:/usr/sbin"; echo "$$"; lsof -a -d cwd -F pRn; echo "status $?"`

func (c *cleaner) processReason(ctx context.Context, w worktree) (string, error) {
	out, err := c.command(ctx, command.Call{Dir: w.path, Name: shell, Args: []string{"-c", cwdScript}})
	if err != nil {
		return "", fmt.Errorf("使っているプロセスを読めない: %w", err)
	}
	pid, err := processInside(out)
	if err != nil {
		return "", err
	}
	if pid != "" {
		return "中で動いているプロセスがある（PID " + pid + "）", nil
	}

	return "", nil
}

type process struct {
	pid, parent, cwd string
}

var errLsof = errors.New("使っているプロセスを読めない（lsof が無い・動かないなど）")

// cwdScript を動かした場所かその下にいるプロセスを 1 つ返す。いなければ空
func processInside(out string) (string, error) {
	lines := strings.Split(command.TrimOutput(out), "\n")
	self, status := lines[0], lines[len(lines)-1]
	if status != "status 0" && status != "status 1" {
		return "", fmt.Errorf("%w: %s", errLsof, status)
	}
	var list []process
	parents := map[string]string{}
	base := ""
	for _, p := range parseProcesses(lines[1 : len(lines)-1]) {
		list = append(list, p)
		parents[p.pid] = p.parent
		if p.pid == self {
			base = p.cwd
		}
	}
	if base == "" {
		return "", fmt.Errorf("%w: 調べる場所が出力に無い", errLsof)
	}
	for _, p := range list {
		if (p.cwd == base || strings.HasPrefix(p.cwd, base+"/")) && !descends(p.pid, self, parents) {
			return p.pid, nil
		}
	}

	return "", nil
}

// 1 行に 1 項目で、先頭の 1 文字が種類。p が次のプロセスの始まり
func parseProcesses(lines []string) []process {
	var list []process
	for _, l := range lines {
		if pid, ok := strings.CutPrefix(l, "p"); ok {
			list = append(list, process{pid: pid})

			continue
		}
		if len(list) == 0 {
			continue
		}
		p := &list[len(list)-1]
		if v, ok := strings.CutPrefix(l, "R"); ok {
			p.parent = v
		} else if v, ok := strings.CutPrefix(l, "n"); ok {
			p.cwd = v
		}
	}

	return list
}

// 調べるためのシェルと lsof（と、lsof が起動する子）は数えない
func descends(pid, ancestor string, parents map[string]string) bool {
	for range len(parents) {
		if pid == ancestor {
			return true
		}
		pid = parents[pid]
	}

	return false
}
