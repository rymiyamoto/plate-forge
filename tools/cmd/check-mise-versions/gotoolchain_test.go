package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestGoToolchainProblems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// func f() { … } の中身。行の番号は中身の 1 行目を 1 と数える
		body string
		want []int
	}{
		{
			name: "wasmtool の書き方は通す",
			body: "_, _ = b.command(ctx, command.Call{\n" +
				"\tDir: b.abs(coreDir), Env: []string{\"GOTOOLCHAIN=local\"}, Name: b.tool, Stream: true,\n})",
		},
		{name: "2 つ並ぶ", body: "a, b := []string{\"GOTOOLCHAIN=local\"}, []string{\"GOTOOLCHAIN=local\"}"},
		{name: "var の宣言", body: "var e = []string{\"GOTOOLCHAIN=local\"}"},
		{name: "ほかの要素と並ぶ", body: "e := []string{\"GOFLAGS=-x\", \"GOTOOLCHAIN=local\"}"},
		{name: "raw 文字列も値で見る", body: "e := []string{`GOTOOLCHAIN=local`}"},
		{name: "関係のない文字列", body: "e := \"GOFLAGS=-x\""},
		{name: "コメントは見ない", body: "// GOTOOLCHAIN=auto\ne := 1"},
		{name: "local 以外の値", body: "e := []string{\"GOTOOLCHAIN=auto\"}", want: []int{1}},
		{name: "local の後ろに足す", body: "e := []string{\"GOTOOLCHAIN=local+auto\"}", want: []int{1}},
		{name: "local の前に空白", body: "e := []string{\" GOTOOLCHAIN=local\"}", want: []int{1}},
		{name: "小文字", body: "e := \"gotoolchain=auto\"", want: []int{1}},
		{name: "エスケープで書く", body: "e := \"GO\\x54OOLCHAIN=auto\"", want: []int{1}},
		{name: "raw 文字列の別の値", body: "e := []string{`GOTOOLCHAIN=auto`}", want: []int{1}},
		{name: "名前と値を分ける", body: "os.Setenv(\"GOTOOLCHAIN\", \"auto\")", want: []int{1}},
		{name: "文字列だけ", body: "e := \"GOTOOLCHAIN=local\"", want: []int{1}},
		{name: "[0] と + でつなぐ", body: "e := []string{\"GOTOOLCHAIN=local\"}[0] + \"+auto\"", want: []int{1}},
		{name: "[]string{…} を + でつなぐ", body: "e := []string{\"GOTOOLCHAIN=local\"} + x", want: []int{1}},
		{name: "[]string{…} の . ", body: "e := []string{\"GOTOOLCHAIN=local\"}.x", want: []int{1}},
		{name: "[]string{…} のスライス式", body: "e := []string{\"GOTOOLCHAIN=local\"}[:]", want: []int{1}},
		{name: "[]string{…} を関数の引数に", body: "f([]string{\"GOTOOLCHAIN=local\"})", want: []int{1}},
		{name: "[]string{…} を括弧で囲む", body: "e := ([]string{\"GOTOOLCHAIN=local\"})", want: []int{1}},
		{name: "[]string{…} を返す", body: "return []string{\"GOTOOLCHAIN=local\"}", want: []int{1}},
		{name: "括弧で囲んでつなぐ", body: "e := (\"GOTOOLCHAIN=local\") + \"+auto\"", want: []int{1}},
		{name: "fmt.Sprint でつなぐ", body: "e := fmt.Sprint(\"GOTOOLCHAIN=local\", \"+auto\")", want: []int{1}},
		{
			name: "strings.Join でつなぐ", body: "e := strings.Join([]string{\"GOTOOLCHAIN=local\", \"+auto\"}, \"\")",
			want: []int{1},
		},
		{name: "/* */ を挟んで + でつなぐ", body: "e := \"GOTOOLCHAIN=local\" /* x */ + \"+auto\"", want: []int{1}},
		{name: "行末の + と次の行", body: "e := \"GOTOOLCHAIN=local\" +\n\t\"+auto\"", want: []int{1}},
		{name: "[]string でない型", body: "e := X{\"GOTOOLCHAIN=local\"}", want: []int{1}},
		{name: "長さのある配列", body: "e := [1]string{\"GOTOOLCHAIN=local\"}", want: []int{1}},
		{name: "string より前の名前の要素の型", body: "e := []any{\"GOTOOLCHAIN=local\"}", want: []int{1}},
		{name: "string より後ろの名前の要素の型", body: "e := []stringer{\"GOTOOLCHAIN=local\"}", want: []int{1}},
		{name: "数や文字のリテラルは見ない", body: "e, r := 1, 'G'"},
		{name: "型を省いた内側の複合リテラル", body: "e := [][]string{{\"GOTOOLCHAIN=local\"}}", want: []int{1}},
		{name: "map のキー", body: "e := map[string]bool{\"GOTOOLCHAIN=local\": true}", want: []int{1}},
		{name: "添字つきの要素", body: "e := []string{0: \"GOTOOLCHAIN=local\"}", want: []int{1}},
		{name: "[]string{…} を map のキーに", body: "e := T{[]string{\"GOTOOLCHAIN=local\"}: 1}", want: []int{1}},
		{
			name: "行の番号を数える", body: "a := \"GOTOOLCHAIN=auto\"\nb := 1\nc := \"GOTOOLCHAIN=auto\"",
			want: []int{1, 3},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// 中身の 1 行目はファイルの 4 行目
			const offset = 3
			got := goToolchainProblems("tools/a.go", "package p\n\nfunc f() {\n"+tt.body+"\n}\n")
			want := make([]string, 0, len(tt.want))
			for _, l := range tt.want {
				want = append(want, fmt.Sprintf("tools/a.go:%d: %s", l+offset, reasonInstall))
			}
			if !slices.Equal(got, want) {
				t.Errorf("goToolchainProblems() = %q, want %q", got, want)
			}
		})
	}
}

func TestGoToolchainProblemsUnparsable(t *testing.T) {
	t.Parallel()
	got := goToolchainProblems("tools/a.go", "package p\nfunc {")
	if len(got) != 1 || !strings.HasPrefix(got[0], "tools/a.go: Go として読めないので入れ方を確かめられない（") {
		t.Errorf("goToolchainProblems() = %q, want 読めない理由 1 つ", got)
	}
}
