package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

const (
	mainKept = "残す: {root}（main）: 最初の checkout\n"
	wtKept   = mainKept + "残す: {root}/wt（feat/a）: "
	wtLine   = "{root}/wt feat/a " + sha + " PR #7\n"
	stamp    = "2026-12-28T12:00:00Z "
)

func removals(calls []string) []string {
	return slices.DeleteFunc(calls, func(c string) bool { return c != removeKey })
}

// 条件を 1 つずつ外すと残り、何も消さない
func TestKeep(t *testing.T) {
	t.Parallel()
	touch := func(name string, at time.Time) func(*testing.T, *fixture) {
		return func(t *testing.T, f *fixture) {
			t.Helper()
			p := filepath.Join(f.gitDir, name)
			writeFile(t, p, "", 0o600)
			setTime(t, p, at)
		}
	}
	old := testNow().Add(-2 * idle)
	const recent = "最後に git を使ってから 24 時間たっていない（"
	tests := []struct {
		name    string
		replies map[string]reply
		prepare func(*testing.T, *fixture)
		want    string
	}{
		{
			name: "ほかのリポジトリの git dir", want: "git dir がこのリポジトリの worktree のものでない: /x/worktrees/wt",
			replies: map[string]reply{dirsKey: {Out: "/x/worktrees/wt\n/x\n"}},
		},
		{
			name: "壊れていて最初の checkout の git dir になる", want: "git dir がこのリポジトリの worktree のものでない: {root}/.git",
			replies: map[string]reply{
				rootDirs: {Out: "{root}/.git/worktrees/x\n{root}/.git\n"}, dirsKey: {Out: "{root}/.git\n{root}/.git\n"},
			},
		},
		{
			name: "いま実行している", want: "いま実行している worktree",
			replies: map[string]reply{rootDirs: {Out: "{root}/.git/worktrees/wt\n{root}/.git\n"}},
		},
		{name: "rebase の途中", want: "git の操作の途中（rebase-merge）", prepare: touch("rebase-merge/done", old)},
		{name: "am の途中", want: "git の操作の途中（rebase-apply）", prepare: touch("rebase-apply/next", old)},
		{name: "続けての cherry-pick の途中", want: "git の操作の途中（sequencer）", prepare: touch("sequencer/todo", old)},
		{name: "merge の途中", want: "git の操作の途中（MERGE_HEAD）", prepare: touch("MERGE_HEAD", old)},
		{name: "cherry-pick の途中", want: "git の操作の途中（CHERRY_PICK_HEAD）", prepare: touch("CHERRY_PICK_HEAD", old)},
		{name: "revert の途中", want: "git の操作の途中（REVERT_HEAD）", prepare: touch("REVERT_HEAD", old)},
		{name: "bisect の途中", want: "git の操作の途中（BISECT_LOG）", prepare: touch("BISECT_LOG", old)},
		{name: "index を書いている", want: "git の操作の途中（index.lock）", prepare: touch("index.lock", old)},
		{name: "HEAD を書いている", want: "git の操作の途中（HEAD.lock）", prepare: touch("HEAD.lock", old)},
		{
			name: "24 時間に 1 秒足りない", want: recent + "2026-12-27 12:00）",
			prepare: touch("index", testNow().Add(time.Second-idle)),
		},
		{name: "HEAD だけ新しい", want: recent + "2026-12-28 11:00）", prepare: touch("HEAD", testNow().Add(-time.Hour))},
		{name: "reflog だけ新しい", want: recent + "2026-12-28 11:00）", prepare: touch("logs/HEAD", testNow().Add(-time.Hour))},
		{name: "時計より先の時刻", want: recent + "2026-12-28 13:00）", prepare: touch("index", testNow().Add(time.Hour))},
		{
			name: "変更がある", want: "コミットしていない変更か、追跡していないファイルがある",
			replies: map[string]reply{statusKey: {Out: "?? a\x00"}},
		},
		{
			name: "assume-unchanged", want: "変更を git に見せない印の付いたファイルがある: b.go",
			replies: map[string]reply{trackedKey: {Out: "H a.go\x00h b.go\x00"}},
		},
		{
			name: "作り直せないファイル", want: "作り直せるとは限らないファイルがある: apps/web/.dev.vars",
			replies: map[string]reply{ignoredKey: {Out: "bin/wasm/core.wasm\x00apps/web/.dev.vars\x00"}},
		},
		{
			name: "中にプロセスがいる", want: "中で動いているプロセスがある（PID 12）",
			replies: map[string]reply{processKey: {Out: strings.ReplaceAll(processOut, "n/r\n", "n/r/wt/a\n")}},
		},
		{
			name: "lsof が無い", want: "調べられない: 使っているプロセスを読めない（lsof が無い・動かないなど）: status 127",
			replies: map[string]reply{processKey: {Out: "10\nstatus 127\n"}},
		},
		{
			name: "シェルを動かせない", want: "調べられない: 使っているプロセスを読めない: exit status 1",
			replies: map[string]reply{processKey: {Err: commandtest.ErrExit}},
		},
		{name: "PR が無い", want: "マージ済みの PR が無い", replies: map[string]reply{ghKey: {Out: "[]"}}},
		{
			name: "git dir を読めない", want: "調べられない: git dir の場所を読めない: exit status 1",
			replies: map[string]reply{dirsKey: {Err: commandtest.ErrExit}},
		},
		{
			name: "変更を読めない", want: "調べられない: 変更を読めない: exit status 1",
			replies: map[string]reply{statusKey: {Err: commandtest.ErrExit}},
		},
		{
			name: "追跡しているファイルを読めない", want: "調べられない: 追跡しているファイルを読めない: exit status 1",
			replies: map[string]reply{trackedKey: {Err: commandtest.ErrExit}},
		},
		{
			name: "無視しているファイルを読めない", want: "調べられない: 無視しているファイルを読めない: exit status 1",
			replies: map[string]reply{ignoredKey: {Err: commandtest.ErrExit}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, tt.replies)
			if tt.prepare != nil {
				tt.prepare(t, f)
			}
			got := f.run(t, f.fake.Command, "clean")
			if want := (result{out: wtKept + tt.want + "\n"}); got != want {
				t.Errorf("= %+v\nwant %+v", got, want)
			}
			if calls := removals(f.fake.Calls()); len(calls) != 0 {
				t.Errorf("消している: %q", calls)
			}
		})
	}
}

func TestKeepUnreadableGitDir(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)
	if err := os.RemoveAll(f.gitDir); err != nil {
		t.Fatal(err)
	}
	got := f.run(t, f.fake.Command, "clean")
	if got.code != 0 || !strings.HasPrefix(got.out, wtKept+"調べられない: git dir を読めない: ") {
		t.Errorf("= %+v", got)
	}
	if calls := removals(f.fake.Calls()); len(calls) != 0 {
		t.Errorf("消している: %q", calls)
	}
}

func TestClean(t *testing.T) {
	t.Parallel()
	const (
		noPulls    = "NG PR を調べられない（gh が無い・ログインしていない・通信できないなど）: "
		started    = stamp + "消す: " + wtLine
		partly     = "{root}/wt（feat/a）を消しきれなかった（残っているもの: "
		onlyBranch = partly + "ブランチ feat/a。後始末: git branch -D feat/a を実行する）: exit status 1\n"
		unknown    = "{root}/wt（feat/a）を消せなかった（残っているものは確かめられない。" +
			"worktree の一覧を読めない: exit status 1）: exit status 1\n"
		stopped = "{root}/wt（feat/a）を消す途中で止まった（.git が無い。次の実行で直し方を出す）: exit status 1\n"
	)
	removed := []string{removeKey}
	tests := []struct {
		name    string
		args    []string
		replies map[string]reply
		// 消そうとしたあとの一覧
		after    reply
		want     result
		log      string
		removals []string
	}{
		{
			name: "24 時間ちょうど", args: []string{"clean"},
			want: result{out: mainKept + "OK 消した: " + wtLine}, log: started, removals: removed,
		},
		{
			name: "上限の前に終わる", args: []string{"clean", "-timeout", "1h"},
			want: result{out: mainKept + "OK 消した: " + wtLine}, log: started, removals: removed,
		},
		{name: "確かめるだけ", args: []string{"check"}, want: result{out: mainKept + "消せる: " + wtLine}},
		{
			name: "時間切れ", args: []string{"clean", "-timeout", "1ns"},
			want: result{code: 1, errOut: "NG 時間切れか中断で止めた。残りは次に調べる\n"},
			log:  stamp + "失敗: 時間切れか中断で止めた。残りは次に調べる\n",
		},
		{
			name: "gh が失敗した", args: []string{"clean"}, replies: map[string]reply{ghKey: {Err: commandtest.ErrExit}},
			want: result{code: 1, out: mainKept, errOut: noPulls + "exit status 1\n"},
			log:  stamp + "失敗: " + noPulls[len("NG "):] + "exit status 1\n",
		},
		{
			name: "確かめるだけで gh が失敗した", args: []string{"check"}, replies: map[string]reply{ghKey: {Err: commandtest.ErrExit}},
			want: result{code: 1, out: mainKept, errOut: noPulls + "exit status 1\n"},
		},
		{
			name: "gh の答えが JSON でない", args: []string{"check"}, replies: map[string]reply{ghKey: {}},
			want: result{code: 1, out: mainKept, errOut: noPulls + "unexpected end of JSON input\n"},
		},
		{
			name: "一覧を読めない", args: []string{"check"}, replies: map[string]reply{listKey: {Err: commandtest.ErrExit}},
			want: result{code: 1, errOut: "NG worktree の一覧を読めない: exit status 1\n"},
		},
		{
			name: "最上位の git dir を読めない", args: []string{"clean"}, replies: map[string]reply{rootDirs: {Out: "x\n"}},
			want: result{code: 1, errOut: "NG git dir の場所を読めない: \"x\\n\"\n"},
		},
		{
			name: "ブランチだけ残った", args: []string{"clean"},
			replies: map[string]reply{removeKey: {Err: commandtest.ErrExit}, refKey: {Out: sha + "\n"}},
			after:   reply{Out: mainItem},
			want:    result{code: 1, out: mainKept, errOut: "NG " + onlyBranch},
			log:     started + stamp + "失敗: " + onlyBranch, removals: removed,
		},
		{
			name: "何も残っていない", args: []string{"clean"}, replies: map[string]reply{removeKey: {Err: commandtest.ErrExit}},
			after: reply{Out: mainItem},
			want:  result{code: 1, out: mainKept, errOut: "NG " + partly + "無し）: exit status 1\n"},
			log:   started + stamp + "失敗: " + partly + "無し）: exit status 1\n", removals: removed,
		},
		{
			name: "一覧を読み直せない", args: []string{"clean"},
			replies: map[string]reply{removeKey: {Err: commandtest.ErrExit}, refKey: {Out: sha + "\n"}},
			after:   reply{Err: commandtest.ErrExit},
			want:    result{code: 1, out: mainKept, errOut: "NG " + unknown},
			log:     started + stamp + "失敗: " + unknown, removals: removed,
		},
		{
			name: "登録は残っているが .git が無い", args: []string{"clean"},
			replies: map[string]reply{removeKey: {Err: commandtest.ErrExit}, refKey: {Out: sha + "\n"}},
			after:   reply{Out: mainItem + "worktree {root}/wt\x00HEAD " + sha + "\x00prunable x\x00\x00"},
			want:    result{code: 1, out: mainKept, errOut: "NG " + stopped},
			log:     started + stamp + "失敗: " + stopped, removals: removed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, tt.replies)
			cmd := func(ctx context.Context, c command.Call) (string, error) {
				if c.Detach {
					tt.after.Out = strings.ReplaceAll(tt.after.Out, "{root}", f.root)
					defer func() { f.fake.Replies[listKey] = tt.after }()
				}

				return f.fake.Command(ctx, c)
			}
			if got := f.run(t, cmd, tt.args...); got != tt.want {
				t.Errorf("= %+v\nwant %+v", got, tt.want)
			}
			if got := removals(f.fake.Calls()); !slices.Equal(got, tt.removals) {
				t.Errorf("消したもの: %q\nwant %q", got, tt.removals)
			}
			log := strings.ReplaceAll(readLog(t, filepath.Join(f.root, ".git")), f.root, "{root}")
			if log != tt.log {
				t.Errorf("記録: %q\nwant %q", log, tt.log)
			}
		})
	}
}

// 記録に残せないなら消さない
func TestCleanWithoutLog(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)
	if err := os.Mkdir(filepath.Join(f.root, ".git", logFile), 0o750); err != nil {
		t.Fatal(err)
	}
	got := f.run(t, f.fake.Command, "clean")
	if got.code != 1 || !strings.HasPrefix(got.errOut, "NG {root}/wt（feat/a）を消さない: 記録を開けない: ") {
		t.Errorf("= %+v", got)
	}
	if calls := removals(f.fake.Calls()); len(calls) != 0 {
		t.Errorf("消している: %q", calls)
	}
}

// 1 つを消せなくても次へ進み、gh に聞けないときは次へ進まない
func TestCleanNext(t *testing.T) {
	t.Parallel()
	const second = "worktree {root}/wt2\x00HEAD " + sha + "\x00branch refs/heads/feat/b\x00locked\x00\x00"
	tests := []struct {
		name    string
		failing string
		wantOut string
	}{
		{name: "消せない", failing: removeKey, wantOut: mainKept + "残す: {root}/wt2（feat/b）: lock されている\n"},
		{name: "gh に聞けない", failing: ghKey, wantOut: mainKept},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, map[string]reply{
				listKey: {Out: mainItem + wtItem + "\x00" + second}, tt.failing: {Err: commandtest.ErrExit},
			})
			if got := f.run(t, f.fake.Command, "clean"); got.code != 1 || got.out != tt.wantOut {
				t.Errorf("= %+v\nwant 1, %q", got, tt.wantOut)
			}
		})
	}
}

// PR を聞いている間に変わったものは残す
func TestCleanChangedWhileAsking(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(*testing.T, *fixture)
		want   string
	}{
		{
			name: "lock された", want: "調べている間に変わった",
			change: func(_ *testing.T, f *fixture) {
				r := f.fake.Replies[listKey]
				f.fake.Replies[listKey] = reply{Out: strings.TrimSuffix(r.Out, "\x00") + "locked\x00\x00"}
			},
		},
		{
			name: "一覧を読めなくなった", want: "消す前に確かめ直せない: worktree の一覧を読めない: exit status 1",
			change: func(_ *testing.T, f *fixture) { f.fake.Replies[listKey] = reply{Err: commandtest.ErrExit} },
		},
		{
			name: "中でプロセスが動き始めた", want: "中で動いているプロセスがある（PID 12）",
			change: func(_ *testing.T, f *fixture) {
				f.fake.Replies[processKey] = reply{Out: strings.ReplaceAll(processOut, "n/r\n", "n/r/wt\n")}
			},
		},
		{
			name: "使われた", want: "最後に git を使ってから 24 時間たっていない（2026-12-28 12:00）",
			change: func(t *testing.T, f *fixture) {
				t.Helper()
				setTime(t, filepath.Join(f.gitDir, "index"), testNow())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, nil)
			cmd := func(ctx context.Context, c command.Call) (string, error) {
				if c.Name == "gh" {
					defer tt.change(t, f)
				}

				return f.fake.Command(ctx, c)
			}
			got := f.run(t, cmd, "clean")
			if want := (result{out: wtKept + tt.want + "\n"}); got != want {
				t.Errorf("= %+v\nwant %+v", got, want)
			}
			if calls := removals(f.fake.Calls()); len(calls) != 0 {
				t.Errorf("消している: %q", calls)
			}
		})
	}
}

// 消し始めたら、時間切れでも Ctrl-C でも途中で止めない
func TestRemoveIsNotInterrupted(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil)
	cmd := func(ctx context.Context, c command.Call) (string, error) {
		if ctx.Err() != nil || !c.Detach {
			t.Errorf("途中で止まる呼び方: %v, Detach = %t", ctx.Err(), c.Detach)
		}

		return f.fake.Command(ctx, c)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := &cleaner{
		root: f.root, dirs: gitDirs{common: filepath.Join(f.root, ".git")}, now: testNow, command: cmd, p: discard(),
	}
	if err := c.remove(ctx, worktree{path: f.root + "/wt", head: sha, branch: "feat/a"}, "x"); err != nil {
		t.Fatal(err)
	}
}
