package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

var errFakePin = errors.New("tool-pin.sh が落ちた")

// files を一時ディレクトリに書き、その名前を git ls-files の一覧として持つ repo を作る
func fakeRepo(t *testing.T, files map[string]string, pin func(args ...string) (string, error)) *repo {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return &repo{root: root, files: slices.Sorted(maps.Keys(files)), pin: pin}
}

// series だけを決まった値で返し、ほかは通す tool-pin.sh の代わり
func fakeSeries(series map[string]string) func(args ...string) (string, error) {
	return func(args ...string) (string, error) {
		if len(args) == 2 && args[0] == "series" {
			v, ok := series[args[1]]
			if !ok {
				return "", errFakePin
			}

			return v + "\n", nil
		}

		return "", nil
	}
}
