package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

const (
	coreDir = "packages/core"
	binDir  = "bin"
	// wasm-std の成果物は WASM_DIR でなく bin の下に決まった名前で置く
	stdWasm = binDir + "/core-std.wasm"
	stdJS   = binDir + "/wasm_exec-std.js"
	// wasm_exec.js を置き換える間の一時ファイルの後ろに付ける
	tmpSuffix = ".tmp"
	// mkdir -p やシェルのリダイレクトと同じく umask に任せる（ふつうは 0755・0644）。core.wasm は TinyGo が
	// 0644 で書き、vite build で dist にもコピーされるので、wasm_exec.js と置き場所もほかの利用者が読めるようにそろえる
	dirPerm  = 0o777
	filePerm = 0o666
)

// 手前の結果を使うので、落ちたらそこで止める。止められたら、手順が通っていても落ちたことにする
type stage struct {
	title string
	do    func() error
}

func (b *builder) stages(ctx context.Context, all []stage, success string) int {
	if code := b.runStages(ctx, all); code != 0 {
		return code
	}
	b.p.Succeed(success)

	return 0
}

func (b *builder) runStages(ctx context.Context, all []stage) int {
	progress := b.p.Steps(len(all))
	for _, s := range all {
		if ctx.Err() != nil {
			break
		}
		if err := s.do(); err != nil {
			progress.Report(s.title, []string{err.Error()})
			if ctx.Err() != nil {
				break
			}
			b.p.Fail("途中で止めた")

			return 1
		}
		progress.Report(s.title, nil)
	}
	if ctx.Err() != nil {
		b.p.Fail("止められた")

		return 1
	}

	return 0
}

func (b *builder) abs(rel string) string { return filepath.Join(b.root, filepath.FromSlash(rel)) }

func (b *builder) build(ctx context.Context, o options) int {
	var tinygoroot, js string

	return b.stages(ctx, []stage{
		{title: "置き場所にシンボリックリンクが無い（" + o.dir + "）", do: func() error { return b.noLink(o.dir) }},
		b.findTinygo(ctx, &tinygoroot, &js),
		{title: "TinyGo でビルドする（" + o.dir + "/core.wasm）", do: func() error {
			if err := b.mkdir(o.dir); err != nil {
				return err
			}

			return b.tinygoBuild(ctx, o.dir+"/core.wasm", nil)
		}},
		{title: "wasm_exec.js をコピーする（" + o.dir + "/wasm_exec.js）", do: func() error {
			return putJS(js, b.abs(o.dir+"/wasm_exec.js"))
		}},
	}, o.dir+" に core.wasm と wasm_exec.js を作った")
}

// TinyGo は GC に見せる参照の置き場所をリンクの前に決めるので、リンク時のインライン化で変数がスタックから消えると、
// 使用中のメモリを GC が回収し、誤った形が黙って返る（tinygo-org/tinygo#7260）。
// リンカーのキャッシュのキーに -mllvm は入らず、-mllvm だけを変えても前のビルドの中身が使われる。キーに入る --lto-CGO3 を
// 一緒に渡して、-mllvm のないビルドとキーを分ける。-mllvm の中身を変えたら、TinyGo のキャッシュを消してから試す
const linkFlags = "-ldflags=-extldflags '--lto-CGO3 -mllvm -opt-disable=inline'"

func (b *builder) findTinygo(ctx context.Context, tinygoroot, js *string) stage {
	return stage{title: "TinyGo の wasm_exec.js を探す", do: func() error {
		out, err := b.command(ctx, command.Call{Dir: b.root, Name: b.tool, Args: []string{"env", "TINYGOROOT"}})
		if err != nil {
			return err
		}
		*tinygoroot = command.TrimOutput(out)
		if *tinygoroot == "" {
			return errNoTinygoroot
		}
		*js, err = findJS(filepath.Join(*tinygoroot, "targets", "wasm_exec.js"), "TinyGo")

		return err
	}}
}

// TinyGo には GO でなく PATH の go が使われる。
// GOTOOLCHAIN=local で go.mod による toolchain の取得をさせない
func (b *builder) tinygoBuild(ctx context.Context, wasm string, env []string, flags ...string) error {
	base := []string{"GOTOOLCHAIN=local"}
	_, err := b.command(ctx, command.Call{
		Dir: b.abs(coreDir), Env: append(base, env...), Name: b.tool, Stream: true,
		Args: slices.Concat(
			[]string{subBuild, "-target", "wasm", "-opt=2", "-no-debug", linkFlags},
			flags, []string{"-o", b.abs(wasm), "./cmd/wasm"},
		),
	})

	return err
}

func (b *builder) buildStd(ctx context.Context, _ options) int {
	var js string

	return b.stages(ctx, []stage{
		{title: "置き場所にシンボリックリンクが無い（" + binDir + "）", do: func() error { return b.noLink(binDir) }},
		{title: "Go の wasm_exec.js を探す", do: func() error {
			out, err := b.command(ctx, command.Call{Dir: b.abs(coreDir), Name: b.tool, Args: []string{"env", "GOROOT"}})
			if err != nil {
				return err
			}
			goroot := command.TrimOutput(out)
			if goroot == "" {
				return errNoGoroot
			}
			js, err = findJS(filepath.Join(goroot, "lib", "wasm", "wasm_exec.js"), "Go")

			return err
		}},
		{title: "go build で js/wasm にする（" + stdWasm + "）", do: func() error {
			if err := b.mkdir(binDir); err != nil {
				return err
			}
			_, err := b.command(ctx, command.Call{
				Dir: b.abs(coreDir), Env: []string{"GOOS=js", "GOARCH=wasm"}, Name: b.tool, Stream: true,
				Args: []string{subBuild, "-o", b.abs(stdWasm), "./cmd/wasm"},
			})

			return err
		}},
		{title: "wasm_exec.js をコピーする（" + stdJS + "）", do: func() error { return putJS(js, b.abs(stdJS)) }},
	}, binDir+" に core-std.wasm と wasm_exec-std.js を作った")
}

var (
	errNoGoroot     = errors.New("go env GOROOT が空")
	errNoTinygoroot = errors.New("tinygo env TINYGOROOT が空")
	errNoJS         = errors.New("wasm_exec.js が見つからない")
	errLink         = errors.New("シンボリックリンクなので止める（書き込みや削除がリンクの先に及ぶ）")
	errIsDir        = errors.New("ファイルでなくディレクトリなので消さない")
)

// [ -f ] と同じく、リンクの先が通常のファイルなら通す
func findJS(p, toolchain string) (string, error) {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("%s の %w: %s", toolchain, errNoJS, p)
	}

	return p, nil
}

// 書き込みや削除がリンクの先に及ばないよう、途中（rel そのものを含む）にシンボリックリンクがあれば止める。
// まだ無いところは見ない
func (b *builder) noLink(rel string) error {
	p := ""
	for c := range strings.SplitSeq(rel, "/") {
		p = path.Join(p, c)
		st, err := os.Lstat(b.abs(p))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return fmt.Errorf("シンボリックリンクか確かめられない: %w", err)
		case st.Mode()&fs.ModeSymlink != 0:
			return fmt.Errorf("%s が%w", p, errLink)
		}
	}

	return nil
}

// 途中のディレクトリも作る
func (b *builder) mkdir(rel string) error {
	if err := os.MkdirAll(b.abs(rel), dirPerm); err != nil {
		return fmt.Errorf("置き場所を作れない: %w", err)
	}

	return nil
}

// rm -f と同じく、無ければ何もしない。ディレクトリは消さない
func removeFile(p string) error {
	st, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("消すものを確かめられない: %w", err)
	case st.IsDir():
		return fmt.Errorf("%s は%w", p, errIsDir)
	}
	if err := os.Remove(p); err != nil {
		return fmt.Errorf("消せない: %w", err)
	}

	return nil
}

// 元が読み取り専用でも上書きできるようモードはコピーせず、失敗しても半端なものを dst に残さない
func putJS(src, dst string) error {
	tmp := dst + tmpSuffix
	if err := errors.Join(removeFile(dst), removeFile(tmp)); err != nil {
		return err
	}
	if err := copyNew(src, tmp); err != nil {
		return errors.Join(err, removeFile(tmp))
	}
	if err := os.Rename(tmp, dst); err != nil {
		return fmt.Errorf("置けない: %w", err)
	}

	return nil
}

// 消した後に置かれたリンクの先に書かないよう、O_EXCL で新しく作れなければ止める
func copyNew(src, dst string) error {
	in, err := os.Open(filepath.Clean(src))
	if err != nil {
		return fmt.Errorf("コピー元を読めない: %w", err)
	}
	out, err := os.OpenFile(filepath.Clean(dst), os.O_WRONLY|os.O_CREATE|os.O_EXCL, filePerm)
	if err != nil {
		return errors.Join(fmt.Errorf("コピー先を作れない: %w", err), in.Close())
	}
	_, copyErr := io.Copy(out, in)
	if err := errors.Join(copyErr, out.Close(), in.Close()); err != nil {
		return fmt.Errorf("コピーできない: %w", err)
	}

	return nil
}
