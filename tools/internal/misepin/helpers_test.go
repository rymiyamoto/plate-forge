package misepin_test

import (
	"strings"
	"testing"
)

// 理由の数と、それぞれが want を含むことを見る。改行を含む値も 1 行で出ていることを合わせて確かめる
func checkProblems(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("理由 = %q, want %d 件 %q", got, len(want), want)
	}
	for i, w := range want {
		if !strings.Contains(got[i], w) || strings.ContainsAny(got[i], "\r\n") {
			t.Errorf("理由[%d] = %q, want 1 行で %q を含む", i, got[i], w)
		}
	}
}
