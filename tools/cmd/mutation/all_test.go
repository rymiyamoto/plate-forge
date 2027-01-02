package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

func TestAll(t *testing.T) {
	t.Parallel()
	core, tools := gomuKey("packages/core", " "+notIncremental), gomuKey("tools", " "+notIncremental)
	scopeCore, scopeTools := scopeKey("packages/core"), scopeKey("tools")
	effects := map[string]effect{
		installKey: installEffect,
		core:       reportEffect("packages/core", "core report\n"),
		tools:      reportEffect("tools", "tools report\n"),
	}
	tests := []struct {
		name    string
		replies map[string]reply
		effects map[string]effect
		// この呼び出しの最中に止められたことにする（空なら止めない）
		cancelAt  string
		wantCalls []string
		wantOut   string
		wantErr   string
		wantCode  int
	}{
		{
			name: "通る", effects: effects,
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey, scopeCore, scopeTools,
				core, tools},
			wantOut: preparedOut + "core report\n[4/5] OK gomu（packages/core）\n" +
				"tools report\n[5/5] OK gomu（tools）\nOK ミューテーションテストのゲートを通った\n",
		},
		{
			name: "gomu が落ちても残りを実行する", effects: effects, replies: map[string]reply{core: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey, scopeCore, scopeTools,
				core, tools},
			wantOut: preparedOut + "core report\n[4/5] NG gomu（packages/core）\n" +
				"tools report\n[5/5] OK gomu（tools）\n",
			wantErr: "      exit status 1\nNG ミューテーションテストのゲートで落ちた\n", wantCode: 1,
		},
		{
			name: "テストが落ちたら gomu は実行しない", effects: effects, replies: map[string]reply{testToolsKey: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey},
			wantOut:   "[1/5] OK " + installTitle + "\n[2/5] NG " + testTitle + "\n",
			wantErr:   "      tools: exit status 1\nNG テストが落ちたので gomu は実行しない\n", wantCode: 1,
		},
		{
			name: "1 つ目の gomu で止められたら残りを実行しない", effects: effects, cancelAt: core,
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey, scopeCore, scopeTools,
				core},
			wantOut: preparedOut + "core report\n[4/5] OK gomu（packages/core）\n",
			wantErr: "NG 止められた\n", wantCode: 1,
		},
		{
			name: "最後の gomu で止められる", effects: effects, cancelAt: tools,
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey, scopeCore, scopeTools,
				core, tools},
			wantOut: preparedOut + "core report\n[4/5] OK gomu（packages/core）\n" +
				"tools report\n[5/5] OK gomu（tools）\n",
			wantErr: "NG 止められた\n", wantCode: 1,
		},
		{
			name: "止められた gomu が落ちたら、その手順の理由は残しゲートで落ちたとは出さない", effects: effects, cancelAt: core,
			replies: map[string]reply{core: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey, scopeCore, scopeTools,
				core},
			wantOut: preparedOut + "core report\n[4/5] NG gomu（packages/core）\n",
			wantErr: "      exit status 1\nNG 止められた\n", wantCode: 1,
		},
		{
			name: "gomu を入れられなければテストも実行しない", replies: map[string]reply{installKey: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, installKey},
			wantOut:   "[1/5] NG " + installTitle + "\n",
			wantErr:   "      exit status 1\nNG gomu を入れられないので止めた\n", wantCode: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, tt.replies, tt.effects)
			f.cancelAt = tt.cancelAt
			got := f.run("all")
			if got.code != tt.wantCode || got.out != tt.wantOut || got.errOut != tt.wantErr {
				t.Errorf("run(all) = %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q",
					got.code, got.out, got.errOut, tt.wantCode, tt.wantOut, tt.wantErr)
			}
			checkList(t, "呼んだもの", got.calls, tt.wantCalls)
			if _, err := os.Stat(filepath.Join(f.root, "tmp")); err == nil {
				t.Error("一時ディレクトリが残っている")
			}
		})
	}
}
