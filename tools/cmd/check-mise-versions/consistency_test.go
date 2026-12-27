package main

import (
	"strings"
	"testing"
)

func TestNotNewer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		a, b string
		want bool
	}{
		{a: "1.26", b: "1.27", want: true},
		{a: "1.27", b: "1.27", want: true},
		{a: "1.28", b: "1.27", want: false},
		{a: "1.27.0", b: "1.27", want: true},
		{a: "1.27.9", b: "1.27.0", want: true},
		{a: "1.9", b: "1.10", want: true},
		{a: "1.10", b: "1.9", want: false},
		{a: "0.99", b: "1.0", want: true},
		{a: "2.0", b: "1.99", want: false},
		{a: "1", b: "1.0", want: true},
		{a: "1.1", b: "1", want: false},
		{a: "1..26", b: "1.27", want: false},
		{a: "1.26", b: "", want: false},
		{a: "", b: "1.27", want: false},
		{a: "1.x", b: "1.27", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.a+"_"+tt.b, func(t *testing.T) {
			t.Parallel()
			if got := notNewer(tt.a, tt.b); got != tt.want {
				t.Errorf("notNewer(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestLefthookMinVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
		wantOK  bool
	}{
		{name: "今の形", content: "# c\nmin_version: 2.3.3\n\npre-commit:\n", want: "2.3.3", wantOK: true},
		{name: "1 つの数", content: "min_version: 2\n", want: "2", wantOK: true},
		{name: "行末のコメントと空白", content: "min_version:\t2.3.3  # c\n", want: "2.3.3", wantOK: true},
		{name: "コロンの前の空白", content: "min_version : 2.3.3\n", want: "2.3.3", wantOK: true},
		{name: "CRLF", content: "min_version: 2.3.3\r\n", want: "2.3.3", wantOK: true},
		{name: "行末の空白", content: "min_version: 2.3.3 \t\n", want: "2.3.3", wantOK: true},
		{name: "無い", content: "pre-commit:\n", want: "", wantOK: false},
		{name: "空", content: "", want: "", wantOK: false},
		{name: "値が空", content: "min_version:\n", want: "", wantOK: false},
		{name: "引用符付き", content: "min_version: \"2.3.3\"\n", want: `"2.3.3"`, wantOK: false},
		{name: "v 付き", content: "min_version: v2.3.3\n", want: "v2.3.3", wantOK: false},
		{name: "末尾の .", content: "min_version: 2.3.\n", want: "2.3.", wantOK: false},
		{name: "2 行", content: "min_version: 2.3.3\nmin_version: 2.3.3\n", want: "2.3.3\n2.3.3", wantOK: false},
		{name: "字下げした行は数えない", content: "a:\n  min_version: 1.0.0\nmin_version: 2.3.3\n", want: "2.3.3", wantOK: true},
		{name: "BOM の行は数えない", content: "\ufeffmin_version: 2.3.3\n", want: "", wantOK: false},
		{name: "空白の無い # は値に残す", content: "min_version: 2.3.3#c\n", want: "2.3.3#c", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := lefthookMinVersion(tt.content)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("lefthookMinVersion() = (%q, %v), want (%q, %v)", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func consistentFiles() map[string]string {
	return map[string]string{
		"Makefile":             "# c\noverride GOLANGCI_LINT_MINOR := 2.16\n",
		"packages/core/go.mod": "module m\n\ngo 1.26\n",
		"tools/go.mod":         "module t\n\ngo 1.27.0\n",
		"lefthook.yml":         "min_version: 2.3.3\n",
	}
}

func consistentSeries() map[string]string {
	return map[string]string{"golangci-lint": "2.16.0", "go": "1.27", "lefthook": "2.3.3"}
}

func TestCheckConsistency(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		files   map[string]string
		series  map[string]string
		want    []string
		without []string
	}{
		{name: "揃っている"},
		{
			name:  "GOLANGCI_LINT_MINOR の系列が違う",
			files: map[string]string{"Makefile": "override GOLANGCI_LINT_MINOR := 2.15\n"},
			want:  []string{"mise.toml の golangci-lint 2.16.0 が Makefile の GOLANGCI_LINT_MINOR 2.15 の系列でない"},
		},
		{
			name:  "GOLANGCI_LINT_MINOR の前だけが合う",
			files: map[string]string{"Makefile": "override GOLANGCI_LINT_MINOR := 2.1\n"},
			want:  []string{"GOLANGCI_LINT_MINOR 2.1 の系列でない"},
		},
		{
			name:  "GOLANGCI_LINT_MINOR が無い",
			files: map[string]string{"Makefile": "GOLANGCI_LINT_MINOR := 2.16\n"},
			want:  []string{"GOLANGCI_LINT_MINOR  の系列でない"},
		},
		{
			name:  "GOLANGCI_LINT_MINOR が 2 つ",
			files: map[string]string{"Makefile": "override GOLANGCI_LINT_MINOR := 2.16\noverride GOLANGCI_LINT_MINOR := 2.16\n"},
			want:  []string{"GOLANGCI_LINT_MINOR 2.16 2.16 の系列でない"},
		},
		{
			name:  "GOLANGCI_LINT_MINOR の行が CRLF",
			files: map[string]string{"Makefile": "override GOLANGCI_LINT_MINOR := 2.16\r\n"},
			want:  []string{"の系列でない"},
		},
		{
			name:  "go.mod が mise.toml の go より新しい",
			files: map[string]string{"packages/core/go.mod": "go 1.28\n"},
			want:  []string{"mise.toml の go 1.27 が packages/core/go.mod の go（1.28）より古いか、go 行が読めない"},
		},
		{
			name:  "tools/go.mod の go 行が無い",
			files: map[string]string{"tools/go.mod": "module t\n"},
			want:  []string{"tools/go.mod の go（）より古いか"},
		},
		{
			name:  "go 行が 2 つ",
			files: map[string]string{"tools/go.mod": "go 1.26\ngo 1.26\n"},
			want:  []string{"tools/go.mod の go（1.26 1.26）"},
		},
		{
			name:  "go.mod が無い",
			files: map[string]string{"packages/core/go.mod": ""},
			want:  []string{"packages/core/go.mod を読めない"},
		},
		{
			name:  "min_version が違う",
			files: map[string]string{"lefthook.yml": "min_version: 2.3.2\n"},
			want:  []string{"lefthook.yml の min_version 2.3.2 が mise.toml の lefthook 2.3.3 と違う"},
		},
		{
			name:  "min_version を読めない",
			files: map[string]string{"lefthook.yml": "min_version: '2.3.3'\n"},
			want:  []string{"lefthook.yml の min_version を 1 つの数字の版として読めない（最上位に引用符なしの min_version: <版> を 1 行で書く）: '2.3.3'"},
		},
		{
			name:   "mise.toml の版を読めない",
			series: map[string]string{},
			want: []string{
				"mise.toml の [tools] から golangci-lint のバージョンを読めない",
				"mise.toml の [tools] から go のバージョンを読めない", "mise.toml の [tools] から lefthook のバージョンを読めない",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := consistentFiles()
			for k, v := range tt.files {
				if v == "" {
					delete(files, k)
				} else {
					files[k] = v
				}
			}
			series := tt.series
			if series == nil {
				series = consistentSeries()
			}
			got := checkConsistency(fakeRepo(t, files), series)
			if len(got) != len(tt.want) {
				t.Fatalf("checkConsistency() = %q, want %q", got, tt.want)
			}
			for i, w := range tt.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("checkConsistency()[%d] = %q, want %q を含む", i, got[i], w)
				}
			}
		})
	}
}

func TestCheckConsistencyMissingFiles(t *testing.T) {
	t.Parallel()
	got := checkConsistency(fakeRepo(t, map[string]string{}), consistentSeries())
	want := []string{"Makefile を読めない", "packages/core/go.mod を読めない", "tools/go.mod を読めない", "lefthook.yml が無い"}
	if len(got) != len(want) {
		t.Fatalf("checkConsistency() = %q, want %q", got, want)
	}
	for i, w := range want {
		if !strings.HasPrefix(got[i], w) {
			t.Errorf("checkConsistency()[%d] = %q, want %q で始まる", i, got[i], w)
		}
	}
}
