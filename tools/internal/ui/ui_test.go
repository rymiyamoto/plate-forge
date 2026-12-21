package ui_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

func TestDecorated(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		terminal bool
		noColor  string
		want     bool
	}{
		{name: "端末で NO_COLOR なし", terminal: true, noColor: "", want: true},
		{name: "端末で NO_COLOR=1", terminal: true, noColor: "1", want: false},
		{name: "端末で NO_COLOR=0 も値があれば外す", terminal: true, noColor: "0", want: false},
		{name: "端末でない", terminal: false, noColor: "", want: false},
		{name: "端末でなく NO_COLOR あり", terminal: false, noColor: "1", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			getenv := func(k string) string {
				if k == "NO_COLOR" {
					return tt.noColor
				}

				return "x"
			}
			if got := ui.Decorated(tt.terminal, getenv); got != tt.want {
				t.Errorf("Decorated(%v, NO_COLOR=%q) = %v, want %v", tt.terminal, tt.noColor, got, tt.want)
			}
		})
	}
}

func TestIsTerminal(t *testing.T) {
	t.Parallel()
	regular, err := os.Create(filepath.Join(t.TempDir(), "f"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = regular.Close() })
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })
	closed, err := os.Create(filepath.Join(t.TempDir(), "closed"))
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		f    *os.File
	}{
		{name: "ふつうのファイル", f: regular},
		{name: "パイプ", f: w},
		{name: "閉じたファイル", f: closed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if ui.IsTerminal(tt.f) {
				t.Errorf("IsTerminal(%s) = true, want false", tt.name)
			}
		})
	}
}

type report struct {
	title    string
	problems []string
	want     bool
}

func TestSteps(t *testing.T) {
	t.Parallel()
	reports := []report{
		{title: "通る", want: true},
		{title: "落ちる", problems: []string{"1 行", "2 行目の前\n2 行目の後"}, want: false},
		{title: "空の一覧は通る", problems: []string{}, want: true},
	}
	tests := []struct {
		name      string
		decorated bool
		wantOut   string
		wantErr   string
	}{
		{
			name:      "飾らない",
			decorated: false,
			wantOut:   "[1/3] OK 通る\n[2/3] NG 落ちる\n[3/3] OK 空の一覧は通る\nOK 終わり\n",
			wantErr:   "      1 行\n      2 行目の前\n      2 行目の後\nNG 止める\n",
		},
		{
			name:      "飾る",
			decorated: true,
			wantOut: "[1/3] \x1b[32m✅\x1b[0m 通る\n[2/3] \x1b[31m❌\x1b[0m 落ちる\n" +
				"[3/3] \x1b[32m✅\x1b[0m 空の一覧は通る\n\x1b[32m✅\x1b[0m 終わり\n",
			wantErr: "      \x1b[2m1 行\x1b[0m\n      \x1b[2m2 行目の前\x1b[0m\n      \x1b[2m2 行目の後\x1b[0m\n" +
				"\x1b[31m❌\x1b[0m 止める\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out, errOut bytes.Buffer
			p := ui.New(&out, &errOut, tt.decorated)
			steps := p.Steps(len(reports))
			for _, r := range reports {
				if got := steps.Report(r.title, r.problems); got != r.want {
					t.Errorf("Report(%q) = %v, want %v", r.title, got, r.want)
				}
			}
			p.Succeed("終わり")
			p.Fail("止める")
			if got := out.String(); got != tt.wantOut {
				t.Errorf("out = %q, want %q", got, tt.wantOut)
			}
			if got := errOut.String(); got != tt.wantErr {
				t.Errorf("errOut = %q, want %q", got, tt.wantErr)
			}
		})
	}
}
