package main

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/misepin"
)

// misepin のテストと同じ mise.toml と mise.lock
func validPins(t *testing.T) map[string]string {
	t.Helper()
	testdata := os.DirFS("../../internal/misepin/testdata")
	pins := map[string]string{}
	for name, file := range map[string]string{miseTOMLFile: "valid.toml", miseLockFile: "valid.lock"} {
		b, err := fs.ReadFile(testdata, file)
		if err != nil {
			t.Fatal(err)
		}
		pins[name] = string(b)
	}

	return pins
}

func TestCheckPins(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// mise.lock だけから消すもの
		lockWithout string
		want        []string
	}{
		{name: "通る"},
		{name: "mise.lock の問題", lockWithout: goLockBackend, want: []string{
			"mise.lock の go の backend が core:go でない: <nil>", lockHint,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pins := validPins(t)
			series, _ := misepin.ReadTOML(pins[miseTOMLFile])
			lock := strings.Replace(pins[miseLockFile], tt.lockWithout, "", 1)
			if got := checkPins(fakeRepo(t, map[string]string{miseLockFile: lock}), series); !slices.Equal(got, tt.want) {
				t.Errorf("checkPins() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCheckPinsMissingLock(t *testing.T) {
	t.Parallel()
	got := checkPins(fakeRepo(t, nil), nil)
	if len(got) != 1 || !strings.HasPrefix(got[0], "mise.lock を読めない: ") {
		t.Errorf("checkPins() = %q, want mise.lock を読めないこと", got)
	}
}

func TestCheckCITools(t *testing.T) {
	t.Parallel()
	tests := []struct {
		tool string
		ok   bool
	}{
		{tool: "go"},
		{tool: "tinygo"},
		{tool: "golangci-lint"},
		{tool: "node"},
		{tool: "actionlint"},
		{tool: "shellcheck"},
		{tool: "shfmt"},
		{tool: "zizmor"},
		{tool: "lychee"},
		// CI で入れないツール
		{tool: "scorecard", ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			t.Parallel()
			series, _ := misepin.ReadTOML(validPins(t)[miseTOMLFile])
			delete(series, tt.tool)
			var want []string
			if !tt.ok {
				want = []string{"mise.toml の [tools] から " + tt.tool + " のバージョンを読めない"}
			}
			if got := checkCITools(series); !slices.Equal(got, want) {
				t.Errorf("checkCITools() = %q, want %q", got, want)
			}
		})
	}
}
