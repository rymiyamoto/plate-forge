package main

import (
	"slices"
	"strings"
	"testing"
)

const (
	reasonVariable = "版を変数に直書きしている"
	reasonVersion  = "TinyGo・golangci-lint の近くに版がある"
	reasonSHA      = "TinyGo・golangci-lint の近くに sha256 がある"
	reasonURL      = "URL を直書きしている"
	reasonInstall  = "tool-pin.sh を通さない入れ方"
	reasonGo       = "go-version は mise.toml から読んだ steps の出力か go-version-file で渡す"
	reasonNode     = "node-version でなく node-version-file: .node-version で渡す"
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
		{
			name: "Go の GOTOOLCHAIN", line: "\tenv = append(env, \"GOTOOLCHAIN=go1.27.0\")", file: "tools/a.go",
			want: reasonInstall,
		},
		{name: "Go の GOTOOLCHAIN=local は通す", line: "\tEnv: []string{\"GOTOOLCHAIN=local\"},", file: "tools/a.go", want: ""},
		{
			name: "wasmtool の書き方は通す",
			line: "\t\t\t\tDir: b.abs(coreDir), Env: []string{\"GOTOOLCHAIN=local\"}, Name: b.tool, Stream: true,",
			file: "tools/a.go", want: "",
		},
		{name: "Go の } で行が終わる", line: "\te := []string{\"GOTOOLCHAIN=local\"}", file: "tools/a.go", want: ""},
		{name: "Go の } の後ろが空白だけ", line: "\te := []string{\"GOTOOLCHAIN=local\"} \t", file: "tools/a.go", want: ""},
		{name: "Go の } の後ろが CRLF", line: "\te := []string{\"GOTOOLCHAIN=local\"}\r", file: "tools/a.go", want: ""},
		{name: "Go の }, の後ろが CRLF", line: "\tEnv: []string{\"GOTOOLCHAIN=local\"},\r", file: "tools/a.go", want: ""},
		{
			name: "Go の } の後ろが // のコメント", line: "\te := []string{\"GOTOOLCHAIN=local\"} // x + \"+auto\"",
			file: "tools/a.go", want: "",
		},
		{
			name: "Go の 2 つ並ぶ", line: "\ta, b := []string{\"GOTOOLCHAIN=local\"}, []string{\"GOTOOLCHAIN=local\"}",
			file: "tools/a.go", want: "",
		},
		{name: "Go の }, の後ろに空白が無い", line: "\tf([]string{\"GOTOOLCHAIN=local\"},x)", file: "tools/a.go", want: reasonInstall},
		{name: "Go の { の前に空白", line: "\te := []string{ \"GOTOOLCHAIN=local\"}", file: "tools/a.go", want: reasonInstall},
		{name: "Go の } の前に空白", line: "\te := []string{\"GOTOOLCHAIN=local\" }", file: "tools/a.go", want: reasonInstall},
		{
			name: "Go の } の後ろに [ でつなぐ", line: "\te := []string{\"GOTOOLCHAIN=local\"}[0] + \"+auto\"",
			file: "tools/a.go", want: reasonInstall,
		},
		{name: "Go の } の後ろに +", line: "\te := []string{\"GOTOOLCHAIN=local\"}+x", file: "tools/a.go", want: reasonInstall},
		{name: "Go の } の後ろに .", line: "\te := []string{\"GOTOOLCHAIN=local\"}.x", file: "tools/a.go", want: reasonInstall},
		{name: "Go の } の後ろに )", line: "\tf([]string{\"GOTOOLCHAIN=local\"})", file: "tools/a.go", want: reasonInstall},
		{
			name: "Go の括弧で囲んでつなぐ", line: "\te := (\"GOTOOLCHAIN=local\") + \"+auto\"", file: "tools/a.go",
			want: reasonInstall,
		},
		{
			name: "Go の fmt.Sprint でつなぐ", line: "\te := fmt.Sprint(\"GOTOOLCHAIN=local\", \"+auto\")", file: "tools/a.go",
			want: reasonInstall,
		},
		{
			name: "Go の strings.Join でつなぐ", line: "\te := strings.Join([]string{\"GOTOOLCHAIN=local\", \"+auto\"}, \"\")",
			file: "tools/a.go", want: reasonInstall,
		},
		{name: "Go の []string でない型は落とす", line: "\te := X{\"GOTOOLCHAIN=local\"}", file: "tools/a.go", want: reasonInstall},
		{
			name: "Go の map は落とす", line: "\te := map[string]bool{\"GOTOOLCHAIN=local\"}", file: "tools/a.go",
			want: reasonInstall,
		},
		{name: "Go の文字列だけは落とす", line: "\te := \"GOTOOLCHAIN=local\"", file: "tools/a.go", want: reasonInstall},
		{name: "Go の文字列の後ろがカンマ", line: "\tenv(\"GOTOOLCHAIN=local\", x)", file: "tools/a.go", want: reasonInstall},
		{name: "Go の文字列の後ろが空白と閉じ括弧", line: "\tenv(\"GOTOOLCHAIN=local\" )", file: "tools/a.go", want: reasonInstall},
		{name: "Go の文字列で行が終わる（後ろに空白）", line: "\te := \"GOTOOLCHAIN=local\"  ", file: "tools/a.go", want: reasonInstall},
		{name: "Go の文字列の後ろが CRLF", line: "\te := \"GOTOOLCHAIN=local\"\r", file: "tools/a.go", want: reasonInstall},
		{name: "Go の文字列を + でつなぐ", line: "\te := \"GOTOOLCHAIN=local\" + \"+auto\"", file: "tools/a.go", want: reasonInstall},
		{name: "Go の行末の + でつなぐ", line: "\te := \"GOTOOLCHAIN=local\" +", file: "tools/a.go", want: reasonInstall},
		{name: "Go の文字列を空白なしの + でつなぐ", line: "\te := \"GOTOOLCHAIN=local\"+suffix", file: "tools/a.go", want: reasonInstall},
		{name: "タブと + でつなぐ", line: "\te := \"GOTOOLCHAIN=local\"\t\t+ suffix", file: "tools/a.go", want: reasonInstall},
		{
			name: "/* */ を挟んで + でつなぐ", line: "\te := \"GOTOOLCHAIN=local\" /* x */ + \"+auto\"", file: "tools/a.go",
			want: reasonInstall,
		},
		{name: "Go の raw 文字列は落とす", line: "\te := `GOTOOLCHAIN=local`", file: "tools/a.go", want: reasonInstall},
		{name: "空白の無い // は落とす", line: "\te := []string{\"GOTOOLCHAIN=local\"}// x", file: "tools/a.go", want: reasonInstall},
		{name: "Go でシェルの書き方は落とす", line: "\tGOTOOLCHAIN=local go build", file: "tools/a.go", want: reasonInstall},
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
		{name: "go-version を steps から渡す", line: "          go-version: ${{ steps.go.outputs.version }}", want: ""},
		{name: "go-version を steps から渡す（空白なし）", line: "\tgo-version:${{steps.go-1.outputs.v_2}}", want: ""},
		{name: "steps の後ろに足す", line: "          go-version: ${{ steps.go.outputs.version }}.1", want: reasonGo},
		{name: "env から渡す", line: "          go-version: ${{ env.GO }}", want: reasonGo},
		{name: "字下げなし", line: "go-version: ${{ steps.go.outputs.version }}", want: reasonGo},
		{name: "CRLF は通さない", line: "          go-version: ${{ steps.go.outputs.version }}\r", want: reasonGo},
		{name: "引用符で囲んだキー", line: "          \"go-version\": '1.27'", want: reasonGo},
		{name: "go-version-file は通す", line: "          go-version-file: packages/core/go.mod", want: ""},
		{name: "Makefile の go-version は見ない", line: "go-version: 1", file: "Makefile", want: ""},
		{name: "node-version", line: "          node-version: 24", want: reasonNode},
		{name: "node-version-file は通す", line: "          node-version-file: .node-version", want: ""},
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
		".github/workflows/go.yml", ".github/workflows/a.yaml", ".github/workflows/actions.lock",
		".github/actions/x/action.yml", ".github/scripts/tool-pin.sh", ".github/scripts/pr-type-label.sh",
		".github/dependabot.yml", "Makefile", "apps/Makefile", "makefile", "GNUmakefile", "Makefile.bak", "docs/a.yml",
		"tools/cmd/x/main.go", "tools/cmd/x/main_test.go", "tools/go.mod", "packages/core/a.go", "tools/a.go.txt",
	}
	want := []string{
		".github/workflows/go.yml", ".github/workflows/a.yaml", ".github/actions/x/action.yml",
		".github/scripts/pr-type-label.sh", "Makefile", "makefile", "GNUmakefile", "tools/cmd/x/main.go",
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
			r := fakeRepo(t, tt.files, nil)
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

func TestCheckHardcodedUnreadable(t *testing.T) {
	t.Parallel()
	// 一覧にあって作業ツリーに無いファイルは読めないので落とす
	r := fakeRepo(t, map[string]string{"packages/core/go.mod": "go 1.26\n", "tools/go.mod": "go 1.26\n"}, nil)
	r.files = append(r.files, ".github/workflows/gone.yml")
	got := checkHardcoded(r)
	if len(got) != 1 || !strings.HasPrefix(got[0], ".github/workflows/gone.yml を読めない") {
		t.Errorf("checkHardcoded() = %q, want 読めないことを返す", got)
	}
}
