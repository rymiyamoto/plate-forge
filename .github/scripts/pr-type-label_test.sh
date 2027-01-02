#!/bin/sh
# pr-type-label.sh のテスト。リポジトリの最上位で動かす
set -eu

fail=0
# 呼ぶ側のロケールで結果が変わらないことを見るため、どのケースもこれらのロケールで実行する。
# LC_ALL を外した形も入れるのは、スクリプトが LC_ALL を export しないと LANG・LC_CTYPE が子の sed に効くため
locales='LC_ALL=C LC_ALL=C.UTF-8 LANG=C.UTF-8 LC_CTYPE=C.UTF-8'
# 期待するラベル（当てはまらないものは -）と、タイトルをタブで区切る
cases='type: feat	feat: 日本語の要約
type: fix	fix: 直す
type: refactor	refactor: 書き直す
type: perf	perf: 速くする
type: test	test: 足す
type: docs	docs: 書く
type: ci	ci: 直す
type: chore	chore: 片付ける
type: revert	revert: 戻す
type: feat	feat(web): scope 付き
type: feat	feat!: 破壊的な変更
type: feat	feat(web)!: scope と ! 付き
type: fix	fix:  空白が 2 つ
type: fix	fix:	タブ
type: ci	ci: x
-	feat:要約（コロンの後に空白が無い）
-	feat:
-	Feat: 大文字
-	FEAT: 大文字
-	feature: 未知の type
-	wip: 未知の type
-	fixes: 前が当たるだけの type
-	 feat: 先頭に空白
-	要約 feat: 接頭辞が途中にある
-	[WIP] feat: 接頭辞が途中にある
-	feat(): 空の scope
-	feat(a b): scope に空白
-	feat(web: 閉じていない scope
-	feat!(web): ! が scope の前
-	feat !: type の後に空白
-	feat : コロンの前に空白
-	Bump actions/checkout from 7.0.0 to 7.0.1
type: ci	ci: bump actions/checkout from 7.0.0 to 7.0.1
type: ci	ci: Bump actions/checkout from 7.0.0 to 7.0.1
type: chore	chore: bump the dev group in /apps/web with 3 updates
type: chore	chore: Bump vite from 8.0.0 to 8.0.1 in /apps/web
-	feat:　全角空白で区切る
-	feat:　 全角空白の後に半角空白
type: feat	feat: 　要約が全角空白で始まる
type: feat	feat: 要約の中に　全角空白'

tab=$(printf '\t')
while IFS= read -r line; do
	want=${line%%"$tab"*}
	title=${line#*"$tab"}
	for loc in $locales; do
		if got=$(env -u LC_ALL -u LC_CTYPE -u LANG "$loc" sh .github/scripts/pr-type-label.sh "$title" 2>/dev/null); then
			code=0
		else
			code=$?
		fi
		if [ "$want" = - ]; then
			[ "$code" -eq 1 ] && [ -z "$got" ] && continue
		else
			[ "$code" -eq 0 ] && [ "$got" = "$want" ] && continue
		fi
		echo "「${title}」（${loc}）: 期待 ${want}、結果 ${got}（終了コード ${code}）" >&2
		fail=1
	done
done <<CASES
$cases
CASES

# 空のタイトル・行末の空白・改行を含むタイトル・引数の数は表に書きにくいので別に見る
expect() {
	want_code=$1
	shift
	for loc in $locales; do
		code=0
		env -u LC_ALL -u LC_CTYPE -u LANG "$loc" sh .github/scripts/pr-type-label.sh "$@" >/dev/null 2>&1 || code=$?
		[ "$code" -eq "$want_code" ] || {
			echo "引数 $# 個（$*、${loc}）: 期待する終了コード ${want_code}、結果 $code" >&2
			fail=1
		}
	done
}
expect 1 ''
expect 1 'feat: '
expect 1 'feat:	'
expect 1 "feat: 1 行目
feat: 2 行目"
expect 1 "要約
feat: 2 行目だけ当たる"
expect 2
expect 2 'feat: a' 'feat: b'

[ "$fail" -eq 0 ] || exit 1
echo "pr-type-label.sh のテストは通った"
