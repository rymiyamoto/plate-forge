package main

import (
	"slices"
	"strings"
	"testing"
)

func TestCheckSetupActions(t *testing.T) {
	t.Parallel()
	// steps の 1 つ目が 4 行目になる
	const job = "jobs:\n  a:\n    steps:\n"
	const goUses = "      - uses: actions/setup-go@v7.1.0\n"
	const with = "        with:\n"
	const goFile = "          go-version-file: tools/go.mod\n"
	goAt4 := []string{"a.yml:4: " + reasonSetupGo}
	nodeAt4 := []string{"a.yml:4: " + reasonSetupNode}
	tests := []struct {
		name, content string
		want          []string
	}{
		{name: "steps が無い", content: "on: push\n"},
		{name: "job を別の workflow に任せる", content: "jobs:\n  a:\n    uses: ./.github/workflows/b.yml\n"},
		{name: "関係のない step", content: job + "      - run: setup-node\n      - uses: actions/checkout@v7\n"},
		{
			name:    "名前の似た別の action",
			content: job + "      - uses: x/setup-nodes@v1\n      - uses: x/my-setup-go@v1\n",
		},
		{name: "/ の無い uses", content: job + "      - uses: setup-node\n"},

		{name: "setup-go に tools/go.mod を渡す", content: job + goUses + with + goFile},
		{
			name:    "ほかの入力も渡す",
			content: job + goUses + with + "          cache: false\n" + goFile + "          check-latest: true\n",
		},
		{name: "CRLF", content: strings.ReplaceAll(job+goUses+with+goFile, "\n", "\r\n")},
		{name: "行末のコメント", content: strings.ReplaceAll(job+goUses+with+goFile, "\n", " # c\n")},
		{
			name: "引用符",
			content: job + "      - \"uses\": 'actions/setup-go@v7'\n" + with +
				"          'go-version-file': \"tools/go.mod\"\n",
		},
		{name: "1 行の with", content: job + goUses + "        with: { go-version-file: tools/go.mod }\n"},
		{name: "大文字の owner/repo で正しく渡す", content: job + "      - uses: Actions/Setup-Go@v7\n" + with + goFile},
		{name: "大文字の入力の名前で正しく渡す", content: job + goUses + with + "          Go-Version-File: tools/go.mod\n"},
		{
			name:    "with のエイリアス",
			content: job + goUses + "        with: &w\n" + goFile + goUses + "        with: *w\n",
		},
		{
			name:    "値のエイリアス",
			content: "env:\n  F: &f tools/go.mod\n" + job + goUses + with + "          go-version-file: *f\n",
		},
		{
			name:    "正しい step のエイリアス",
			content: job + "      - &s\n        uses: actions/setup-go@v7\n" + with + goFile + "      - *s\n",
		},

		{name: "with が無い", content: job + goUses, want: goAt4},
		{name: "with がマッピングでない", content: job + goUses + "        with: [go-version-file]\n", want: goAt4},
		{name: "go-version-file が無い", content: job + goUses + with + "          cache: false\n", want: goAt4},
		{
			name:    "go-version-file がコメント",
			content: job + goUses + with + "          # go-version-file: tools/go.mod\n",
			want:    goAt4,
		},
		{name: "大文字の owner/repo で渡し忘れる", content: job + "      - uses: actions/Setup-Go@v7\n", want: goAt4},
		{name: "fork の setup-go", content: job + "      - uses: x/setup-go@v7\n", want: goAt4},
		{
			name:    "別の go.mod",
			content: job + goUses + with + "          go-version-file: packages/core/go.mod\n",
			want:    goAt4,
		},
		{
			name:    "後ろに続く",
			content: job + goUses + with + "          go-version-file: tools/go.mod.x\n",
			want:    goAt4,
		},
		{
			name:    "前に続く",
			content: job + goUses + with + "          go-version-file: x/tools/go.mod\n",
			want:    goAt4,
		},
		{
			name:    "go-version を後に書く",
			content: job + goUses + with + goFile + "          go-version: '1.27'\n",
			want:    goAt4,
		},
		{
			name:    "go-version を先に書く",
			content: job + goUses + with + "          go-version: '1.27'\n" + goFile,
			want:    goAt4,
		},
		{
			name:    "go-version を大文字で書く",
			content: job + goUses + with + goFile + "          GO-VERSION: '1.27'\n",
			want:    goAt4,
		},
		{
			name:    "go-version のキーがエイリアス",
			content: "env:\n  K: &k go-version\n" + job + goUses + with + goFile + "          *k : '1.27'\n",
			want:    []string{"a.yml:6: " + reasonSetupGo},
		},
		{
			name:    "go-version-file が別の step にある",
			content: job + goUses + "      - uses: x/y@v1\n" + with + goFile,
			want:    goAt4,
		},
		{
			name:    "2 つ目の job だけ渡し忘れる",
			content: job + goUses + with + goFile + "  b:\n    steps:\n" + goUses,
			want:    []string{"a.yml:9: " + reasonSetupGo},
		},
		{
			name:    "with のエイリアスの中身が違う",
			content: "env: &w\n  go-version-file: mise.toml\n" + job + goUses + "        with: *w\n",
			want:    []string{"a.yml:6: " + reasonSetupGo},
		},

		{name: "setup-node", content: job + "      - uses: actions/setup-node@v7\n", want: nodeAt4},
		{name: "大文字の setup-node", content: job + "      - uses: ACTIONS/Setup-Node@v7\n", want: nodeAt4},
		{name: "引用符の setup-node", content: job + "      - uses: \"actions/setup-node@v7\"\n", want: nodeAt4},
		{name: "1 行の step", content: job + "      - { uses: actions/setup-node@v7 }\n", want: nodeAt4},
		{
			name:    "uses の値のエイリアス",
			content: "env:\n  U: &u actions/setup-node@v7\n" + job + "      - uses: *u\n",
			want:    []string{"a.yml:6: " + reasonSetupNode},
		},
		{
			name:    "steps のエイリアス",
			content: "x: &s\n  - uses: actions/setup-node@v7\njobs:\n  a:\n    steps: *s\n",
			want:    []string{"a.yml:2: " + reasonSetupNode},
		},
		{
			name:    "step のエイリアス",
			content: "x: &s\n  uses: actions/setup-node@v7\njobs:\n  a:\n    steps:\n      - *s\n",
			want:    []string{"a.yml:1: " + reasonSetupNode},
		},
		{
			name:    "composite action",
			content: "runs:\n  using: composite\n  steps:\n    - run: x\n    - uses: actions/setup-go@v7\n",
			want:    []string{"a.yml:5: " + reasonSetupGo},
		},

		{name: "YAML の誤り", content: "a: [\n", want: []string{"a.yml を YAML として読めない: "}},
		{name: "空", content: "", want: []string{"a.yml を YAML として読めない: "}},
		{name: "マッピングでない", content: "x\n", want: []string{"a.yml を YAML として読めない: "}},
		{name: "2 つ目の文書", content: "on: push\n---\n" + job, want: []string{"a.yml を YAML として読めない: "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := checkSetupActions("a.yml", tt.content)
			// YAML のパーサーの文面は確かめない
			if !slices.EqualFunc(got, tt.want, strings.HasPrefix) {
				t.Errorf("checkSetupActions() = %q, want %q で始まる", got, tt.want)
			}
		})
	}
}

func TestCheckSetupActionsOneLine(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, file, content, want string }{
		{
			name: "step", file: "a\nb.yml",
			content: "runs: { steps: [{ uses: a/setup-node }] }\n", want: `a\nb.yml:1: `,
		},
		{name: "読めないファイル", file: "a\r\nb.yml", content: "x\n", want: `a\r\nb.yml を YAML`},
		{name: "日本語と空白はそのまま", file: "公開 a.yml", content: "x\n", want: "公開 a.yml を YAML"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := checkSetupActions(tt.file, tt.content)
			if len(got) != 1 || !strings.HasPrefix(got[0], tt.want) || strings.ContainsAny(got[0], "\r\n") {
				t.Errorf("checkSetupActions() = %q, want %q で始まる 1 行", got, tt.want)
			}
		})
	}
}
