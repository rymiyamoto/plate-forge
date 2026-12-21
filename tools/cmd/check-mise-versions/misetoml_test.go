package main

import (
	"slices"
	"strings"
	"testing"
)

const validSettings = `[settings]
idiomatic_version_file_enable_tools = ["node"]
lockfile = true
locked = true
`

func TestCheckMiseTOML(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		// 落ちるときに出る理由の一部。空なら通る
		want []string
	}{
		{
			name: "今の形",
			content: "# コメント\nmin_version = \"2026.11.15\"\n\n[tools]\ngo = \"1.27\"\ngolangci-lint = \"2.16.0\"\n" +
				validSettings,
		},
		{name: "空のファイルは [settings] が足りない", content: "", want: []string{
			`idiomatic_version_file_enable_tools=["node"] が 1 つでない`, "locked=true が 1 つでない", "lockfile=true が 1 つでない",
		}},
		{
			name: "CRLF・行末のコメント・字下げ・空白の違いは通す",
			content: "min_version=\"2026.11.15\" # c\r\n[tools]\r\n  go   =\t\"1.27\"  # 系列\r\n" +
				strings.ReplaceAll(validSettings, "\n", "\r\n"),
		},
		{
			name:    "BOM は節の前の別の行として落とす",
			content: "\ufeffmin_version = \"2026.11.15\"\n" + validSettings,
			want:    []string{`節の前は min_version = "2026.11.15" だけ: ` + "\ufeff"},
		},
		{
			name:    "節の前の min_version の版が違う",
			content: "min_version = \"2026.11.14\"\n" + validSettings,
			want:    []string{`節の前は min_version = "2026.11.15" だけ: min_version = "2026.11.14"`},
		},
		{
			name:    "知らない節",
			content: "[env]\nFOO = \"1\"\n" + validSettings,
			want:    []string{"[tools]・[settings] 以外の節がある: [env]"},
		},
		{
			name:    "節の名前の後ろの空白も別の節",
			content: "[tools] \ngo = \"1.27\"\n" + validSettings,
			want:    []string{"以外の節がある: [tools] "},
		},
		{
			name:    "表の配列も別の節",
			content: "[[tools.go]]\n" + validSettings,
			want:    []string{"以外の節がある: [[tools.go]]"},
		},
		{
			name:    "backend を付けた名前",
			content: "[tools]\n\"aqua:foo/bar\" = \"1.0.0\"\n" + validSettings,
			want:    []string{`名前 = "数字の版"`},
		},
		{name: "- で始まる名前", content: "[tools]\n-x = \"1.0.0\"\n" + validSettings, want: []string{`名前 = "数字の版"`}},
		{name: "1 文字の名前", content: "[tools]\nx = \"1.0.0\"\n" + validSettings},
		{name: "- を含む名前", content: "[tools]\ngolangci-lint = \"2.16.0\"\n" + validSettings},
		{name: "版の範囲", content: "[tools]\ngo = \"^1.27\"\n" + validSettings, want: []string{`名前 = "数字の版"`}},
		{name: "latest", content: "[tools]\ngo = \"latest\"\n" + validSettings, want: []string{`名前 = "数字の版"`}},
		{name: "空の版", content: "[tools]\ngo = \"\"\n" + validSettings, want: []string{`名前 = "数字の版"`}},
		{name: "表の形", content: "[tools]\ngo = { version = \"1.27\" }\n" + validSettings, want: []string{`名前 = "数字の版"`}},
		{name: "配列の形", content: "[tools]\ngo = [\"1.27\", \"1.26\"]\n" + validSettings, want: []string{`名前 = "数字の版"`}},
		{name: "引用符なし", content: "[tools]\ngo = 1.27\n" + validSettings, want: []string{`名前 = "数字の版"`}},
		{name: "行末の空白", content: "[tools]\ngo = \"1.27\" \n" + validSettings, want: []string{`名前 = "数字の版"`}},
		{
			name:    "node は .node-version",
			content: "[tools]\nnode = \"24\"\n" + validSettings,
			want:    []string{"node は .node-version"},
		},
		{name: "空白なしの node も落とす", content: "[tools]\nnode=\"24\"\n" + validSettings, want: []string{"node は .node-version"}},
		{name: "大文字の名前", content: "[tools]\nGo = \"1.27\"\n" + validSettings, want: []string{`名前 = "数字の版"`}},
		{
			name:    "複数行の文字列",
			content: "[tools]\ngo = \"\"\"\n1.27\n\"\"\"\n" + validSettings,
			want:    []string{`: go = """`, ": 1.27", `: """`},
		},
		{
			name:    "決めていない設定",
			content: validSettings + "paranoid = false\n",
			want:    []string{"[settings] は決めた 3 つだけ: paranoid = false"},
		},
		{
			name:    "設定の値を緩める",
			content: strings.Replace(validSettings, "locked = true", "locked = false", 1),
			want:    []string{"[settings] は決めた 3 つだけ: locked = false"},
		},
		{
			name:    "設定が 2 つ",
			content: validSettings + "locked = true\n",
			want:    []string{"locked=true が 1 つでない"},
		},
		{
			name:    "設定が足りない",
			content: strings.Replace(validSettings, "lockfile = true\n", "", 1),
			want:    []string{"lockfile=true が 1 つでない"},
		},
		{
			name:    "node 以外の版のファイルを読ませる",
			content: strings.Replace(validSettings, `["node"]`, `["node", "go"]`, 1),
			want:    []string{`[settings] は決めた 3 つだけ: idiomatic_version_file_enable_tools = ["node", "go"]`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := checkMiseTOML(tt.content)
			if len(got) != len(tt.want) {
				t.Fatalf("checkMiseTOML() = %q, want %d 件 %q", got, len(tt.want), tt.want)
			}
			for i, w := range tt.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("checkMiseTOML()[%d] = %q, want %q を含む", i, got[i], w)
				}
			}
		})
	}
}

func TestMiseTools(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{name: "空", content: "", want: nil},
		{
			name:    "[tools] だけを読む",
			content: "a = \"1\"\n[tools]\ngo = \"1.27\"\n  jq=\"1.8.2\" # c\r\n[settings]\nlocked = true\n",
			want:    []string{"go", "jq"},
		},
		{name: "形が崩れた行も拾う", content: "[tools]\ngo = latest\nnode = \"24\"\n", want: []string{"go", "node"}},
		{name: "名前に使えない文字の行は拾わない", content: "[tools]\n\"aqua:x\" = \"1\"\n", want: nil},
		{name: "- で始まる名前は拾わない", content: "[tools]\n-x = \"1\"\n--help=\"1\"\nx-=\"1\"\n", want: []string{"x-"}},
		{name: "節の後ろのコメント", content: "[tools] # c\ngo = \"1.27\"\n", want: []string{"go"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := miseTools(tt.content); !slices.Equal(got, tt.want) {
				t.Errorf("miseTools() = %q, want %q", got, tt.want)
			}
		})
	}
}
