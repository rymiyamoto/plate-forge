package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
)

func TestUsage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{name: "引数なし", code: exitUsage, want: usageLine},
		{name: "知らない処理", args: []string{"remove"}, code: exitUsage, want: "知らない処理: remove\n" + usageLine},
		{name: "余分な引数", args: []string{"clean", "a"}, code: exitUsage, want: usageLine},
		{
			name: "知らないフラグ", args: []string{"check", "-force"}, code: exitUsage,
			want: "flag provided but not defined: -force\n",
		},
		{name: "ヘルプ", args: []string{"clean", "-h"}, want: usageLine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, nil)
			got := f.run(t, f.fake.Command, tt.args...)
			if got.code != tt.code || !strings.HasPrefix(got.errOut, tt.want) || len(f.fake.Calls()) != 0 {
				t.Errorf("= %+v, 呼んだもの %q\nwant %d, %q", got, f.fake.Calls(), tt.code, tt.want)
			}
		})
	}
}

func TestCLIRoot(t *testing.T) {
	t.Parallel()
	errWd := errors.New("wd")
	root := repotest.NewRoot(t)
	tests := []struct {
		name  string
		getwd func() (string, error)
		want  string
	}{
		{name: "場所を読めない", getwd: func() (string, error) { return "", errWd }, want: "NG 今いるディレクトリを読めない: wd\n"},
		{
			name: "最上位でない", getwd: func() (string, error) { return root, nil },
			want: fmt.Sprintf("NG 最上位を決められない: リポジトリの最上位で実行する（make -C <repo>）: %s\n", filepath.Dir(root)),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			errOut, err := os.Create(filepath.Join(t.TempDir(), "err"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = errOut.Close() }()
			f := newFixture(t, nil)
			d := deps{getwd: tt.getwd, now: testNow, command: f.fake.Command}
			code := cli(t.Context(), []string{"worktrees", "clean"}, errOut, errOut, os.Getenv, d)
			got, err := os.ReadFile(errOut.Name())
			if err != nil {
				t.Fatal(err)
			}
			if code != 1 || string(got) != tt.want {
				t.Errorf("= %d, %q, want 1, %q", code, got, tt.want)
			}
		})
	}
}
