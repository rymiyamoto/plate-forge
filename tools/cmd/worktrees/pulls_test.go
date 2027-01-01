package main

import (
	"slices"
	"testing"
)

func TestMerged(t *testing.T) {
	t.Parallel()
	w := worktree{branch: "feat/a", head: sha}
	ok := pull{Number: 7, State: "MERGED", HeadRefName: "feat/a", HeadRefOid: sha}
	with := func(change func(*pull)) pull {
		p := ok
		change(&p)

		return p
	}
	open := with(func(p *pull) { p.Number, p.State = 8, "OPEN" })
	moved := with(func(p *pull) { p.Number, p.HeadRefOid = 6, otherSHA })
	const none = "マージ済みの PR が無い"
	tests := []struct {
		name       string
		list       []pull
		want       int
		wantReason string
	}{
		{name: "マージ済み", list: []pull{ok}, want: 7},
		{name: "無い", wantReason: none},
		{name: "閉じただけ", list: []pull{with(func(p *pull) { p.State = "CLOSED" })}, wantReason: none},
		{name: "fork からの PR", list: []pull{with(func(p *pull) { p.IsCrossRepository = true })}, wantReason: none},
		{name: "別のブランチ", list: []pull{with(func(p *pull) { p.HeadRefName = "feat/ab" })}, wantReason: none},
		{name: "SHA が違う", list: []pull{moved}, wantReason: "マージした PR（#6）と HEAD が違う"},
		{name: "前の PR は SHA が違う", list: []pull{ok, moved}, want: 7},
		{name: "開いている PR もある", list: []pull{ok, open}, wantReason: "開いている PR がある（#8）"},
		{name: "開いている PR が先", list: []pull{open, ok}, wantReason: "開いている PR がある（#8）"},
		{name: "別のブランチの開いている PR", list: []pull{ok, with(func(p *pull) {
			p.HeadRefName, p.State = "feat/ab", "OPEN"
		})}, want: 7},
		{name: "上限の 1 つ前", list: slices.Repeat([]pull{ok}, 99), want: 7},
		{
			name: "上限ちょうど", list: slices.Repeat([]pull{ok}, 100),
			wantReason: "同じブランチ名の PR が多すぎて、すべてを調べられない",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, reason := merged(tt.list, w); got != tt.want || reason != tt.wantReason {
				t.Errorf("= %d, %q, want %d, %q", got, reason, tt.want, tt.wantReason)
			}
		})
	}
}
