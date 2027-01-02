package main

import (
	"os"
	"path/filepath"
	"slices"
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
			name:  "バージョンのファイル",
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
			got := checkOtherMiseFiles(&repo{root: t.TempDir(), files: tt.files})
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

func TestCheckOtherMiseFilesSymlink(t *testing.T) {
	t.Parallel()
	const other = "mise.toml・mise.lock のほかに mise が読むファイルがある:\n"
	tests := []struct {
		name string
		// リンクにする名前
		link string
		// リンクでなく同じ名前の通常のファイルを置く
		regular bool
		want    []string
	}{
		{name: ".mise", link: ".mise", want: []string{other + ".mise"}},
		{name: "mise", link: "mise", want: []string{other + "mise"}},
		{name: ".mise-tasks", link: ".mise-tasks", want: []string{other + ".mise-tasks"}},
		{name: "mise-tasks", link: "mise-tasks", want: []string{other + "mise-tasks"}},
		{name: ".config", link: ".config", want: []string{other + ".config"}},
		{name: ".config/mise", link: ".config/mise", want: []string{other + ".config/mise"}},
		{name: "下の階層", link: "apps/web/.mise", want: []string{other + "apps/web/.mise"}},
		{name: "大文字", link: ".MISE", want: []string{other + ".MISE"}},
		{name: "mise.toml", link: "mise.toml", want: []string{"mise.toml がシンボリックリンクになっている"}},
		{name: "mise.lock", link: "mise.lock", want: []string{"mise.lock がシンボリックリンクになっている"}},
		{name: "似ているが読まれない名前のリンク", link: "docs/promise"},
		{name: "通常のファイルの mise", link: "tools/mise", regular: true},
		{name: "通常のファイルの mise.toml", link: "mise.toml", regular: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := writeTree(t, map[string]string{"evil/config.toml": ""})
			p := filepath.Join(root, filepath.FromSlash(tt.link))
			if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
				t.Fatal(err)
			}
			put := func() error { return os.Symlink(filepath.Join(root, "evil"), p) }
			if tt.regular {
				put = func() error { return os.WriteFile(p, nil, 0o600) }
			}
			if err := put(); err != nil {
				t.Fatal(err)
			}
			got := checkOtherMiseFiles(&repo{root: root, files: []string{tt.link}})
			if !slices.Equal(got, tt.want) {
				t.Errorf("checkOtherMiseFiles() = %q, want %q", got, tt.want)
			}
		})
	}
}
