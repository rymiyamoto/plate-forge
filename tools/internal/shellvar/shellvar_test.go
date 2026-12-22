package shellvar_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/shellvar"
)

// go test はモジュールの外のファイルが変わっても前の結果を使い回すので、tools/ の中に置いたリンクを通して読む
const scripts = "testdata/scripts"

func TestScripts(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(scripts)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".sh" {
			continue
		}
		checked++
		content, err := os.ReadFile(filepath.Join(scripts, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range shellvar.Ambiguous(string(content)) {
			t.Errorf(".github/scripts/%s:%s の直後に ASCII 以外の文字が続く（${名前} と書く）", e.Name(), found)
		}
	}
	if checked == 0 {
		t.Error(".github/scripts に .sh が無い")
	}
}

func TestAmbiguous(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, script string
		want         []string
	}{
		{name: "空"},
		{name: "全角の括弧", script: `echo "$tool（x）"`, want: []string{"1: $tool"}},
		{name: "ASCII でない最初の文字", script: "echo \"$a\u0080\"", want: []string{"1: $a"}},
		{name: "ASCII の最後の文字", script: "echo \"$a\u007f\""},
		{name: "名前に使える文字の端", script: `echo "$_azAZ09あ"`, want: []string{"1: $_azAZ09"}},
		{name: "1 文字の名前", script: `echo $aあ $zあ $Aあ $Zあ $_あ`, want: []string{"1: $a", "1: $z", "1: $A", "1: $Z", "1: $_"}},
		{name: "名前に使えない文字をはさむ", script: "echo $a/あ $a:あ $a@あ $a[あ $a`あ $a{あ"},
		{name: "波括弧", script: `echo "${tool}（x）"`},
		{name: "波括弧の中の既定値", script: `echo "${x:-$tool（}"`, want: []string{"1: $tool"}},
		{name: "空白・引用符・行末が続く", script: "echo \"$tool あ\" \"$tool\"あ $tool\nあ $tool"},
		{name: "特殊変数", script: `echo "$0あ $1あ $9あ $#あ $?あ $*あ $@あ $!あ $-あ"`},
		{name: "数字の後ろの文字は名前でない", script: `echo "$1aあ"`},
		{name: "プロセス番号の後ろの文字は名前でない", script: `echo "$$toolあ"`},
		{name: "プロセス番号の後ろの変数", script: `echo "$$$toolあ"`, want: []string{"1: $tool"}},
		{name: "名前の無い $", script: `echo "$あ" $`},
		{name: "エスケープした $", script: `echo "\$toolあ"`},
		{name: "エスケープした \\ の後ろの変数", script: `echo "\\$toolあ"`, want: []string{"1: $tool"}},
		{name: "エスケープした \\ と $", script: `echo "\\\$toolあ"`},
		{name: "エスケープした $ の後ろの変数", script: `echo "\$$toolあ"`, want: []string{"1: $tool"}},
		{name: "末尾の \\", script: `echo \`},
		{name: "続けて 2 つ", script: `echo "$a$bあ$c、"`, want: []string{"1: $b", "1: $c"}},
		{name: "コメント行", script: "# $toolあ\n \t# $toolあ\n#$toolあ"},
		{name: "行末のコメントは飛ばさない", script: `x=1 # $toolあ`, want: []string{"1: $tool"}},
		{name: "単一引用符の中も返す", script: `echo '$toolあ'`, want: []string{"1: $tool"}},
		{name: "行の番号", script: "#!/bin/sh\n\necho $aあ\r\n\t$bあ\n", want: []string{"3: $a", "4: $b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := shellvar.Ambiguous(tt.script); !slices.Equal(got, tt.want) {
				t.Errorf("Ambiguous(%q) = %q, want %q", tt.script, got, tt.want)
			}
		})
	}
}
