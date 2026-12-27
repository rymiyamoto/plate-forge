#!/bin/sh
# PR のコードが作ったファイルを、トークンのある job で公開してよい形かを確かめる
#   preview-files.sh <ディレクトリ>
# シンボリックリンクは runner のほかのファイルを公開させうる。ドットで始まるもの（.assetsignore など）は cf が設定として読む
set -eu

[ $# -eq 1 ] && [ -n "$1" ] || {
	echo "使い方: preview-files.sh <ディレクトリ>" >&2
	exit 2
}

# 名前は PR が決められるので、ログには出さない
reject() {
	echo "プレビューに使えない: $1" >&2
	exit 1
}

[ ! -L "$1" ] && [ -d "$1" ] || reject "ディレクトリでない"
odd=$(find "$1" ! -type f ! -type d)
[ -z "$odd" ] || reject "ふつうのファイルとディレクトリ以外（シンボリックリンクなど）がある"
hidden=$(find "$1" -mindepth 1 -name '.*')
[ -z "$hidden" ] || reject "ドットで始まる名前がある"
[ -f "$1/index.html" ] || reject "index.html が無い"
