package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

type pull struct {
	Number            int    `json:"number"`
	State             string `json:"state"`
	HeadRefName       string `json:"headRefName"`
	HeadRefOid        string `json:"headRefOid"`
	IsCrossRepository bool   `json:"isCrossRepository"`
}

// 同じブランチ名の PR がこの数だけ返ったら、続きがあるかもしれないとみなす
const pullLimit = 100

var errPulls = errors.New("PR を調べられない（gh が無い・ログインしていない・通信できないなど）")

func pullsError(err error) error { return fmt.Errorf("%w: %w", errPulls, err) }

// 一覧をまとめて取ると古い PR が件数の上限で抜けるので、ブランチごとに聞く
func (c *cleaner) pulls(ctx context.Context, branch string) ([]pull, error) {
	out, err := c.command(ctx, command.Call{
		Dir: c.root,
		// GH_REPO があると別のリポジトリの PR を答える
		Env:  []string{"GH_REPO=", "GH_PROMPT_DISABLED=1"},
		Name: "gh",
		Args: []string{
			"pr", "list", "--head", branch, "--state", "all", "--limit", strconv.Itoa(pullLimit),
			"--json", "number,state,headRefName,headRefOid,isCrossRepository",
		},
	})
	if err != nil {
		return nil, pullsError(err)
	}
	var list []pull
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		return nil, pullsError(err)
	}

	return list, nil
}

// w をマージした PR の番号か、残す理由を返す
func merged(list []pull, w worktree) (int, string) {
	if len(list) >= pullLimit {
		return 0, "同じブランチ名の PR が多すぎて、すべてを調べられない"
	}
	number, reason := 0, "マージ済みの PR が無い"
	for _, p := range list {
		if p.HeadRefName != w.branch {
			continue
		}
		if p.State == "OPEN" {
			return 0, fmt.Sprintf("開いている PR がある（#%d）", p.Number)
		}
		// fork の PR は、ブランチ名が同じでも別の作業
		if p.State != "MERGED" || p.IsCrossRepository {
			continue
		}
		if p.HeadRefOid == w.head {
			number = p.Number
		} else {
			reason = fmt.Sprintf("マージした PR（#%d）と HEAD が違う", p.Number)
		}
	}
	if number != 0 {
		return number, ""
	}

	return 0, reason
}
