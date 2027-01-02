package main

import (
	"strings"
	"testing"
)

func TestCheckLefthookKeys(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{name: "今の形", content: "# c\nmin_version: 2.3.3\npre-commit:\n  jobs:\n    - run: make fmt\n"},
		{name: "空", content: "", want: []string{"YAML として読めない: 1 つ目の文書: EOF"}},
		{name: "YAML でない", content: "min_version: 2.3.3\n\tx: [\n", want: []string{"YAML として読めない"}},
		{name: "最上位が配列", content: "- min_version: 2.3.3\n", want: []string{"最上位がマッピング（キー: 値）でない"}},
		{name: "最上位が値", content: "2.3.3\n", want: []string{"最上位がマッピング"}},
		{name: "文書が 2 つ", content: "min_version: 2.3.3\n---\nmin_version: 0.1.0\n", want: []string{"文書（---）が 2 つ以上ある"}},
		{name: "文書の区切りだけ先にある", content: "---\nmin_version: 2.3.3\n"},
		{
			name:    "extends",
			content: "min_version: 2.3.3\nextends:\n  - other.yml\n",
			want:    []string{"2 行目: extends は min_version を上書きできる"},
		},
		{
			name:    "post-checkout",
			content: "min_version: 2.3.3\npost-checkout:\n  jobs:\n    - run: make x\n",
			want:    []string{"2 行目: post-checkout は使わない"},
		},
		{
			name:    "post-index-change",
			content: "min_version: 2.3.3\npost-index-change:\n  jobs:\n    - run: make x\n",
			want:    []string{"2 行目: post-index-change は使わない"},
		},
		{
			name:    "reference-transaction",
			content: "min_version: 2.3.3\nreference-transaction:\n  jobs:\n    - run: make x\n",
			want:    []string{"2 行目: reference-transaction は使わない"},
		},
		{
			name:    "post-merge",
			content: "min_version: 2.3.3\npost-merge:\n  jobs:\n    - run: make x\n",
			want:    []string{"2 行目: post-merge は使わない"},
		},
		{
			name:    "点でつないだフック",
			content: "min_version: 2.3.3\npost-checkout.jobs:\n  - run: make x\n",
			want: []string{"2 行目: post-checkout.jobs は使わない。フックは pre-commit・commit-msg・pre-push だけにする" +
				"（取り出しただけで他人のブランチのコマンドが動くものを入れないため）。" +
				"フックでない設定なら、確かめてから lefthook.go の lefthookSettings に足す"},
		},
		{
			name:    "エイリアスで書いたフック",
			content: "output: &k post-merge\nmin_version: 2.3.3\n*k : {}\n",
			want:    []string{"3 行目: post-merge は使わない"},
		},
		{name: "rc", content: "rc: a.sh\nmin_version: 2.3.3\n", want: []string{"1 行目: rc は使わない"}},
		{name: "lefthook", content: "lefthook: ./a.sh\nmin_version: 2.3.3\n", want: []string{"1 行目: lefthook は使わない"}},
		{
			name:    "使ってよいフックと設定",
			content: "min_version: 2.3.3\noutput: [failure]\npre-commit: {}\ncommit-msg: {}\npre-push: {}\n",
		},
		{
			name:    "remotes",
			content: "remotes:\n  - git_url: x\nmin_version: 2.3.3\n",
			want:    []string{"1 行目: remotes は min_version を上書きできる"},
		},
		{name: "引用符で囲んだ extends", content: "min_version: 2.3.3\n\"extends\": [a.yml]\n", want: []string{"extends は"}},
		{
			name:    "エイリアスで書いた extends",
			content: "output: &k extends\nmin_version: 2.3.3\n*k : [a.yml]\n",
			want:    []string{"3 行目: extends は"},
		},
		{
			name:    "<< で混ぜる",
			content: "output: &b\n  min_version: 0.1.0\nmin_version: 2.3.3\n<<: *b\n",
			want:    []string{"4 行目: << は min_version を上書きできる"},
		},
		{
			name:    "行で読むと違う値に見える",
			content: "output: \"x\nmin_version: 2.3.3\n\"\n\"min_version\": 9.0.0\n",
			want:    []string{"lefthook.yml の min_version を YAML として読むと \"9.0.0\" で、行で読んだ 2.3.3 と違う"},
		},
		{
			name:    "行で読むより小さい値に見える",
			content: "output: \"x\nmin_version: 2.3.3\n\"\n\"min_version\": 0.1.0\n",
			want:    []string{"YAML として読むと \"0.1.0\" で"},
		},
		{
			name:    "YAML では min_version が 2 つ",
			content: "min_version: 2.3.3\n\"min_version\": 2.3.3\n",
			want:    []string{"YAML として読むと \"2.3.3 2.3.3\" で"},
		},
		{
			name:    "YAML では min_version が無い",
			content: "output: \"x\nmin_version: 2.3.3\n\"\n",
			want:    []string{"YAML として読むと \"\" で"},
		},
		{
			name:    "行で読めないときは突き合わせない",
			content: "min_version: \"2.3.3\"\n",
		},
		{
			name:    "ブロックの文字列の後の min_version",
			content: "output: |\n  x\nmin_version: 2.3.3\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := checkLefthookKeys(tt.content)
			if len(got) != len(tt.want) {
				t.Fatalf("checkLefthookKeys() = %q, want %q", got, tt.want)
			}
			for i, w := range tt.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("checkLefthookKeys()[%d] = %q, want %q を含む", i, got[i], w)
				}
			}
		})
	}
}

func TestCheckLefthookFiles(t *testing.T) {
	t.Parallel()
	const ok = "min_version: 2.3.3\n"
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{name: "lefthook.yml だけ", files: map[string]string{"lefthook.yml": ok, "docs/lefthook.md": "", "lefthook/a.sh": ""}},
		{name: "lefthook.yml が無いときはここでは見ない", files: map[string]string{}},
		{name: "lefthook.yml がディレクトリ", files: map[string]string{"lefthook.yml/x": ""}, want: []string{"lefthook.yml を読めない"}},
		{
			name: "別名と -local",
			files: map[string]string{
				"lefthook.yml": ok, ".lefthook.yml": ok, "lefthook.yaml": ok, ".config/lefthook.yml": ok,
				"lefthook-local.yml": ok, ".lefthook-local.yaml": ok, ".config/lefthook-local.toml": ok,
				"lefthook.json": "", "lefthook.jsonc": "", "Lefthook.yml": ok, "apps/web/lefthook.yml": ok, "x/lefthook.yml": ok,
			},
			want: []string{"lefthook.yml のほかに lefthook が読む設定ファイルがある:\n" + strings.Join([]string{
				".config/lefthook-local.toml", ".config/lefthook.yml", ".lefthook-local.yaml", ".lefthook.yml",
				"Lefthook.yml", "apps/web/lefthook.yml", "lefthook-local.yml", "lefthook.json", "lefthook.jsonc", "lefthook.yaml",
				"x/lefthook.yml",
			}, "\n")},
		},
		{
			name:  "別名があり、lefthook.yml も中身で落ちる",
			files: map[string]string{"lefthook.yml": ok + "extends: [x]\n", "lefthook-local.yml": ok},
			want:  []string{"lefthook-local.yml", "extends は"},
		},
		{
			name:  "似ているが読まれない名前",
			files: map[string]string{"lefthook.yml": ok, "lefthook.yml.bak": "", "mylefthook.yml": "", "lefthook-x.yml": ""},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := checkLefthookFiles(fakeRepo(t, tt.files))
			if len(got) != len(tt.want) {
				t.Fatalf("checkLefthookFiles() = %q, want %q", got, tt.want)
			}
			for i, w := range tt.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("checkLefthookFiles()[%d] = %q, want %q を含む", i, got[i], w)
				}
			}
		})
	}
}
