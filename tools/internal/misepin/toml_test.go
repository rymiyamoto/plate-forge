package misepin_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/misepin"
)

const settings = "[settings]\nlockfile = true\nlocked = true\n"

// 理由の数と、それぞれが want を含むことを見る。改行を含む値も 1 行で出ていることを合わせて確かめる
func checkProblems(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("理由 = %q, want %d 件 %q", got, len(want), want)
	}
	for i, w := range want {
		if !strings.Contains(got[i], w) || strings.ContainsAny(got[i], "\r\n") {
			t.Errorf("理由[%d] = %q, want 1 行で %q を含む", i, got[i], w)
		}
	}
}

func TestReadTOML(t *testing.T) {
	t.Parallel()
	const badTool = `名前 = "数字のバージョン" で書く: `
	golang := map[string]string{"go": "1.27"}
	tests := []struct {
		name, content string
		series        map[string]string
		want          []string
	}{
		{
			name:    "今の形",
			content: "# c\nmin_version = \"2026.11.15\"\n\n[tools]\ngo = \"1.27\"\ngolangci-lint = \"2.16.0\"\n" + settings,
			series:  map[string]string{"go": "1.27", "golangci-lint": "2.16.0"},
		},
		{name: "空", want: []string{"[settings] が lockfile", "[tools] が無い"}},
		{name: "min_version は無くてもよい", content: "[tools]\ngo = \"1.27\"\n" + settings, series: golang},
		{name: "CRLF", content: strings.ReplaceAll("[tools]\ngo = \"1.27\" # c\n"+settings, "\n", "\r\n"), series: golang},
		{name: "[tools] が空", content: "[tools]\n" + settings},
		{name: "TOML でない", content: "[tools\n", want: []string{"mise.toml を TOML として読めない: "}},
		{
			name: "同じツールが 2 つ", content: "[tools]\ngo = \"1.27\"\ngo = \"1.27\"\n" + settings,
			want: []string{"mise.toml を TOML として読めない: "},
		},
		{
			name: "min_version が違う", content: "min_version = \"2026.11.14\"\n[tools]\ngo = \"1.27\"\n" + settings,
			series: golang, want: []string{`min_version が "2026.11.15" でない: "2026.11.14"`},
		},
		{
			name: "min_version が表", content: "min_version = { soft = \"2026.11.15\" }\n[tools]\ngo = \"1.27\"\n" + settings,
			series: golang, want: []string{`min_version が "2026.11.15" でない: map`},
		},
		{
			name: "知らない節", content: "[tools]\ngo = \"1.27\"\n" + settings + "[env]\nA = \"1\"\n[hooks]\nenter = \"x\"\n",
			series: golang, want: []string{`知らないキーがある: "env"`, `知らないキーがある: "hooks"`},
		},
		{
			name: "大文字の節は別のキー", content: "[Tools]\ngo = \"1.27\"\n" + settings,
			want: []string{`知らないキーがある: "Tools"`, "[tools] が無い"},
		},
		{name: "[tools] が表でない", content: "tools = 1\n" + settings, want: []string{"[tools] が無い"}},
		{
			name: "設定を緩める", content: "[tools]\ngo = \"1.27\"\n[settings]\nlockfile = true\nlocked = false\n",
			series: golang, want: []string{"[settings] が lockfile"},
		},
		{
			name: "設定が文字列", content: "[tools]\ngo = \"1.27\"\n[settings]\nlockfile = true\nlocked = \"true\"\n",
			series: golang, want: []string{"[settings] が lockfile"},
		},
		{
			name: "設定が足りない", content: "[tools]\ngo = \"1.27\"\n[settings]\nlocked = true\n",
			series: golang, want: []string{"[settings] が lockfile"},
		},
		{
			name: "決めていない設定", content: "[tools]\ngo = \"1.27\"\n" + settings + "idiomatic_version_file_enable_tools = []\n",
			series: golang, want: []string{"[settings] が lockfile"},
		},
		{
			name:    "複数行の文字列に隠した [tools] は読まない",
			content: "min_version = '''\n[tools]\ngo = \"1.27\"\n[settings]\n'''\n[tools]\ngo = \"1.26\"\n" + settings,
			series:  map[string]string{"go": "1.26"}, want: []string{"min_version が"},
		},
		{
			name:    "使えない名前",
			content: "[tools]\n\"aqua:a/b\" = \"1\"\n-x = \"1\"\nGo = \"1\"\nx = \"1\"\nx- = \"1\"\n" + settings,
			series:  map[string]string{"x": "1", "x-": "1"},
			want:    []string{badTool + `"-x"`, badTool + `"Go"`, badTool + `"aqua:a/b"`},
		},
		{
			name: "名前に改行", content: "[tools]\n\"go\\n::warning::x\" = \"1.27\"\n" + settings,
			want: []string{badTool + `"go\n::warning::x"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			series, problems := misepin.ReadTOML(tt.content)
			if !maps.Equal(series, tt.series) {
				t.Errorf("ReadTOML() のツール = %q, want %q", series, tt.series)
			}
			checkProblems(t, problems, tt.want)
		})
	}
}

func TestReadTOMLVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		value string
		ok    bool
	}{
		{value: `"1"`, ok: true},
		{value: `"1.27"`, ok: true},
		{value: `"1.27.10"`, ok: true},
		{value: `""`},
		{value: `"latest"`},
		{value: `"^1.27"`},
		{value: `"v1.27"`},
		{value: `"1.27."`},
		{value: `".27"`},
		{value: `"1..27"`},
		{value: `"1-27"`},
		{value: `"1.27.x"`},
		{value: `"1.27 "`},
		{value: `"1.27\n"`},
		{value: `"1.27\r::warning::x"`},
		{value: "\"\"\"\n1.27\n\"\"\""},
		{value: "1.27"},
		{value: `["1.27"]`},
		{value: `{ version = "1.27" }`},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Parallel()
			series, problems := misepin.ReadTOML("[tools]\ngo = " + tt.value + "\n" + settings)
			var want []string
			if !tt.ok {
				want = []string{`名前 = "数字のバージョン" で書く: "go" = `}
			}
			if _, ok := series["go"]; ok != tt.ok {
				t.Errorf("ReadTOML() = %q, want go があるか = %v", series, tt.ok)
			}
			checkProblems(t, problems, want)
		})
	}
}

func TestSeries(t *testing.T) {
	t.Parallel()
	const content = "[tools]\ngo = \"1.27\"\nnode = \"latest\"\n" + settings
	const missing = "mise.toml の [tools] からバージョンを読めない: "
	tests := []struct {
		name, content, tool, want, wantErr string
	}{
		{name: "ある", content: content, tool: "go", want: "1.27"},
		{name: "無い", content: "[tools]\n" + settings, tool: "go", wantErr: missing + "go"},
		{
			name: "形が違う", content: content, tool: "node",
			wantErr: missing + "node\nmise.toml の [tools] は 名前 = \"数字のバージョン\" で書く: \"node\" = \"latest\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := misepin.Series(tt.content, tt.tool)
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if got != tt.want || gotErr != tt.wantErr {
				t.Errorf("Series() = %q, %q, want %q, %q", got, gotErr, tt.want, tt.wantErr)
			}
		})
	}
}
