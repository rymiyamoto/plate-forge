package main

import (
	"testing"
)

func TestCommand(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		script  string
		wantOut string
		// 空なら成功する
		wantErr string
	}{
		{name: "成功は標準出力を返す", script: "echo out; echo err >&2", wantOut: "out\n"},
		{name: "落ちたら標準エラーの中身を理由にする", script: "echo out; printf ' 理由 \\n\\n' >&2; exit 1", wantErr: "理由"},
		{name: "標準エラーが空ならコマンドと終了コード", script: "exit 3", wantErr: "sh -c exit 3: exit status 3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out, err := command(t.Context(), t.TempDir(), "sh", "-c", tt.script)
			if tt.wantErr == "" {
				if err != nil || out != tt.wantOut {
					t.Errorf("command() = (%q, %v), want (%q, nil)", out, err, tt.wantOut)
				}

				return
			}
			if err == nil || err.Error() != tt.wantErr || out != "" {
				t.Errorf("command() = (%q, %v), want (\"\", %q)", out, err, tt.wantErr)
			}
		})
	}
}
