#!/bin/sh
# shellcheck disable=SC2016 # awk のプログラムの $ は awk のもの
# CI は道具の版と sha256 を tool-pin.sh で mise.toml・mise.lock から読むので、ここでは
# (1) mise.toml の形、(2) mise.lock の中身（tool-pin.sh で確かめる）、(3) mise が読むほかの設定ファイル、
# (4) workflow・Makefile での版の直書き、(5) mise.toml の版と Makefile の GOLANGCI_LINT_MINOR・packages/core/go.mod の go・
# lefthook.yml の min_version の整合、を見る。リポジトリの最上位で、git の作業ツリーの中で動かす
set -eu

fail=0
err() {
	echo "$*" >&2
	fail=1
}

[ -f mise.toml ] && [ -f mise.lock ] && [ -f .node-version ] || {
	echo "mise.toml・mise.lock・.node-version が無い（リポジトリの最上位で動かす）" >&2
	exit 1
}

# (1) [tools] は 名前 = "数字の版"（backend なし）、[settings] は照合を緩めたり、node 以外の版のファイルを
# 読ませたりしないよう値まで決める。行末のコメント・空白・CRLF は除いて比べる
bad=$(awk '
	BEGIN {
		want["locked=true"]; want["lockfile=true"]; want["idiomatic_version_file_enable_tools=[\"node\"]"]
		top["min_version=\"2026.11.15\""]
	}
	{ sub(/\r$/, ""); sub(/[ \t]*#.*$/, ""); sub(/^[ \t]+/, ""); s = $0; gsub(/[ \t]/, "", s) }
	$0 == "" { next }
	/^\[/ { sec = $0; if (sec != "[tools]" && sec != "[settings]") print "mise.toml に [tools]・[settings] 以外の節がある: " $0; next }
	sec == "" { if (!(s in top)) print "mise.toml の節の前は min_version = \"2026.11.15\" だけ: " $0; next }
	sec == "[tools]" && ($0 !~ /^[a-z0-9-]+[ \t]*=[ \t]*"[0-9.]+"$/ || $1 == "node") {
		print "mise.toml の [tools] は 名前 = \"数字の版\" で書く（node は .node-version）: " $0; next
	}
	sec == "[settings]" { if (s in want) seen[s]++; else { print "mise.toml の [settings] は決めた 3 つだけ: " $0; other = 1 } }
	END { if (!other) for (s in want) if (seen[s] != 1) print "mise.toml の [settings] に " s " が 1 つでない" }
' mise.toml)
[ -z "$bad" ] || err "$bad"

# (2) mise.toml の道具と、CI が読む道具（go・tinygo・golangci-lint・node）を、mise.lock の 4 つの platform すべてで確かめる
tools=$(awk '{ sub(/\r$/, "") } /^\[/ { sec = $0; next } sec == "[tools]" && /^[a-z0-9-]+[ \t]*=/ { sub(/[ \t]*=.*/, ""); print }' mise.toml)
for t in $(printf '%s\n' "$tools" go tinygo golangci-lint node | sort -u); do
	for p in linux-x64 linux-arm64 macos-x64 macos-arm64; do
		sh .github/scripts/tool-pin.sh "$p" "$t" >/dev/null || fail=1
	done
done

# (3) mise は mise.toml のほかにも設定ファイル・版のファイル・タスクのディレクトリを探して読み、[env] の _.source・
# [hooks]・[tasks] はコマンドを動かせる。名前の一覧で塞ぐのは網羅できない（mise の版で増える）ので、知っているものを
# 落とすだけで、取り込む差分は読む前提にする。大小文字を区別しないファイルシステムのため小文字で比べる
# パイプの終了コードは tr のものなので、git が動くことを先に確かめる
git rev-parse --is-inside-work-tree >/dev/null || {
	echo "git の作業ツリーの中で動かす" >&2
	exit 1
}
list=$(git -c core.quotePath=false ls-files -z | tr '\012\000' '?\012')
others=$(printf '%s\n' "$list" | awk '
	{ p = tolower($0); n = p; sub(/.*\//, "", n) }
	p == "mise.toml" || p == "mise.lock" || p == ".node-version" { next }
	n ~ /^\.?mise(rc)?(\..*)?\.(toml|lock)$/ || n ~ /^\.?rtx(\..*)?\.toml$/ ||
	n == ".tool-versions" || n == ".node-version" || n == ".nvmrc" ||
	p ~ /(^|\/)\.config\/mise/ || p ~ /(^|\/)\.?mise(-tasks)?\// { print $0 }
')
[ -z "$others" ] || err "mise.toml・mise.lock・.node-version のほかに mise が読むファイルがある:
$others"

# (4) CI の TinyGo・golangci-lint・Go・Node は mise の版から読むので、CI のファイルと Makefile に版・sha256・URL を
# 直書きしたものや、別の入れ方（go install・action・GOTOOLCHAIN）、setup-go・setup-node に版を直に渡すものがあれば
# 落とす。変数に分けて書いたものや apt で入れるものまでは追えない（docs/tool-versions.md）。コメントは行末のものも除いて見る。
# workflow・action と、.github/scripts の別のスクリプト（版を読むこの 2 つを除く）と Makefile を見る
wfs=$(printf '%s\n' "$list" | grep -E '^(\.github/((workflows|actions)/.*\.ya?ml|scripts/.*)|Makefile)$' |
	grep -vxE '\.github/scripts/(tool-pin|check-mise-versions)\.sh' || :)
[ -n "$wfs" ] || err ".github/workflows に workflow が無い"
oldifs=$IFS
IFS='
'
set -f
# shellcheck disable=SC2086 # 改行区切りのファイルの一覧を引数に分ける
hits=$(awk '
	/^[ \t]*#/ { next }
	{ l = tolower($0); sub(/[ \t]#.*$/, "", l); r = ""; mk = (FILENAME == "Makefile") }
	l ~ /(tinygo|golangci_lint)_(version|sha256)/ { r = "版を変数に直書きしている" }
	l ~ /(tinygo|golangci)/ && l ~ /[0-9]+\.[0-9]+\.[0-9]+/ { r = "TinyGo・golangci-lint の近くに版がある" }
	# mawk は {64} を使えないので、16 進の並びの長さで sha256 を見る
	l ~ /(tinygo|golangci)/ { n = split(l, h, /[^0-9a-f]+/); for (i = 1; i <= n; i++) if (length(h[i]) >= 64) r = "TinyGo・golangci-lint の近くに sha256 がある" }
	l ~ /tinygo-org\/tinygo|golangci\/golangci-lint/ { r = "URL を直書きしている" }
	# Makefile は TinyGo に GOTOOLCHAIN=local を渡すので、入れ方の検査は CI のファイルだけ
	!mk && l ~ /golangci-lint@|golangci-lint-action|gotoolchain/ { r = "tool-pin.sh を通さない入れ方" }
	# setup-go は steps の出力（mise.toml から読んだもの）か go-version-file、setup-node は node-version-file だけ
	!mk && l ~ /go-version["\047]?[ \t]*:/ && !(l ~ /^[ \t]+go-version:[ \t]*\$\{\{[ \t]*steps\.[a-z0-9_-]+\.outputs\.[a-z0-9_]+[ \t]*\}\}[ \t]*$/) { r = "go-version は mise.toml から読んだ steps の出力か go-version-file で渡す" }
	!mk && l ~ /node-version["\047]?[ \t]*:/ { r = "node-version でなく node-version-file: .node-version で渡す" }
	r != "" { print FILENAME ":" FNR ": " r }
' $wfs)
IFS=$oldifs
set +f
[ -z "$hits" ] || err "$hits"
! grep -n '^toolchain' packages/core/go.mod >&2 || err "packages/core/go.mod に toolchain を書かない（Go の版は mise.toml と go 行で決める）"

# (5) mise.toml の版を書き写したほかのファイルとの整合
gl=$(sh .github/scripts/tool-pin.sh series golangci-lint)
minor=$(sed -n 's/^override GOLANGCI_LINT_MINOR := \([0-9.]*\)$/\1/p' Makefile)
case "$gl" in
"$minor".*) ;;
*) err "mise.toml の golangci-lint $gl が Makefile の GOLANGCI_LINT_MINOR $minor の系列でない" ;;
esac

# go.mod は 1.26 とも 1.26.0 とも書けるので、系列どうしで比べる
go=$(sh .github/scripts/tool-pin.sh series go)
mod=$(sed -n 's/^go \([0-9][0-9.]*\)$/\1/p' packages/core/go.mod | cut -d. -f1-2)
lower=$(printf '%s\n%s\n' "$mod" "$go" | sort -t. -k1,1n -k2,2n | head -n 1)
[ -n "$mod" ] && [ "$lower" = "$mod" ] || err "mise.toml の go $go が packages/core/go.mod の go（$mod）より古いか、go 行が読めない"

# lefthook.yml の min_version は PATH の古い lefthook を止めるためのもので、版の出どころを mise.toml に揃える。
# min_version の行は 1 つだけで、値は引用符なしの数字の版にする（ほかの書き方を読み違えて通さない）
lh=$(sh .github/scripts/tool-pin.sh series lefthook)
if [ -f lefthook.yml ]; then
	min=$(awk '
		{ sub(/\r$/, "") }
		/^min_version[ \t]*:/ { v = $0; sub(/^min_version[ \t]*:[ \t]*/, "", v); sub(/[ \t]+#.*$/, "", v); sub(/[ \t]+$/, "", v); print v }
	' lefthook.yml)
	if [ "$(printf '%s\n' "$min" | grep -c '')" -ne 1 ] || ! printf '%s\n' "$min" | grep -Eqx '[0-9]+(\.[0-9]+)*'; then
		err "lefthook.yml の min_version を 1 つの数字の版として読めない（最上位に引用符なしの min_version: <版> を 1 行で書く）: $min"
	elif [ "$min" != "$lh" ]; then
		err "lefthook.yml の min_version $min が mise.toml の lefthook $lh と違う"
	fi
else
	err "lefthook.yml が無い"
fi

[ "$fail" -eq 0 ] || exit 1
echo "mise.toml・mise.lock と CI の道具の入れ方は揃っている"
