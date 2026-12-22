// macOS の sh は UTF-8 の環境だと、$tool（ のように続く ASCII 以外の文字の一部まで変数の名前として読み、
// set -u で落ちる。CI の ubuntu の sh では起きないので、字面で見つける
package shellvar

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// 波括弧の無い $名前 の直後に ASCII 以外の文字が続く所を「行: $名前」で返す。
// 引用符は追わないので、展開されない '…' の中のものも返す。# で始まる行はヒアドキュメントの中でも飛ばす
func Ambiguous(script string) []string {
	var found []string
	number := 0
	for line := range strings.Lines(script) {
		number++
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") {
			continue
		}
		for _, name := range inLine(line) {
			found = append(found, fmt.Sprintf("%d: $%s", number, name))
		}
	}

	return found
}

func inLine(line string) []string {
	var names []string
	for line != "" {
		i := strings.IndexAny(line, `\$`)
		if i < 0 {
			break
		}
		mark, rest := line[i], line[i+1:]
		// \ の次の文字と、$$（プロセス番号）の 2 つ目の $ は、展開の始まりではない
		if rest != "" && (mark == '\\' || rest[0] == '$') {
			line = rest[1:]

			continue
		}
		name := rest[:nameLen(rest)]
		line = rest[len(name):]
		if name != "" && line != "" && line[0] >= utf8.RuneSelf {
			names = append(names, name)
		}
	}

	return names
}

// $1 や $# のような 1 文字の変数は後ろの文字を名前に含めないので、0 を返す
func nameLen(s string) int {
	for i := range len(s) {
		c := s[i]
		letter := c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
		if !letter && (i == 0 || c < '0' || '9' < c) {
			return i
		}
	}

	return len(s)
}
