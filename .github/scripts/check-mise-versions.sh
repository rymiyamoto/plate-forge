#!/bin/sh
# 手元の mise と CI が別々に固定している道具の版（と CI が照らす sha256）が揃っているかを確かめる。
# CI は第三者の action を使えず mise を入れないので、mise.toml・mise.lock を読んで workflow と比べる。
# mise.toml の [tools] は `名前 = "版"` の 1 行で書く前提（ほかの書き方は読めずに落ちる）。
# リポジトリの最上位で動かす
set -eu

fail=0
err() {
	echo "$*" >&2
	fail=1
}

# 1 件だけ見つかることを確かめてから値を返す（0 件や重複は読み違いになるので止める）
one() {
	label=$1
	shift
	out=$("$@") || {
		echo "$label を読めない" >&2
		exit 1
	}
	n=$(printf '%s' "$out" | grep -c '' || :)
	[ "$n" -eq 1 ] || {
		echo "$label が 1 件でない（$n 件）" >&2
		exit 1
	}
	printf '%s\n' "$out"
}

mise_tool() {
	one "mise.toml の $1" sed -n "s/^$1 = \"\\([^\"]*\\)\"\$/\\1/p" mise.toml
}

# mise.lock の [[tools.<名前>]] の version と、linux-x64（CI の runner）の checksum
lock_field() {
	one "mise.lock の $1 の $2" awk -v t="$1" -v f="$2" '
		/^\[/ { sec = $0 }
		sec == "[[tools." t "]]" && f == "version" && $1 == "version" { gsub(/"/, "", $3); print $3 }
		sec == "[tools." t ".\"platforms.linux-x64\"]" && f == "checksum" && $1 == "checksum" {
			gsub(/"/, "", $3); sub(/^sha256:/, "", $3); print $3 }
	' mise.lock
}

# workflow の env に書いた値をすべて並べる（1 件も無ければ、名前を変えたなどで比べられていないので落とす）
wf_values() {
	out=$(sed -n "s/^ *$1: *\"\\{0,1\\}\\([^\"]*\\)\"\\{0,1\\} *\$/\\1/p" .github/workflows/*.yml) || {
		echo ".github/workflows から $1 を読めない" >&2
		exit 1
	}
	[ -n "$out" ] || {
		echo ".github/workflows に $1 が無い" >&2
		exit 1
	}
	printf '%s\n' "$out"
}

# (1) 道具の名前、(2) workflow の版の変数、(3) workflow の sha256 の変数
check_pinned() {
	v=$(mise_tool "$1")
	lv=$(lock_field "$1" version)
	sum=$(lock_field "$1" checksum)
	[ "$v" = "$lv" ] || err "mise.lock の $1 が $lv で mise.toml の $v と違う（mise lock を流す）"
	# for の一覧の中のコマンド置換は失敗しても set -e で止まらないので、先に変数に入れる
	vs=$(wf_values "$2")
	ss=$(wf_values "$3")
	for w in $vs; do
		[ "$w" = "$v" ] || err "workflow の $2 が $w で mise.toml の $1 $v と違う"
	done
	for w in $ss; do
		[ "$w" = "$sum" ] || err "workflow の $3 が $w で mise.lock の $1 linux-x64 の sha256 と違う"
	done
}

check_pinned tinygo TINYGO_VERSION TINYGO_SHA256
check_pinned golangci-lint GOLANGCI_LINT_VERSION GOLANGCI_LINT_SHA256

gl=$(mise_tool golangci-lint)
minor=$(one "Makefile の GOLANGCI_LINT_MINOR" sed -n 's/^override GOLANGCI_LINT_MINOR := \([0-9.]*\)$/\1/p' Makefile)
case "$gl" in
"$minor".*) ;;
*) err "mise.toml の golangci-lint $gl が Makefile の GOLANGCI_LINT_MINOR $minor の系列でない" ;;
esac

# Go は「1.27」のように系列で固定し、TinyGo の job の go-version（1.27.x）と比べる。
# go-version-file で go.mod から取る job は、go.mod の最小の版で確かめるので比べない
go=$(mise_tool go)
case "$go" in
*[!0-9.]* | *.*.*) err "mise.toml の go は 1.27 のように系列で書く: $go" ;;
esac
gvs=$(wf_values go-version)
for w in $gvs; do
	[ "$w" = "$go.x" ] || err "workflow の go-version が $w で mise.toml の go $go と違う"
done
mod=$(one "core/go.mod の go" sed -n 's/^go \([0-9.]*\)$/\1/p' core/go.mod)
lower=$(printf '%s\n%s\n' "$mod" "$go" | sort -t. -k1,1n -k2,2n -k3,3n | head -n 1)
[ "$lower" = "$mod" ] || err "mise.toml の go $go が core/go.mod の go $mod より古い"

# Node は .node-version を mise も CI（node-version-file）も読む。mise.lock がその版で作られているかだけを見る
node=$(one ".node-version" sed -n '1p' .node-version)
spec=$(one "mise.lock の node の specifiers" awk '
	/^\[/ { sec = $0 }
	sec == "[[tools.node]]" && $1 == "specifiers" { print }
' mise.lock)
[ "$spec" = "specifiers = [\"$node\"]" ] || err "mise.lock の node が .node-version（$node）で作られていない（mise lock を流す）: $spec"

[ "$fail" -eq 0 ] || exit 1
echo "mise と CI の道具の版は揃っている"
