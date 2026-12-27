package main

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

const lefthookConfig = "lefthook.yml"

// lefthook は lefthook・.lefthook・.config/lefthook の名前を yml・yaml・json・jsonc・
// toml で探し、-local の付いたものを後から重ねる。lefthook.yml のほかにあると
// min_version を別の値で上書きでき、名前によってはどれを読むかも変わるので、
// どこにあっても落とす（大小文字を区別しないファイルシステムのため小文字で比べる）
var lefthookConfigName = regexp.MustCompile(`^\.?lefthook(-local)?\.(ya?ml|jsonc?|toml)$`)

// extends・remotes は別のファイルや取ってきた設定を重ね、<< は別の写像を混ぜるので、どれも min_version を上書きできる
func forbiddenLefthookKeys() []string { return []string{"extends", "remotes", "<<"} }

func checkLefthookFiles(r *repo) []string {
	var problems []string
	var others []string
	for _, f := range r.files {
		if f != lefthookConfig && lefthookConfigName.MatchString(strings.ToLower(path.Base(f))) {
			others = append(others, f)
		}
	}
	if others != nil {
		problems = append(problems, "lefthook.yml のほかに lefthook が読む設定ファイルがある:\n"+strings.Join(others, "\n"))
	}
	content, err := r.read(lefthookConfig)
	// lefthook.yml が無いことは整合の検査で落とす
	if errors.Is(err, fs.ErrNotExist) {
		return problems
	}
	if err != nil {
		return append(problems, err.Error())
	}

	return append(problems, checkLefthookKeys(content)...)
}

// 行で読んだ min_version を、YAML として読んだものとも突き合わせる（複数行の文字列やアンカーで
// 行の見た目と中身がずれるのを通さない）
func checkLefthookKeys(content string) []string {
	top, err := yamlTopLevel(content)
	if err != nil {
		return []string{"lefthook.yml を YAML として読めない: " + err.Error()}
	}
	var problems []string
	var minVersions []string
	for pair := range slices.Chunk(top.Content, keyValue) {
		key, value := pair[0], pair[1]
		name := resolveAlias(key).Value
		if slices.Contains(forbiddenLefthookKeys(), name) {
			problems = append(problems, fmt.Sprintf("lefthook.yml の %d 行目: %s は min_version を上書きできるので使わない",
				key.Line, name))
		}
		if name == "min_version" {
			minVersions = append(minVersions, value.Value)
		}
	}
	lineValue, ok := lefthookMinVersion(content)
	if ok && (len(minVersions) != 1 || minVersions[0] != lineValue) {
		problems = append(problems, fmt.Sprintf("lefthook.yml の min_version を YAML として読むと %q で、行で読んだ %s と違う",
			strings.Join(minVersions, " "), lineValue))
	}

	return problems
}
