package main

import (
	"debug/buildinfo"
	"os"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

// 本体が設定を読むメジャーが分からない（1 つも無い・2 つ以上ある）ときも、黙って通さず落とす
func sameYAMLMajor(deps []*debug.Module, checker string) bool {
	yamls := slices.DeleteFunc(slices.Clone(deps), func(d *debug.Module) bool {
		return !strings.HasPrefix(d.Path, "go.yaml.in/yaml/")
	})

	return len(yamls) == 1 && yamls[0].Path == checker
}

func TestSameYAMLMajor(t *testing.T) {
	t.Parallel()
	const v3, v4, other = "go.yaml.in/yaml/v3", "go.yaml.in/yaml/v4", "github.com/goccy/go-yaml"
	tests := []struct {
		name    string
		deps    []*debug.Module
		checker string
		want    bool
	}{
		{name: "同じ", deps: []*debug.Module{{Path: other}, {Path: v3}}, checker: v3, want: true},
		{name: "本体だけ上がった", deps: []*debug.Module{{Path: v4}}, checker: v3},
		{name: "検査だけ上げた", deps: []*debug.Module{{Path: v3}}, checker: v4},
		{name: "本体に 2 つある", deps: []*debug.Module{{Path: v3}, {Path: v4}}, checker: v3},
		{name: "本体が別のライブラリに替えた", deps: []*debug.Module{{Path: other}}, checker: v3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := sameYAMLMajor(tt.deps, tt.checker); got != tt.want {
				t.Errorf("sameYAMLMajor() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestLefthookYAMLMajor(t *testing.T) {
	t.Parallel()
	content, err := (&repo{root: repoRoot}).read(lefthookConfig)
	if err != nil {
		t.Fatal(err)
	}
	// mise.toml の版と同じことは checkLefthookMinVersion が見る
	version, ok := lefthookMinVersion(content)
	if !ok {
		t.Fatal("lefthook.yml の min_version を読めない")
	}
	// PATH の lefthook は mise の shim や別の版のことがあるので、版を指定して mise に聞く
	bin, err := newCommander(os.Environ())(t.Context(), repoRoot, "mise", "which", "-t", "lefthook@"+version, "lefthook")
	if err != nil {
		t.Skipf("mise で入れた lefthook %s が見つからない: %v", version, err)
	}
	info, err := buildinfo.ReadFile(strings.TrimSpace(bin))
	if err != nil {
		t.Fatalf("lefthook %s の依存を読めない: %v", version, err)
	}
	checker := reflect.TypeOf(lefthookTopLevel).Out(0).Elem().PkgPath()
	if !sameYAMLMajor(info.Deps, checker) {
		t.Errorf("lefthook.go の import（%s）を、lefthook %s が設定を読む YAML に合わせる（go version -m %s で見る）",
			checker, version, strings.TrimSpace(bin))
	}
}
