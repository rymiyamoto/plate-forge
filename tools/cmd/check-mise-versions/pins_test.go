package main

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestCheckPins(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		miseTOML string
		// tool-pin.sh を落とす「platform 道具」
		fail      map[string]string
		wantTools []string
		want      []string
	}{
		{
			name:     "mise.toml が空でも CI の道具は見る",
			miseTOML: "",
			wantTools: []string{
				"actionlint", "go", "golangci-lint", "lychee", "node", "shellcheck", "shfmt", "tinygo", "zizmor",
			},
		},
		{
			name:     "mise.toml の道具を足し、重ねて数えない",
			miseTOML: "[tools]\ngo = \"1.27\"\njq = \"1.8.2\"\nlefthook = \"2.3.3\"\n",
			wantTools: []string{
				"actionlint", "go", "golangci-lint", "jq", "lefthook", "lychee", "node", "shellcheck", "shfmt", "tinygo", "zizmor",
			},
		},
		{
			name:     "落ちた理由を順に返し、同じ理由は 1 つにする",
			miseTOML: "[tools]\njq = \"1.8.2\"\n",
			fail:     map[string]string{"linux-x64 jq": "jq が読めない", "macos-arm64 jq": "jq が読めない", "macos-x64 go": "go の URL"},
			wantTools: []string{
				"actionlint", "go", "golangci-lint", "jq", "lychee", "node", "shellcheck", "shfmt", "tinygo", "zizmor",
			},
			want: []string{"go の URL", "jq が読めない"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			calls := map[string][]string{}
			pin := func(args ...string) (string, error) {
				mu.Lock()
				calls[args[1]] = append(calls[args[1]], args[0])
				mu.Unlock()
				if msg, ok := tt.fail[strings.Join(args, " ")]; ok {
					return "", errors.New(msg)
				}

				return "", nil
			}
			got := checkPins(fakeRepo(t, nil, pin), tt.miseTOML)
			if !slices.Equal(got, tt.want) {
				t.Errorf("checkPins() = %q, want %q", got, tt.want)
			}
			tools := make([]string, 0, len(calls))
			for tool, ps := range calls {
				tools = append(tools, tool)
				slices.Sort(ps)
				if want := slices.Sorted(slices.Values(platforms())); !slices.Equal(ps, want) {
					t.Errorf("%s の platform = %q, want %q", tool, ps, want)
				}
			}
			slices.Sort(tools)
			if !slices.Equal(tools, tt.wantTools) {
				t.Errorf("確かめた道具 = %q, want %q", tools, tt.wantTools)
			}
		})
	}
}
