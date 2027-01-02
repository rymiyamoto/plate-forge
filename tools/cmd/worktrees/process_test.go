package main

import (
	"testing"
)

func TestProcessInside(t *testing.T) {
	t.Parallel()
	entry := func(pid, parent, cwd string) string { return "p" + pid + "\nR" + parent + "\nfcwd\nn" + cwd + "\n" }
	self := entry("10", "1", `/r/w a\nb`)
	const noLsof, noBase = "使っているプロセスを読めない（lsof が無い・動かないなど）: ", "調べる場所が出力に無い"
	tests := []struct {
		name, out, status string
		want, wantErr     string
	}{
		{name: "いない", out: self, status: "0"},
		{name: "同じ場所", out: self + entry("20", "1", `/r/w a\nb`), status: "0", want: "20"},
		{name: "下", out: entry("20", "1", `/r/w a\nb/c`) + self, status: "0", want: "20"},
		{name: "名前の先頭だけが同じ、隣のディレクトリ", out: self + entry("20", "1", `/r/w a\nb2`), status: "0"},
		{name: "上", out: self + entry("20", "1", "/r"), status: "0"},
		{name: "調べるための子と孫", out: self + entry("11", "10", `/r/w a\nb`) + entry("12", "11", `/r/w a\nb`), status: "0"},
		{name: "一部を読めない", out: self + entry("20", "1", `/r/w a\nb`), status: "1", want: "20"},
		{name: "途中で落ちた", out: self, status: "2", wantErr: noLsof + "status 2"},
		{name: "基準が無い", out: entry("20", "1", "/r"), status: "0", wantErr: noLsof + noBase},
		{name: "基準の場所を読めない", out: "p10\nR1\nfcwd\n", status: "1", wantErr: noLsof + noBase},
		{name: "プロセスの前の項目", out: "n/x\n" + self, status: "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := processInside("10\n" + tt.out + "status " + tt.status + "\n")
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if got != tt.want || gotErr != tt.wantErr {
				t.Errorf("= %q, %q, want %q, %q", got, gotErr, tt.want, tt.wantErr)
			}
		})
	}
}
