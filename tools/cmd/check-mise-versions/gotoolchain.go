package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
)

// Go のコードの GOTOOLCHAIN は、行の正規表現では括弧・関数・+ でつないだ形を追い切れないので構文木で見る。
// 文字列リテラルの値だけを見るので、定数・変数を通したものや実行時に組み立てたものは追えない
var (
	// このファイルも検査に掛かるので、[] で 1 文字を囲んで、リテラルの値そのものには当てはまらないようにする
	toolchainValue      = regexp.MustCompile(`(?i)gotoolchai[n]`)
	toolchainLocalValue = regexp.MustCompile(`^GOTOOLCHAI[N]=local$`)
)

func goToolchainProblems(file, src string) []string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		return []string{fmt.Sprintf("%s: Go として読めないので入れ方を確かめられない（%v）", file, err)}
	}
	var problems []string
	ast.PreorderStack(f, nil, func(n ast.Node, stack []ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		// 構文木まで読めたリテラルは字句として正しいので、Unquote は失敗しない
		v, _ := strconv.Unquote(lit.Value)
		if toolchainValue.MatchString(v) && !allowedToolchainLocal(v, stack) {
			problems = append(problems, fmt.Sprintf("%s:%d: %s", file, fset.Position(lit.Pos()).Line, reasonOtherInstall))
		}

		return true
	})

	return problems
}

// local は go.mod による toolchain の取得を止める側の値なので、[]string{…} の要素として直に置き、
// その []string{…} もフィールドの値か代入・宣言の右辺にとどまるもの（wasmtool の Env）だけを通す。
// + やインデックス・関数の引数の中に入れると、値を組み替えられるので落とす
func allowedToolchainLocal(v string, stack []ast.Node) bool {
	// 親が複合リテラルなら、その上に少なくとも *ast.File があるので stack[len(stack)-2] は読める
	if !toolchainLocalValue.MatchString(v) {
		return false
	}
	list, ok := stack[len(stack)-1].(*ast.CompositeLit)
	if !ok || !isStringSlice(list.Type) {
		return false
	}
	switch p := stack[len(stack)-2].(type) {
	case *ast.KeyValueExpr:
		return p.Value == list
	case *ast.AssignStmt, *ast.ValueSpec:
		return true
	}

	return false
}

func isStringSlice(t ast.Expr) bool {
	a, ok := t.(*ast.ArrayType)
	if !ok || a.Len != nil {
		return false
	}
	elt, ok := a.Elt.(*ast.Ident)

	return ok && elt.Name == "string"
}
