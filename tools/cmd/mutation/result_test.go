package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeepRecordsFail(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil, nil)
	f.env["MUTATION_OUT"], f.env["MUTATION_RECORDS"] = t.TempDir(), filepath.Join(f.root, "Makefile", "records.json")
	writeFile(t, filepath.Join(f.env["MUTATION_OUT"], "shard-1.json"),
		`{"index":1,"total":1,"targets":{"a.go":1},"mine":["a.go"]}`, 0o600)
	got := f.run("merge")
	if got.code != 1 || !strings.Contains(got.out, "[3/3] NG "+keepTitle+"\n") ||
		!strings.HasSuffix(got.errOut, "NG 記録を残せない\n") {
		t.Errorf("run(merge) = %d, %q, %q", got.code, got.out, got.errOut)
	}
}

func TestDiffering(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		a, b map[string]int
		want []string
	}{
		{name: "どちらも無い"},
		{name: "同じ", a: map[string]int{"a": 1}, b: map[string]int{"a": 1}},
		{
			name: "数が違う", a: map[string]int{"b": 1, "a": 1, "c": 3}, b: map[string]int{"b": 2, "a": 2, "c": 3},
			want: []string{"a", "b"},
		},
		{name: "左だけにある", a: map[string]int{"a": 1}, want: []string{"a"}},
		{name: "右だけにある", b: map[string]int{"a": 1}, want: []string{"a"}},
		{name: "0 は無いのと同じ", a: map[string]int{"a": 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checkList(t, "differing()", differing(tt.a, tt.b), tt.want)
		})
	}
}

func TestMerge(t *testing.T) {
	t.Parallel()
	const (
		one     = `{"index":1,"total":2,"targets":{"a.go":2,"b.go":1},"mine":["a.go"]}`
		two     = `{"index":2,"total":2,"targets":{"a.go":2,"b.go":1},"mine":["b.go"]}`
		readOK  = "[1/2] OK " + readTitle + "\n"
		readNG  = "[1/2] NG " + readTitle + "\n"
		crossOK = "[2/2] OK " + crossTitle + "\n"
		crossNG = "[2/2] NG " + crossTitle + "\n"
		failed  = "NG どのシャードも実行していないファイルがありうる\n"
	)
	tests := []struct {
		name string
		// シャードの番号ごとの結果
		files            map[string]string
		wantOut, wantErr string
	}{
		{
			name: "揃っている", files: map[string]string{"1": one, "2": two},
			wantOut: readOK + crossOK + "OK 2 シャードの担当を合わせると、対象の 2 ファイルになる\n",
		},
		{
			name: "1 シャードだけ", files: map[string]string{"1": `{"index":1,"total":1,"targets":{"a.go":1},"mine":["a.go"]}`},
			wantOut: readOK + crossOK + "OK 1 シャードの担当を合わせると、対象の 1 ファイルになる\n",
		},
		{
			name: "対象が 0 件", files: map[string]string{
				"1": `{"index":1,"total":2,"targets":{},"mine":[]}`, "2": `{"index":2,"total":2,"targets":{},"mine":[]}`,
			},
			wantOut: readOK + crossOK + "OK 2 シャードの担当を合わせると、対象の 0 ファイルになる\n",
		},
		{
			name: "結果が 1 つも無い", wantOut: readOK + crossNG,
			wantErr: "      シャードの結果が 1 つも無い\n" + failed,
		},
		{
			name: "1 番目のシャードが足りない", files: map[string]string{"2": two}, wantOut: readOK + crossNG,
			wantErr: "      シャード 1/2 の結果が 0 個ある\n" + failed,
		},
		{
			name: "最後のシャードが足りない", files: map[string]string{"1": one}, wantOut: readOK + crossNG,
			wantErr: "      シャード 2/2 の結果が 0 個ある\n" + failed,
		},
		{
			name: "同じシャードが 2 つ", files: map[string]string{"1": one, "2": two, "3": two}, wantOut: readOK + crossNG,
			wantErr: "      シャード 2/2 の結果が 2 個ある\n" + failed,
		},
		{
			name: "シャード数が違う", files: map[string]string{"1": one, "2": strings.Replace(two, `"total":2`, `"total":3`, 1)},
			wantOut: readOK + crossNG, wantErr: "      シャードの番号か総数が合わない: 2/3（1 つ目は 1/2）\n" + failed,
		},
		{
			name:    "シャードの番号が範囲の外",
			files:   map[string]string{"1": one, "2": two, "3": strings.Replace(two, `"index":2`, `"index":3`, 1)},
			wantOut: readOK + crossNG, wantErr: "      シャードの番号か総数が合わない: 3/2（1 つ目は 1/2）\n" + failed,
		},
		{
			name: "空の JSON", files: map[string]string{"1": "{}"}, wantOut: readOK + crossNG,
			wantErr: "      シャードの番号か総数が合わない: 0/0（1 つ目は 0/0）\n" + failed,
		},
		{
			name: "対象の一覧が 1 つだけ違う",
			files: map[string]string{
				"1": one, "2": `{"index":2,"total":2,"targets":{"a.go":3,"c.go":1},"mine":["a.go"]}`,
			},
			wantOut: readOK + crossNG, wantErr: "      シャード 2/2 の対象がシャード 1/2 と違う: a.go・b.go・c.go\n" + failed,
		},
		{
			name:    "担当に抜け・重なり・対象でないものがある",
			files:   map[string]string{"1": one, "2": strings.Replace(two, `["b.go"]`, `["a.go","x.go"]`, 1)},
			wantOut: readOK + crossNG,
			wantErr: "      a.go: 2 シャードが担当した（1 シャードのはず）\n      b.go: 0 シャードが担当した（1 シャードのはず）\n" +
				"      x.go: 1 シャードが担当した（0 シャードのはず）\n" + failed,
		},
		{
			name: "読めない結果がある", files: map[string]string{"1": one, "2": two, "3": "{"}, wantOut: readNG + crossOK,
			wantErr: "      shard-3.json を読めない: unexpected end of JSON input\n" + failed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, nil, nil)
			dir := t.TempDir()
			f.env["MUTATION_OUT"] = dir
			for n, content := range tt.files {
				writeFile(t, filepath.Join(dir, "shard-"+n+".json"), content, 0o600)
			}
			writeFile(t, filepath.Join(dir, "other.json"), "{", 0o600)
			got := f.run("merge")
			if got.out != tt.wantOut || got.errOut != tt.wantErr || (got.code == 0) != (tt.wantErr == "") {
				t.Errorf("run(merge) = %d, 標準出力 %q, 標準エラー %q\nwant %q, %q", got.code, got.out, got.errOut, tt.wantOut, tt.wantErr)
			}
			checkList(t, "呼んだもの", got.calls, []string{goVersion})
		})
	}
}

func TestMergeNoOut(t *testing.T) {
	t.Parallel()
	got := newFixture(t, nil, nil).run("merge")
	if got.code != 1 || got.errOut != "NG "+errNoOut.Error()+"\n" {
		t.Errorf("run(merge) = %d, %q", got.code, got.errOut)
	}
}

// シャードの番号は辞書の順でなく数の順に並べる
func TestReadShardsOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil, nil)
	r, _ := f.runner()
	r.outDir = t.TempDir()
	for _, i := range []int{10, 2, 1} {
		r.shard = shard{index: i, total: 10}
		if err := r.writeShard(division{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	shards, problems := readShards(r.outDir)
	got := make([]string, len(shards))
	for i, s := range shards {
		got[i] = s.String()
	}
	checkList(t, "シャードの順", got, []string{"1/10", "2/10", "10/10"})
	checkList(t, "読めないシャード", problems, nil)
}

func TestWriteShardFail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// 置き場所の下に先に作るディレクトリ
		dir, out, wantErr string
	}{
		{name: "置き場所の途中がファイル", out: "file/out", wantErr: "シャードの結果を書けない: 置き場所を作れない: "},
		{name: "書く先がディレクトリ", dir: "out/shard-1.json", out: "out", wantErr: "シャードの結果を書けない: 書けない: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			writeFile(t, filepath.Join(tmp, "file"), "", 0o600)
			if err := os.MkdirAll(filepath.Join(tmp, filepath.FromSlash(tt.dir)), 0o750); err != nil {
				t.Fatal(err)
			}
			r, _ := newFixture(t, nil, nil).runner()
			r.outDir = filepath.Join(tmp, filepath.FromSlash(tt.out))
			if err := r.writeShard(division{}, nil); !strings.HasPrefix(errString(err), tt.wantErr) {
				t.Errorf("writeShard() = %v, want %q", err, tt.wantErr)
			}
		})
	}
}
