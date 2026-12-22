package main

import (
	"strings"
	"testing"
	"time"

	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
)

func TestSize(t *testing.T) {
	t.Parallel()
	const (
		stageBuilt = "成果物がある（bin/wasm/core.wasm）"
		stageFresh = "packages/core のソースより新しい"
		stageSize  = "大きさが上限を超えていない"
		passed     = "[1/3] OK " + stageBuilt + "\n[2/3] OK " + stageFresh + "\n"
	)
	tests := []struct {
		name string
		// 空なら bin/wasm
		dir string
		// 負なら成果物を置かない
		size    int
		newer   map[string]time.Duration
		wantOut string
		// 前に付く「      」を除いた、落ちた理由
		wantErr  string
		wantCode int
	}{
		{
			name: "0 バイト", size: 0, wantOut: passed + ng3(3, stageSize),
			wantErr: "bin/wasm/core.wasm が 0 バイト（ビルドに失敗している）。make wasm を流し直す\n", wantCode: 1,
		},
		{
			name: "1 バイト", size: 1,
			wantOut: passed + ok3(3, stageSize) + "OK bin/wasm/core.wasm は 1 バイト（上限 300000 バイト）\n",
		},
		{
			name: "上限の 1 バイト下", size: 299_999,
			wantOut: passed + ok3(3, stageSize) + "OK bin/wasm/core.wasm は 299999 バイト（上限 300000 バイト）\n",
		},
		{
			name: "上限ちょうど", size: 300_000,
			wantOut: passed + ok3(3, stageSize) + "OK bin/wasm/core.wasm は 300000 バイト（上限 300000 バイト）\n",
		},
		{
			name: "上限の 1 バイト上", size: 300_001, wantOut: passed + ng3(3, stageSize),
			wantErr: "bin/wasm/core.wasm が上限を超えた: 300001 バイト（上限 300000 バイト、超えた量 1 バイト）\n" +
				"      意図した増加なら tools/cmd/wasmtool/size.go の sizeLimit を上げる\n" +
				"      意図していなければ、packages/core の import の順（cmd/wasm/main.go の _ \"bytes\" など）と増えた依存を疑う\n",
			wantCode: 1,
		},
		{
			name: "大きく超える", size: 378_450, wantOut: passed + ng3(3, stageSize),
			wantErr: "bin/wasm/core.wasm が上限を超えた: 378450 バイト（上限 300000 バイト、超えた量 78450 バイト）\n" +
				"      意図した増加なら tools/cmd/wasmtool/size.go の sizeLimit を上げる\n" +
				"      意図していなければ、packages/core の import の順（cmd/wasm/main.go の _ \"bytes\" など）と増えた依存を疑う\n",
			wantCode: 1,
		},
		{
			name: "web の置き場所", dir: "apps/web/public/wasm", size: 1,
			wantOut: ok3(1, "成果物がある（apps/web/public/wasm/core.wasm）") + ok3(2, stageFresh) + ok3(3, stageSize) +
				"OK apps/web/public/wasm/core.wasm は 1 バイト（上限 300000 バイト）\n",
		},
		{
			name: "成果物が無い", size: -1, wantOut: ng3(1, stageBuilt),
			wantErr: "成果物が無い: bin/wasm/core.wasm。先に make wasm を流す\n", wantCode: 1,
		},
		{
			name: "成果物が古い", size: 1, newer: map[string]time.Duration{"packages/core/go.mod": time.Nanosecond},
			wantOut: ok3(1, stageBuilt) + ng3(2, stageFresh),
			wantErr: "bin/wasm/core.wasm が packages/core のソースより古い。先に make wasm を流す。新しいもの:\n" +
				"      packages/core/go.mod\n",
			wantCode: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			dir := tt.dir
			if dir == "" {
				dir = "bin/wasm"
			}
			if tt.size >= 0 {
				wasm := dir + "/core.wasm"
				writeTree(t, root, map[string]string{wasm: strings.Repeat("w", tt.size)})
				setTimes(t, root, wasm, tt.newer)
			}
			got := runIn(t, root, []string{"size", "-dir", dir}, nil)
			wantErr := ""
			if tt.wantErr != "" {
				wantErr = "      " + tt.wantErr + stopped
			}
			if got.code != tt.wantCode || got.out != tt.wantOut || got.errOut != wantErr {
				t.Errorf("= %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q",
					got.code, got.out, got.errOut, tt.wantCode, tt.wantOut, wantErr)
			}
			checkList(t, "呼んだもの", got.calls, nil)
		})
	}
}
