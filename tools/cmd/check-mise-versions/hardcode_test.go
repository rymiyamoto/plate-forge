package main

import (
	"slices"
	"strings"
	"testing"
)

const (
	reasonVariable = "版を変数に直書きしている"
	reasonVersion  = "mise で入れる道具の近くに版がある"
	reasonSHA      = "mise で入れる道具の近くに sha256 がある"
	reasonURL      = "URL を直書きしている"
	reasonInstall  = "mise-install.sh を通さない入れ方"
	reasonGo       = "Go のバージョンは go-version-file で tools/go.mod を渡す"
	reasonNode     = "Node.js は mise-install.sh で入れる"
)

func TestHardcodeReason(t *testing.T) {
	t.Parallel()
	hex63 := strings.Repeat("a", 63)
	hex64 := strings.Repeat("a", 64)
	tests := []struct {
		name string
		line string
		file string
		want string
	}{
		{name: "空の行", line: "", want: ""},
		{name: "関係のない行", line: "      - run: make test", want: ""},
		{name: "版の変数", line: "TINYGO_VERSION=0.42.0", want: reasonVersion},
		{name: "版の変数（値なし）", line: "env: golangci_lint_sha256", want: reasonVariable},
		{name: "版の変数は Makefile でも落とす", line: "TINYGO_VERSION ?= x", file: "Makefile", want: reasonVariable},
		{name: "近くに版", line: "tinygo 0.42.0 を入れる", want: reasonVersion},
		{name: "版が 2 つの数だけなら通す", line: "golangci 2.16", want: ""},
		{name: "近くに無い版は通す", line: "node 24.1.0", want: ""},
		{name: "63 桁の 16 進は通す", line: "tinygo " + hex63, want: ""},
		{name: "64 桁の 16 進は sha256", line: "tinygo " + hex64, want: reasonSHA},
		{name: "大文字の 16 進も小文字にして数える", line: "TinyGo " + strings.ToUpper(hex64), want: reasonSHA},
		{name: "URL", line: "curl https://github.com/tinygo-org/tinygo/releases", want: reasonURL},
		{name: "URL（golangci）", line: "x golangci/golangci-lint y", want: reasonURL},
		{name: "go install", line: "go install github.com/x/golangci-lint@v2", want: reasonInstall},
		{name: "action", line: "uses: golangci/golangci-lint-action@v9", want: reasonInstall},
		{name: "版の変数（actionlint）", line: "env: ACTIONLINT_VERSION", want: reasonVariable},
		{name: "版の変数（shellcheck）", line: "env: SHELLCHECK_SHA256", want: reasonVariable},
		{name: "版の変数（shfmt）", line: "env: SHFMT_VERSION", want: reasonVariable},
		{name: "版の変数（zizmor）", line: "env: ZIZMOR_SHA256", want: reasonVariable},
		{name: "版の変数（lychee）", line: "env: LYCHEE_VERSION", want: reasonVariable},
		{name: "近くに版（actionlint）", line: "run: get actionlint 1.7.12", want: reasonVersion},
		{name: "近くに版（shellcheck）", line: "run: get shellcheck v0.12.0", want: reasonVersion},
		{name: "近くに版（shfmt）", line: "run: get shfmt 3.15.0", want: reasonVersion},
		{name: "近くに版（zizmor）", line: "run: pipx install zizmor==1.33.1", want: reasonVersion},
		{name: "近くに版（lychee）", line: "run: cargo install lychee --version 0.24.2", want: reasonVersion},
		{name: "近くに sha256（shfmt）", line: "shfmt " + hex64, want: reasonSHA},
		{name: "URL（actionlint）", line: "x rhysd/actionlint:latest", want: reasonURL},
		{name: "URL（shellcheck）", line: "x koalaman/shellcheck:stable", want: reasonURL},
		{name: "URL（shfmt）", line: "curl https://github.com/mvdan/sh/releases", want: reasonURL},
		{name: "URL（zizmor）", line: "curl https://github.com/zizmorcore/zizmor/releases", want: reasonURL},
		{name: "URL（lychee）", line: "x lycheeverse/lychee:latest", want: reasonURL},
		{name: "action（actionlint）", line: "uses: x/actionlint@v2", want: reasonInstall},
		{name: "action（shellcheck）", line: "uses: x/action-shellcheck@v2", want: reasonInstall},
		{name: "go install（shfmt）", line: "go install mvdan.cc/sh/v3/cmd/shfmt@v3", want: reasonInstall},
		{name: "action（zizmor）", line: "uses: zizmorcore/zizmor-action@v0", want: reasonInstall},
		{name: "action（lychee）", line: "uses: lycheeverse/lychee-action@v2", want: reasonInstall},
		{name: "mise-install.sh で入れるのは通す", line: "- run: sh .github/scripts/mise-install.sh go zizmor", want: ""},
		{name: "GOTOOLCHAIN", line: "  GOTOOLCHAIN: go1.27.0", want: reasonInstall},
		{
			name: "Makefile の GOTOOLCHAIN=auto は落とす", line: "\tGOTOOLCHAIN=auto $(TINYGO) build", file: "Makefile",
			want: reasonInstall,
		},
		{name: "makefile の GOTOOLCHAIN は落とす", line: "\tGOTOOLCHAIN=auto x", file: "makefile", want: reasonInstall},
		{name: "GNUmakefile の GOTOOLCHAIN は落とす", line: "\tGOTOOLCHAIN=auto x", file: "GNUmakefile", want: reasonInstall},
		{
			name: "Makefile の export GOTOOLCHAIN は落とす", line: "export GOTOOLCHAIN := auto", file: "Makefile",
			want: reasonInstall,
		},
		{name: "Makefile の GOTOOLCHAIN=local は通す", line: "\tGOTOOLCHAIN=local go build", file: "Makefile", want: ""},
		{
			name: "Makefile の go install は落とす", line: "\tgo install github.com/x/golangci-lint@v2", file: "Makefile",
			want: reasonInstall,
		},
		{
			name: "下の階層の Makefile の GOTOOLCHAIN は落とす", line: "\tGOTOOLCHAIN=auto x", file: "apps/Makefile",
			want: reasonInstall,
		},
		{name: "Go の GOTOOLCHAIN は行では見ない", line: "\te := \"GOTOOLCHAIN=auto\"", file: "tools/a.go", want: ""},
		{
			name: "Go の go install は行で落とす", line: "\tx := \"go install x/golangci-lint@v2\"", file: "tools/a.go",
			want: reasonInstall,
		},
		{name: "GOTOOLCHAIN=local の後ろにコマンド", line: "  GOTOOLCHAIN=local go build", want: ""},
		{name: "GOTOOLCHAIN=local で行が始まる", line: "GOTOOLCHAIN=local go build", want: ""},
		{name: "GOTOOLCHAIN=local で行が終わる", line: "  GOTOOLCHAIN=local", want: ""},
		{name: "GOTOOLCHAIN=local の後ろが空白だけ", line: "  GOTOOLCHAIN=local \t", want: ""},
		{name: "GOTOOLCHAIN=local の後ろが CRLF", line: "  GOTOOLCHAIN=local\r", want: ""},
		{name: "GOTOOLCHAIN=local の後ろにコマンドと CRLF", line: "  GOTOOLCHAIN=local go build\r", want: ""},
		{name: "GOTOOLCHAIN=local の後ろが # のコメント", line: "  GOTOOLCHAIN=local # x+auto", want: ""},
		{name: "GOTOOLCHAIN=local が 2 つ並ぶ", line: strings.Repeat("  GOTOOLCHAIN=local", 2), want: ""},
		{name: "シェルの Go の書き方は落とす", line: "  e=[]string{\"GOTOOLCHAIN=local\"}", want: reasonInstall},
		{name: "GOTOOLCHAIN=local の後ろが単一引用符", line: "  e='GOTOOLCHAIN=local'", want: reasonInstall},
		{name: "GOTOOLCHAIN=local を二重引用符で囲む", line: "  e=\"GOTOOLCHAIN=local\" go", want: reasonInstall},
		{name: "前が空白でない", line: "  x;GOTOOLCHAIN=local go build", want: reasonInstall},
		{name: "$( ) で囲んでつなぐ", line: "  $(echo \"GOTOOLCHAIN=local\")+auto", want: reasonInstall},
		{name: "引用符なしの $( ) で囲んでつなぐ", line: "  $(echo GOTOOLCHAIN=local)+auto", want: reasonInstall},
		{name: "空白の後が英字でない", line: "  GOTOOLCHAIN=local $x", want: reasonInstall},
		{name: "GOTOOLCHAIN=loca は落とす", line: "  GOTOOLCHAIN=loca", want: reasonInstall},
		{name: "GOTOOLCHAIN=local+auto は落とす", line: "  GOTOOLCHAIN=local+auto", want: reasonInstall},
		{name: "GOTOOLCHAIN=localx は落とす", line: "  GOTOOLCHAIN=localx", want: reasonInstall},
		{name: "空白の後の + は落とす", line: "  GOTOOLCHAIN=local +auto", want: reasonInstall},
		{name: "空の二重引用符でつなぐ", line: "  GOTOOLCHAIN=local\"\"+auto", want: reasonInstall},
		{name: "空の単一引用符でつなぐ", line: "  GOTOOLCHAIN=local''+auto", want: reasonInstall},
		{name: "引用符の中身をつなぐ", line: "  GOTOOLCHAIN=local\"x\"", want: reasonInstall},
		{name: "YAML の GOTOOLCHAIN: local は落とす", line: "  GOTOOLCHAIN: local", want: reasonInstall},
		{name: "GOTOOLCHAIN=local のほかに GOTOOLCHAIN がある", line: "  GOTOOLCHAIN=local GOTOOLCHAIN=auto", want: reasonInstall},
		{name: "後ろに GOTOOLCHAIN=local+auto", line: "  GOTOOLCHAIN=local GOTOOLCHAIN=local+auto", want: reasonInstall},
		{name: "Go の行の先頭のコメント", line: "\t// GOTOOLCHAIN を渡す", file: "tools/a.go", want: ""},
		{name: "Go の行末のコメント", line: "\tx := 1 // tinygo 0.42.0", file: "tools/a.go", want: ""},
		{name: "Go では # をコメントにしない", line: "\tx := \"# tinygo 0.42.0\"", file: "tools/a.go", want: reasonVersion},
		{name: "Go でない行の // はコメントにしない", line: "run: x // tinygo 0.42.0", want: reasonVersion},
		{name: "go-version を直に渡す", line: "          go-version: '1.27'", want: reasonGo},
		{name: "go-version を steps から渡す", line: "          go-version: ${{ steps.go.outputs.version }}", want: reasonGo},
		{name: "コロンの前の空白", line: "          go-version : 1.27", want: reasonGo},
		{name: "引用符で囲んだキー", line: "          \"go-version\": '1.27'", want: reasonGo},
		{name: "go-version-file は tools/go.mod なら通す", line: "          go-version-file: tools/go.mod", want: ""},
		{name: "go-version-file の行末が CRLF", line: "\tgo-version-file: tools/go.mod\r", want: ""},
		{name: "go-version-file が別の go.mod", line: "          go-version-file: packages/core/go.mod", want: reasonGo},
		{name: "go-version-file が mise.toml", line: "          go-version-file: mise.toml", want: reasonGo},
		{name: "go-version-file の後ろに続く", line: "          go-version-file: tools/go.mod.x", want: reasonGo},
		{name: "go-version-file の前に続く", line: "          go-version-file: x/tools/go.mod", want: reasonGo},
		{name: "go-version-file を { } に書く", line: "        with: { go-version-file: tools/go.mod }", want: reasonGo},
		{name: "setup-go は通す", line: "      - uses: actions/setup-go@v7.1.0", want: ""},
		{name: "Makefile の go-version は見ない", line: "go-version: 1", file: "Makefile", want: ""},
		{name: "node-version", line: "          node-version: 24", want: reasonNode},
		{name: "node-version-file", line: "          node-version-file: mise.toml", want: reasonNode},
		{name: "setup-node", line: "      - uses: actions/setup-node@v7.2.0", want: reasonNode},
		{name: "引用符で囲んだ setup-node", line: "      - uses: \"actions/setup-node@v7.2.0\"", want: reasonNode},
		{name: "名前の似た別のもの", line: "      - run: ./setup-nodes", want: ""},
		{name: "行の先頭のコメント", line: "  # tinygo 0.42.0", want: ""},
		{name: "行末のコメント", line: "run: make # tinygo 0.42.0", want: ""},
		{name: "空白の無い # はコメントにしない", line: "x#tinygo 0.42.0", want: reasonVersion},
		{name: "あとの理由が勝つ", line: "tinygo 0.42.0 https://github.com/tinygo-org/tinygo", want: reasonURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := hardcodeReason(tt.file, tt.line); got != tt.want {
				t.Errorf("hardcodeReason(%q, %q) = %q, want %q", tt.file, tt.line, got, tt.want)
			}
		})
	}
}

func TestCIFiles(t *testing.T) {
	t.Parallel()
	files := []string{
		".github/workflows/go-lint.yml", ".github/workflows/a.yaml", ".github/workflows/actions.lock",
		".github/actions/x/action.yml", "tools/internal/misepin/lock.go", "tools/internal/misepin/toml.go",
		".github/scripts/pr-type-label.sh",
		".github/dependabot.yml", "Makefile", "apps/Makefile", "makefile", "GNUmakefile", "Makefile.bak", "docs/a.yml",
		"tools/cmd/x/main.go", "tools/cmd/x/main_test.go", "tools/go.mod", "packages/core/a.go", "tools/a.go.txt",
	}
	want := []string{
		".github/workflows/go-lint.yml", ".github/workflows/a.yaml", ".github/actions/x/action.yml",
		"tools/internal/misepin/toml.go", ".github/scripts/pr-type-label.sh",
		"Makefile", "makefile", "GNUmakefile", "tools/cmd/x/main.go",
	}
	if got := ciFiles(files); !slices.Equal(got, want) {
		t.Errorf("ciFiles() = %q, want %q", got, want)
	}
}

func TestCheckHardcoded(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "workflow も Makefile も無い",
			files: map[string]string{
				"docs/a.yml": "go-version: 1\n", "packages/core/go.mod": "go 1.26\n", "tools/go.mod": "toolchain x\n",
			},
			want: []string{".github/workflows に workflow が無い", "tools/go.mod:1: toolchain を書かない"},
		},
		{
			name: "通る",
			files: map[string]string{
				".github/workflows/a.yml": "x\n", "Makefile": "GOTOOLCHAIN=local tinygo\n",
				"packages/core/go.mod": "go 1.26\n", "tools/go.mod": "go 1.26\n",
			},
		},
		{
			name: "行の番号はファイルごとに数える",
			files: map[string]string{
				".github/workflows/a.yml": "a\r\nnode-version: 24\r\n", ".github/workflows/b.yml": "\n\n\ngo-version: 1\n",
				"Makefile": "x\nTINYGO_VERSION := 1", "packages/core/go.mod": "go 1.26\n", "tools/go.mod": "go 1.26\n",
			},
			want: []string{
				".github/workflows/a.yml:2: " + reasonNode, ".github/workflows/b.yml:4: " + reasonGo,
				"Makefile:2: " + reasonVariable,
			},
		},
		{
			name: "setup-go に go-version-file が無い",
			files: map[string]string{
				".github/workflows/a.yml": "- uses: actions/setup-go@v7.1.0\n",
				"packages/core/go.mod":    "go 1.26\n", "tools/go.mod": "go 1.26\n",
			},
			want: []string{".github/workflows/a.yml: Go を入れる action が 1 個で、tools/go.mod を渡す go-version-file が 0 個"},
		},
		{
			name: "Go のコードの GOTOOLCHAIN は構文木で見る",
			files: map[string]string{
				".github/workflows/a.yml": "x\n", "tools/a.go": "package p\n\nvar e = \"GOTOOLCHAIN=auto\"\n",
				"packages/core/go.mod": "go 1.26\n", "tools/go.mod": "go 1.26\n",
			},
			want: []string{"tools/a.go:3: " + reasonInstall},
		},
		{
			name: "toolchain 行",
			files: map[string]string{
				".github/workflows/a.yml": "x\n", "packages/core/go.mod": "module m\n\ngo 1.26\ntoolchain go1.27.0\n",
				"tools/go.mod": "go 1.26\n toolchain go1.27.0\n",
			},
			want: []string{"packages/core/go.mod:4: toolchain を書かない（Go の版は mise.toml と go 行で決める）"},
		},
		{
			name:  "go.mod が無い",
			files: map[string]string{".github/workflows/a.yml": "x\n", "tools/go.mod": "go 1.26\n"},
			want:  []string{"packages/core/go.mod を読めない"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := fakeRepo(t, tt.files)
			got := checkHardcoded(r)
			if len(got) != len(tt.want) {
				t.Fatalf("checkHardcoded() = %q, want %q", got, tt.want)
			}
			for i, w := range tt.want {
				if !strings.HasPrefix(got[i], w) {
					t.Errorf("checkHardcoded()[%d] = %q, want %q で始まる", i, got[i], w)
				}
			}
		})
	}
}

func TestSetupGoProblems(t *testing.T) {
	t.Parallel()
	const uses = "      - uses: actions/setup-go@v7.1.0\n"
	const file = "          go-version-file: tools/go.mod\n"
	tests := []struct {
		name, content string
		ok            bool
	}{
		{name: "使わない", content: "x\n", ok: true},
		{name: "1 つ", content: uses + file, ok: true},
		{name: "2 つ", content: uses + file + uses + file, ok: true},
		{name: "CRLF と行末のコメント", content: strings.ReplaceAll(uses+file, "\n", " # c\r\n"), ok: true},
		{name: "コメントにした行は数えない", content: "  # setup-go\n" + uses + file, ok: true},
		{name: "go-version-file が無い", content: uses},
		{name: "go-version-file がコメント", content: uses + "          # go-version-file: tools/go.mod\n"},
		{name: "2 つのうち 1 つに無い", content: uses + file + uses},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := setupGoProblems("a.yml", tt.content)
			if (len(got) == 0) != tt.ok || !tt.ok && !strings.HasPrefix(got[0], "a.yml: Go を入れる action が") {
				t.Errorf("setupGoProblems() = %q, want 通るか = %v", got, tt.ok)
			}
		})
	}
}

func TestCheckHardcodedUnreadable(t *testing.T) {
	t.Parallel()
	// 一覧にあって作業ツリーに無いファイルは読めないので落とす
	r := fakeRepo(t, map[string]string{"packages/core/go.mod": "go 1.26\n", "tools/go.mod": "go 1.26\n"})
	r.files = append(r.files, ".github/workflows/gone.yml")
	got := checkHardcoded(r)
	if len(got) != 1 || !strings.HasPrefix(got[0], ".github/workflows/gone.yml を読めない") {
		t.Errorf("checkHardcoded() = %q, want 読めないことを返す", got)
	}
}
