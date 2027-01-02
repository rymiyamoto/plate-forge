package main

import (
	"path"
	"regexp"
	"strings"
)

// mise は mise.toml のほかにも設定ファイル・バージョンのファイル・タスクのディレクトリを探して読み、[env] の _.source・
// [hooks]・[tasks] はコマンドを動かせる。名前の一覧では網羅できない（mise のバージョンで増える）ので、落とすのは
// 知っているものだけにし、取り込む差分は人が読む前提にする。改行を含む名前でも . が合うよう (?s) を付ける
var (
	miseConfigName = regexp.MustCompile(`(?s)^\.?mise(rc)?(\..*)?\.(toml|lock)$|^\.?rtx(\..*)?\.toml$`)
	miseConfigDir  = regexp.MustCompile(`(^|/)\.config/mise|(^|/)\.?mise(-tasks)?/`)
	// git はディレクトリへのシンボリックリンクを 1 つのファイルとして並べ、リンク先の設定の名前は一覧に出ない
	miseLinkName = regexp.MustCompile(`(^|/)(\.config|\.?mise(-tasks)?)$`)
)

func checkOtherMiseFiles(r *repo) []string {
	var found []string
	for _, f := range r.files {
		if readByMise(f) || miseLinkName.MatchString(strings.ToLower(f)) && r.isSymlink(f) {
			found = append(found, f)
		}
	}
	var problems []string
	if len(found) > 0 {
		problems = append(problems, "mise.toml・mise.lock のほかに mise が読むファイルがある:\n"+strings.Join(found, "\n"))
	}
	for _, f := range []string{miseTOMLFile, miseLockFile} {
		if r.isSymlink(f) {
			problems = append(problems, f+" がシンボリックリンクになっている")
		}
	}

	return problems
}

// 大小文字を区別しないファイルシステムでも mise が読むので、小文字で比べる
func readByMise(f string) bool {
	p := strings.ToLower(f)
	if p == miseTOMLFile || p == miseLockFile {
		return false
	}
	n := path.Base(p)

	return miseConfigName.MatchString(n) || n == ".tool-versions" || n == ".node-version" || n == ".nvmrc" ||
		miseConfigDir.MatchString(p)
}
