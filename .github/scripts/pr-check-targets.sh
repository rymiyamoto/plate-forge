#!/bin/sh
# PR check で実行する検査を、PR で変わったファイルから選ぶ。一覧を標準入力で受け、検査ごとに「名前=true か false」を書く
#   [名前] の下に、その検査を実行するパスを並べる。パスの無い検査はいつも実行する
#   先頭の [*] の下のパスが変わったら、全部を実行する
set -eu

die() {
	echo "$1" >&2
	exit 1
}

# checkout する ref を変えて HEAD がマージコミットでなくなると、比べる範囲が黙って狭まるので止める
git rev-parse -q --verify 'HEAD^2' >/dev/null || die "HEAD がマージコミットでない（checkout の ref を確かめる）"

changed() {
	code=0
	git diff-tree -r --quiet 'HEAD^1' HEAD -- "$@" </dev/null || code=$?
	case "$code" in
	0) return 1 ;;
	1) return 0 ;;
	*) die "変わったファイルを調べられない" ;;
	esac
}

name=
all=false
count=0
# 今の [名前] を、集めたパス（引数）で決める
decide() {
	case "$name" in
	'') ;;
	'*') ! changed "$@" || all=true ;;
	*)
		if [ "$all" = true ] || [ $# -eq 0 ] || changed "$@"; then
			echo "$name=true"
		else
			echo "$name=false"
		fi
		count=$((count + 1))
		;;
	esac
}

while IFS= read -r line || [ -n "$line" ]; do
	case "$line" in
	'' | '#'*) ;;
	'['*']')
		decide "$@"
		set --
		previous=$name
		name=${line#?}
		name=${name%?}
		case "$previous:$name" in
		':*') ;;
		:*) die "一覧が [*] で始まっていない" ;;
		*:*[!a-z0-9-]* | *:) die "検査の名前が読めない: $line" ;;
		esac
		;;
	# GitHub の paths と git の glob で意味が変わる書き方（! ? + [] と、/ で区切らない **）は使わせない
	*[!A-Za-z0-9._/*-]* | *[!/]'**'* | *'**'[!/]*) die "使えない書き方のパス: $line" ;;
	*)
		[ -n "$name" ] || die "一覧が [*] で始まっていない"
		set -- "$@" ":(glob)$line"
		;;
	esac
done
decide "$@"
[ "$count" -gt 0 ] || die "一覧に検査が無い"
