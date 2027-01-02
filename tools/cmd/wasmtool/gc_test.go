package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
)

const (
	gcBuild = "> packages/core: GOTOOLCHAIN=local TINYGOROOT={root}/bin/tinygo-gc /p/tinygo build -target wasm -opt=2 " +
		"-no-debug -ldflags=-extldflags '--lto-CGO3 -mllvm -opt-disable=inline' -tags gccheck " +
		"-o {root}/bin/core-gc.wasm ./cmd/wasm"
	nodeGC = "> : /p/node packages/core/cmd/wasm/gc.mjs bin/wasm_exec-gc.js bin/core-gc.wasm " +
		"bin/wasm_exec-std.js bin/core-std.wasm"
	allocLines = "\n\t// Acquire a range of free blocks.\n"
	freeLines  = "\t\t\tblock--\n\t\t\tblock.free()\n"
	// allocLines + freeLines を差し替えたもの
	editedGC = "\n\tstressBlocks += neededBlocks\n\tif stressBlocks > 512 {\n\t\tstressBlocks = 0\n\t\trunGC()\n\t}\n" +
		"\t// Acquire a range of free blocks.\n" +
		"\t\t\tblock--\n\t\t\tif block.state() != blockStateFree {\n\t\t\t\t*(*[4]uint32)(block.pointer()) = " +
		"[4]uint32{0x01010101, 0x01010101, 0x01010101, 0x01010101}\n\t\t\t}\n\t\t\tblock.free()\n" +
		"\nvar stressBlocks uintptr\n\n//export gcRuns\nfunc gcRuns() uint32 { return gcNumGC }\n"
)

// 通った手順を並べ、止まる手順があれば最後に足す
func steps5(passed []string, failed string) string {
	var s strings.Builder
	for i, title := range passed {
		fmt.Fprintf(&s, "[%d/5] OK %s\n", i+1, title)
	}
	if failed != "" {
		fmt.Fprintf(&s, "[%d/5] NG %s\n", len(passed)+1, failed)
	}

	return s.String()
}

func TestBuildGC(t *testing.T) {
	t.Parallel()
	stages := []string{
		"置き場所にシンボリックリンクが無い（bin/tinygo-gc）", stageFindTG,
		"GC の実装だけを差し替えた TinyGo を組み立てる（bin/tinygo-gc）",
		"TinyGo でビルドする（bin/core-gc.wasm）", "wasm_exec.js をコピーする（bin/wasm_exec-gc.js）",
	}
	const changed = "TinyGo の src/runtime/gc_blocks.go が変わっていて書き換えられない。" +
		"tools/cmd/wasmtool/gc.go の editGC を今のバージョンに合わせる: "
	tests := []struct {
		name string
		// 空なら gc_blocks.go を置かない
		source string
		tree   map[string]string
		// 通る手順の数と、落ちた理由の始まり
		passed   int
		wantErr  string
		buildErr error
		// 権限を locked にするディレクトリ
		lockedDir string
		locked    os.FileMode
	}{
		{name: "前に組み立てたものを消して作る", source: allocLines + freeLines, passed: len(stages)},
		{name: "置き場所がリンク", source: allocLines + freeLines, tree: map[string]string{"bin/tinygo-gc": "link:../tg"},
			wantErr: "bin/tinygo-gc がシンボリックリンクなので止める"},
		{name: "GC の実装が無い", passed: 2, wantErr: "TinyGo の GC の実装を読めない: "},
		{name: "確保のところが無い", source: freeLines, passed: 2, wantErr: changed},
		{name: "解放のところが無い", source: allocLines, passed: 2, wantErr: changed},
		{name: "解放のところが 2 つ", source: allocLines + freeLines + freeLines, passed: 2, wantErr: changed},
		{name: "前に組み立てたものを消せない", source: allocLines + freeLines, passed: 2, lockedDir: "bin", locked: 0o500,
			wantErr: "組み立てた TinyGo を消せない: "},
		{name: "TinyGo に読めないところがある", source: allocLines + freeLines, passed: 2, lockedDir: "tg/lib",
			wantErr: "TinyGo を組み立てられない: "},
		{name: "ビルドが落ちる", source: allocLines + freeLines, passed: 3, wantErr: "exit status 1", buildErr: commandtest.ErrExit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			writeTree(t, root, map[string]string{"tg/targets/wasm_exec.js": "js", "tg/src/runtime/a.go": "a", "tg/lib": "dir"})
			if tt.source != "" {
				writeTree(t, root, map[string]string{"tg/src/runtime/gc_blocks.go": tt.source})
			}
			if tt.tree == nil {
				tt.tree = map[string]string{"bin/tinygo-gc/src/old.go": "x"}
			}
			writeTree(t, root, tt.tree)
			before := toolchain(t, root)
			unlock := func() {}
			if tt.lockedDir != "" {
				unlock = lock(t, filepath.Join(root, tt.lockedDir), tt.locked)
			}
			got := runIn(t, root, []string{"build-gc"}, map[string]reply{
				tinygoEnv: {Out: root + "/tg\n"}, gcBuild: {Err: tt.buildErr},
			})
			unlock()
			wantCode, failed, last := 0, "", "OK bin に core-gc.wasm と wasm_exec-gc.js を作った\n"
			if tt.wantErr != "" {
				wantCode, failed, last = 1, stages[tt.passed], ""
			}
			checkStages(t, got, wantCode, steps5(stages[:tt.passed], failed)+last, tt.wantErr)
			checkList(t, "元の TinyGo", toolchain(t, root), before)
			if built := slices.Contains(got.calls, gcBuild); built != (tt.passed >= 3) {
				t.Errorf("呼んだもの = %q, ビルドしたか = %v", got.calls, built)
			}
			if tt.wantErr != "" {
				return
			}
			checkList(t, "成果物", outputs(t, root), []string{
				"bin/", "bin/tinygo-gc/", "bin/tinygo-gc/lib/", "bin/tinygo-gc/src/",
				"bin/tinygo-gc/src/runtime/", "bin/tinygo-gc/src/runtime/a.go@",
				"bin/tinygo-gc/src/runtime/gc_blocks.go=" + editedGC, "bin/tinygo-gc/targets/",
				"bin/tinygo-gc/targets/wasm_exec.js@", "bin/wasm_exec-gc.js=js",
			})
		})
	}
}

// 戻す関数を返す。戻さないと一時ディレクトリを消せない
func lock(t *testing.T, dir string, mode os.FileMode) func() {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root には権限が効かない")
	}
	chmod := func(m os.FileMode) {
		if err := os.Chmod(dir, m); err != nil {
			t.Fatal(err)
		}
	}
	chmod(mode)

	return func() { chmod(0o700) }
}

func toolchain(t *testing.T, root string) []string {
	t.Helper()

	return slices.DeleteFunc(listTree(t, root), func(e string) bool { return !strings.HasPrefix(e, "tg/") })
}

func TestCheckGC(t *testing.T) {
	t.Parallel()
	const fresh = "packages/core のソースより新しい"
	stages := []string{
		"成果物がある（bin/core-gc.wasm・bin/wasm_exec-gc.js）", fresh,
		"成果物がある（bin/core-std.wasm・bin/wasm_exec-std.js）", fresh, "GC を頻繁に走らせても、標準の Go と同じ形になる",
	}
	tests := []struct {
		name string
		// 置かない成果物
		missing string
		passed  int
		wantErr string
		nodeErr error
	}{
		{name: "通る", passed: len(stages)},
		{name: "調べるコアが無い", missing: "bin/core-gc.wasm", wantErr: "成果物が無い: bin/core-gc.wasm。先に make wasm-gc を実行する"},
		{name: "標準の Go のコアが無い", missing: "bin/core-std.wasm", passed: 2,
			wantErr: "成果物が無い: bin/core-std.wasm。先に make wasm-std を実行する"},
		{name: "形が違う", passed: 4, wantErr: "exit status 1", nodeErr: commandtest.ErrExit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			for _, f := range []string{"bin/core-gc.wasm", "bin/wasm_exec-gc.js", "bin/core-std.wasm", "bin/wasm_exec-std.js"} {
				if f != tt.missing {
					writeTree(t, root, map[string]string{f: "x"})
				}
			}
			// ソースの時刻だけを昔にする
			setTimes(t, root, "packages/core/go.mod", nil)
			got := runIn(t, root, []string{"check-gc"}, map[string]reply{nodeGC: {Err: tt.nodeErr}})
			wantCode, failed, last := 0, "", "OK bin/core-gc.wasm は使用中のメモリを回収していない\n"
			if tt.wantErr != "" {
				wantCode, failed, last = 1, stages[tt.passed], ""
			}
			checkStages(t, got, wantCode, steps5(stages[:tt.passed], failed)+last, tt.wantErr)
			if ran := slices.Contains(got.calls, nodeGC); ran != (tt.passed >= 4) {
				t.Errorf("呼んだもの = %q, Node を起動したか = %v", got.calls, ran)
			}
		})
	}
}
