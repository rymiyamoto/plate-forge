#!/bin/sh
# PR のタイトルの type 接頭辞（type: 要約、type(scope)!: 要約）から「type: <type>」のラベル名を返す。
# 当てはまらなければ何も出さずに 1 で終わる（呼ぶ側は警告にとどめる）。使い方を誤ったら 2
#   pr-type-label.sh <タイトル>
set -eu

[ $# -eq 1 ] || {
	echo "使い方: pr-type-label.sh <タイトル>" >&2
	exit 2
}

type=$(sh "$(dirname "$0")/naming.sh" title "$1")
printf 'type: %s\n' "$type"
