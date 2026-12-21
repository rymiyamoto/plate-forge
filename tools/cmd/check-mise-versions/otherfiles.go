package main

import (
	"path"
	"regexp"
	"strings"
)

// mise は mise.toml のほかにも設定ファイル・版のファイル・タスクのディレクトリを探して読み、[env] の _.source・
// [hooks]・[tasks] はコマンドを動かせる。名前の一覧で塞ぐのは網羅できない（mise の版で増える）ので、知っているものを
// 落とすだけで、取り込む差分は読む前提にする。改行を含む名前でも . が合うよう (?s) を付ける
var (
	miseConfigName = regexp.MustCompile(`(?s)^\.?mise(rc)?(\..*)?\.(toml|lock)$|^\.?rtx(\..*)?\.toml$`)
	miseConfigDir  = regexp.MustCompile(`(^|/)\.config/mise|(^|/)\.?mise(-tasks)?/`)
)

func checkOtherMiseFiles(files []string) []string {
	var found []string
	for _, f := range files {
		if readByMise(f) {
			found = append(found, f)
		}
	}
	if len(found) == 0 {
		return nil
	}

	return []string{"mise.toml・mise.lock・.node-version のほかに mise が読むファイルがある:\n" + strings.Join(found, "\n")}
}

// 大小文字を区別しないファイルシステムでも mise が読むので、小文字で比べる
func readByMise(f string) bool {
	p := strings.ToLower(f)
	if p == miseTOMLFile || p == "mise.lock" || p == nodeVersionFile {
		return false
	}
	n := path.Base(p)

	return miseConfigName.MatchString(n) || n == ".tool-versions" || n == nodeVersionFile || n == ".nvmrc" ||
		miseConfigDir.MatchString(p)
}
