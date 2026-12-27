package main

import (
	"strings"
	"testing"
)

func TestCheckOtherMiseFiles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		files []string
		// 見つかったとして並ぶファイル。空なら通る
		want []string
	}{
		{name: "一覧が空", files: nil},
		{name: "最上位の 2 つは通す", files: []string{"mise.toml", "mise.lock", "Makefile"}},
		{name: "大文字の最上位のものも通す", files: []string{"MISE.TOML", "Mise.Lock"}},
		{name: "下の階層の mise.toml", files: []string{"apps/web/mise.toml"}, want: []string{"apps/web/mise.toml"}},
		{
			name: "名前の別の書き方",
			files: []string{
				".mise.toml", "mise.local.toml", ".mise.local.lock", "miserc.toml", ".miserc.toml",
				"mise.production.toml", "rtx.toml", ".rtx.local.toml", ".MISE.toml",
			},
			want: []string{
				".mise.toml", "mise.local.toml", ".mise.local.lock", "miserc.toml", ".miserc.toml",
				"mise.production.toml", "rtx.toml", ".rtx.local.toml", ".MISE.toml",
			},
		},
		{
			name:  "版のファイル",
			files: []string{".tool-versions", ".node-version", "apps/web/.node-version", "apps/web/.nvmrc"},
			want:  []string{".tool-versions", ".node-version", "apps/web/.node-version", "apps/web/.nvmrc"},
		},
		{
			name: "設定とタスクのディレクトリ",
			files: []string{
				".config/mise/config.toml", "x/.config/mise.toml", "mise/tasks/a", ".mise/tasks/b",
				"mise-tasks/c", "a/.mise-tasks/d",
			},
			want: []string{
				".config/mise/config.toml", "x/.config/mise.toml", "mise/tasks/a", ".mise/tasks/b",
				"mise-tasks/c", "a/.mise-tasks/d",
			},
		},
		{
			name: "似ているが読まれない名前",
			files: []string{
				"mise.json", "mise.toml.bak", "premise.toml", "rtx.lock", "docs/mise.md", "promise/a", "tool-versions", "nvmrc",
			},
		},
		{name: "改行を含む名前", files: []string{"a/mise.\nlocal.toml"}, want: []string{"a/mise.\nlocal.toml"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := checkOtherMiseFiles(tt.files)
			if len(tt.want) == 0 {
				if len(got) != 0 {
					t.Errorf("checkOtherMiseFiles() = %q, want 通る", got)
				}

				return
			}
			want := "mise.toml・mise.lock のほかに mise が読むファイルがある:\n" + strings.Join(tt.want, "\n")
			if len(got) != 1 || got[0] != want {
				t.Errorf("checkOtherMiseFiles() = %q, want %q", got, want)
			}
		})
	}
}
