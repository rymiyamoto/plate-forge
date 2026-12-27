#!/bin/sh
# preview-files.sh のテスト。リポジトリの最上位で動かす
set -eu

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

fail=0
# 期待する終了コード・出力に含む文字・置くものをタブで区切る。置くものは「種類:パス」で、
# f はファイル、d はディレクトリ、l はシンボリックリンク、p は名前付きパイプ
cases='0		f:index.html
0		f:index.html f:_headers f:assets/a.js f:fonts/a.b.otf d:empty
1	index.html が無い	d:assets
1	index.html が無い	f:assets/index.html
1	index.html が無い	d:index.html
1	シンボリックリンク	l:index.html
1	シンボリックリンク	f:index.html l:assets/a.js
1	シンボリックリンク	f:index.html p:pipe
1	ドットで始まる	f:index.html f:.assetsignore
1	ドットで始まる	f:index.html f:assets/.env
1	ドットで始まる	f:index.html f:.cloudflare/config.json'

tab=$(printf '\t')
while IFS= read -r line; do
	want=${line%%"$tab"*}
	rest=${line#*"$tab"}
	text=${rest%%"$tab"*}
	files=${rest#*"$tab"}
	rm -rf "$tmp/site"
	mkdir "$tmp/site"
	for file in $files; do
		path=$tmp/site/${file#*:}
		mkdir -p "$(dirname "$path")"
		case "$file" in
		f:*) echo x >"$path" ;;
		d:*) mkdir "$path" ;;
		l:*) ln -s /etc/hosts "$path" ;;
		p:*) mkfifo "$path" ;;
		esac
	done
	code=0
	got=$(sh .github/scripts/preview-files.sh "$tmp/site" 2>&1) || code=$?
	case "$code:$got" in
	"$want:"*"$text"*) ;;
	*)
		echo "「${files}」: 期待 ${want}（${text}）、結果 ${code}（${got}）" >&2
		fail=1
		;;
	esac
done <<CASES
$cases
CASES

# ディレクトリの渡し方の誤りは表に書きにくいので別に見る
expect() {
	want=$1
	shift
	code=0
	sh .github/scripts/preview-files.sh "$@" >/dev/null 2>&1 || code=$?
	[ "$code" -eq "$want" ] || {
		echo "引数 $# 個（$*）: 期待する終了コード ${want}、結果 $code" >&2
		fail=1
	}
}
rm -rf "$tmp/site"
mkdir "$tmp/site"
echo x >"$tmp/site/index.html"
ln -s "$tmp/site" "$tmp/link"
expect 0 "$tmp/site"
expect 1 "$tmp/link"
expect 1 "$tmp/none"
expect 1 "$tmp/site/index.html"
expect 2
expect 2 ''
expect 2 "$tmp/site" x

[ "$fail" -eq 0 ] || exit 1
echo "preview-files.sh のテストは通った"
