#!/bin/sh
# PR のタイトルの type 接頭辞（type: 要約、type(scope)!: 要約）から「type: <type>」のラベル名を返す。
# 当てはまらなければ何も出さずに 1 で終わる（呼ぶ側は警告にとどめる）。使い方を誤ったら 2
#   pr-type-label.sh <タイトル>
# リポジトリの形に揃えるため、type は小文字だけ、コロンの後は空白を 1 つ以上要る
set -eu
# [[:space:]] が全角空白を含むかがロケールで変わるので固定する。リポジトリのタイトルの区切りは半角空白なので、全角空白は区切りにしない
export LC_ALL=C

[ $# -eq 1 ] || {
	echo "使い方: pr-type-label.sh <タイトル>" >&2
	exit 2
}

# PR のタイトルは 1 行なので、改行を含むものは 2 行目で当たらないよう先に外す
nl='
'
case "$1" in
*"$nl"*)
	echo "タイトルに改行がある" >&2
	exit 1
	;;
esac

type=$(printf '%s\n' "$1" |
	sed -nE 's/^(feat|fix|refactor|perf|test|docs|ci|chore|revert)(\([^()[:space:]]+\))?!?:[[:space:]]+[^[:space:]].*$/\1/p')
[ -n "$type" ] || {
	# タイトルは外からの入力で、CI のログに出すとワークフローコマンドとして読まれうるので出さない
	echo "タイトルが「type: 要約」の形でない（type は feat・fix・refactor・perf・test・docs・ci・chore・revert）" >&2
	exit 1
}
printf 'type: %s\n' "$type"
