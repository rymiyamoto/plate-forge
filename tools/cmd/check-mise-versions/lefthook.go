package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	// メジャーで読み方が変わる書き方を見逃さないよう、lefthook 本体と同じメジャーにする
	"go.yaml.in/yaml/v3"
)

const lefthookConfig = "lefthook.yml"

// lefthook は lefthook・.lefthook・.config/lefthook の名前を yml・yaml・json・jsonc・
// toml で探し、-local の付いたものを後から重ねる。lefthook.yml のほかにあると
// min_version を別の値で上書きでき、名前によってはどれを読むかも変わるので、
// どこにあっても落とす（大小文字を区別しないファイルシステムのため小文字で比べる）
var lefthookConfigName = regexp.MustCompile(`^\.?lefthook(-local)?\.(ya?ml|jsonc?|toml)$`)

// extends・remotes は別のファイルや取ってきた設定を重ね、<< は別の写像を混ぜるので、どれも min_version を上書きできる
func forbiddenLefthookKeys() []string { return []string{"extends", "remotes", "<<"} }

func allowedLefthookHooks() []string { return []string{"pre-commit", "commit-msg", "pre-push"} }

// lefthook 2.3.3 の最上位のキーのうち、フックでないもの。これと許したフック以外はすべてフックとみなして止める
// （post-checkout.jobs のように点でつないだキーもフックとして読まれ、名前を並べて止めると漏れるため）。
// ai はエージェントのフックを登録するので入れない
func lefthookSettings() []string {
	return []string{
		"min_version", "output", "colors", "no_tty", "skip_lfs", "source_dir", "source_dir_local", "rc", "lefthook",
		"templates", "assert_lefthook_installed", "glob_matcher", "install_non_git_hooks", "no_auto_install",
		"telemetry", "$schema",
	}
}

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

func lefthookKeyProblem(name string) string {
	if slices.Contains(forbiddenLefthookKeys(), name) {
		return " min_version を上書きできるので使わない"
	}
	if slices.Contains(allowedLefthookHooks(), name) || slices.Contains(lefthookSettings(), name) {
		return ""
	}

	return "使わない。フックは " + strings.Join(allowedLefthookHooks(), "・") + " だけにする" +
		"（取り出しただけで他人のブランチのコマンドが動くものを入れないため）"
}

// 行で読んだ min_version を、YAML として読んだものとも突き合わせる（複数行の文字列やアンカーで
// 行の見た目と中身がずれるのを通さない）
func checkLefthookKeys(content string) []string {
	top, err := lefthookTopLevel(content)
	if err != nil {
		return []string{"lefthook.yml を YAML として読めない: " + err.Error()}
	}
	var problems []string
	var minVersions []string
	for pair := range slices.Chunk(top.Content, keyValue) {
		key, value := pair[0], pair[1]
		name := key.Value
		// キーを別名（*a）で書くと Value は別名のほうになるので、指す先の値で比べる
		if key.Alias != nil {
			name = key.Alias.Value
		}
		if reason := lefthookKeyProblem(name); reason != "" {
			problems = append(problems, fmt.Sprintf("lefthook.yml の %d 行目: %s は%s", key.Line, name, reason))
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

// 写像はキーと値を交互に並べて持つので、2 つずつ読む
const keyValue = 2

var errNotMapping = errors.New("最上位が写像（キー: 値）でない")

// 2 つ目の文書は lefthook が読まないかもしれないが、読む版があると検査をすり抜けるので、文書は 1 つだけにする
func lefthookTopLevel(content string) (*yaml.Node, error) {
	dec := yaml.NewDecoder(strings.NewReader(content))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("1 つ目の文書: %w", err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("文書（---）が 2 つ以上ある")
	}
	// 成功した Decode の結果は必ず中身を 1 つ持つ文書なので、中身の種類だけを見る
	if doc.Content[0].Kind != yaml.MappingNode {
		return nil, errNotMapping
	}

	return doc.Content[0], nil
}
