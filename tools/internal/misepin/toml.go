// mise.toml と mise.lock を TOML として読み、CI と手元で決まった配布元の決まったバージョンだけが入る形かを確かめる。
// 行ごとに読むと、複数行の文字列などで検査の見る値と mise の使う値がずれるので、パーサーを通した値だけを見る。
// 構造体に入れると、大文字小文字の違うキーや知らないキーを黙って受け入れるので、map のまま確かめる
package misepin

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	tomlFile = "mise.toml"
	// mise.lock の lockfile_version 5 を読めて、locked が checksum を求める最初のバージョン
	minVersion = "2026.11.15"

	keyMinVersion = "min_version"
	keySettings   = "settings"
	keyTools      = "tools"
)

var (
	toolName       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	numericVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)
)

var errNoSeries = errors.New("mise.toml の [tools] からバージョンを読めない")

// 照合を緩めたり、.node-version などのファイルからもバージョンを読ませたりしないよう、値まで決める
func settings() map[string]any { return map[string]any{"locked": true, "lockfile": true} }

// mise.toml の [tools] の、ツールごとのバージョン（系列）と、形の問題を返す。問題のあるツールは含めない
func ReadTOML(content string) (map[string]string, []string) {
	root, err := decode(tomlFile, content)
	if err != nil {
		return nil, []string{err.Error()}
	}
	problems := unknownKeys(tomlFile, root, keyMinVersion, keySettings, keyTools)
	if v, ok := root[keyMinVersion]; ok && v != minVersion {
		problems = append(problems, fmt.Sprintf("mise.toml の min_version が %q でない: %s", minVersion, show(v)))
	}
	if got, ok := root[keySettings].(map[string]any); !ok || !maps.Equal(got, settings()) {
		problems = append(problems,
			"mise.toml の [settings] が lockfile = true と locked = true の 2 つだけでない: "+show(root[keySettings]))
	}
	tools, ok := root[keyTools].(map[string]any)
	if !ok {
		return nil, append(problems, "mise.toml に [tools] が無い")
	}
	series, bad := readTools(tools)

	return series, append(problems, bad...)
}

func readTools(tools map[string]any) (map[string]string, []string) {
	series := map[string]string{}
	var problems []string
	for _, name := range slices.Sorted(maps.Keys(tools)) {
		version, ok := tools[name].(string)
		if !ok || !toolName.MatchString(name) || !numericVersion.MatchString(version) {
			problems = append(problems, fmt.Sprintf(
				`mise.toml の [tools] は 名前 = "数字のバージョン" で書く: %q = %s`, name, show(tools[name])))

			continue
		}
		series[name] = version
	}

	return series, problems
}

// mise.toml の [tools] の、1 つのツールのバージョン（系列）
func Series(content, tool string) (string, error) {
	series, problems := ReadTOML(content)
	version, ok := series[tool]
	if !ok {
		return "", fmt.Errorf("%w: %s", errNoSeries, strings.Join(append([]string{tool}, problems...), "\n"))
	}

	return version, nil
}

func decode(file, content string) (map[string]any, error) {
	var root map[string]any
	if _, err := toml.Decode(content, &root); err != nil {
		return nil, fmt.Errorf("%s を TOML として読めない: %w", file, err)
	}

	return root, nil
}

func unknownKeys(where string, table map[string]any, known ...string) []string {
	var problems []string
	for _, k := range slices.Sorted(maps.Keys(table)) {
		if !slices.Contains(known, k) {
			problems = append(problems, fmt.Sprintf("%s に知らないキーがある: %q", where, k))
		}
	}

	return problems
}

// 値の改行をそのまま出すと、CI のログの行頭にワークフローコマンド（::warning:: など）を置けるので、
// Go の書き方にして 1 行で出す
func show(v any) string { return fmt.Sprintf("%#v", v) }
