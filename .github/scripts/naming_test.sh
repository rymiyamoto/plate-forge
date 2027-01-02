#!/bin/sh
# naming.sh のテスト。リポジトリの最上位で動かす
set -eu

fail=0
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
# 手元の core.commentChar などで結果が変わらないようにする
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null

# 呼ぶ側のロケールで結果が変わらないことを見るため、どのケースもこれらのロケールで実行する（pr-type-label_test.sh と同じ）
locales='LC_ALL=C LC_ALL=C.UTF-8 LANG=C.UTF-8 LC_CTYPE=C.UTF-8'
tab=$(printf '\t')
sha=0123456789abcdef0123456789abcdef01234567
zero=0000000000000000000000000000000000000000

# 期待する終了コードと標準出力を確かめる。落ちるときは理由が標準エラーに出ることも見る
#   check <終了コード> <標準出力> <標準入力のファイル> <naming.sh の引数>...
check() {
	want=$1
	want_out=$2
	stdin=$3
	shift 3
	for loc in $locales; do
		code=0
		out=$(env -u LC_ALL -u LC_CTYPE -u LANG "$loc" sh .github/scripts/naming.sh "$@" <"$stdin" 2>"$tmp/err") || code=$?
		if [ "$code" -eq "$want" ] && [ "$out" = "$want_out" ]; then
			if [ "$want" -eq 0 ]; then
				[ -s "$tmp/err" ] || continue
			else
				[ ! -s "$tmp/err" ] || continue
			fi
		fi
		echo "$*（標準入力「$(cat "$stdin")」、${loc}）: 期待 ${want}「${want_out}」、結果 ${code}「${out}」「$(cat "$tmp/err")」" >&2
		fail=1
	done
}

# 期待する終了コード・サブコマンド・入力をタブで区切る。入力の \n・\t は改行・タブに、{sha}・{zero} はコミットの id にする。
# 入力は、title・branch には引数、commit-msg にはファイル、commits・pre-push には標準入力で渡す
cases='0	title	feat: 要約
0	title	fix: 要約
0	title	refactor: 要約
0	title	perf: 要約
0	title	test: 要約
0	title	docs: 要約
0	title	ci: 要約
0	title	chore: 要約
0	title	revert: 要約
0	title	feat(web)!: 要約
1	title	
1	title	feat
1	title	feat:要約
1	title	feat:　全角空白
1	title	Feat: 要約
1	title	build: 知らない type
1	title	feat: 要約\n
1	title	feat: 要約\n2 行目
1	title	要約\nfeat: 要約
1	title	Merge branch '\''main'\''
1	title	Revert "feat: 要約"
1	title	Reapply "feat: 要約"
1	title	fixup! feat: 要約
0	branch	feat/a_b
0	branch	fix/a_b
0	branch	refactor/a_b
0	branch	perf/a_b
0	branch	test/a_b
0	branch	docs/a_b
0	branch	ci/a_b
0	branch	chore/a_b
0	branch	revert/a_b
1	branch	feat/one
0	branch	feat/one_two
0	branch	feat/one_two_three
0	branch	feat/one_two_three_four
1	branch	feat/one_two_three_four_five
0	branch	feat/3mf_v2
1	branch	
1	branch	feat
1	branch	feat/
1	branch	feat_a_b
1	branch	/a_b
1	branch	feat/_a_b
1	branch	feat/a_b_
1	branch	feat/a__b
1	branch	feat/a_b/c_d
1	branch	feat//a_b
1	branch	Feat/a_b
1	branch	feat/A_b
1	branch	feat/a_B
1	branch	feat/a-b
1	branch	feat/a-b_c
1	branch	feat/a　b_c
1	branch	feat/a b_c
1	branch	feat/日本_語
1	branch	 feat/a_b
1	branch	feat/a_b 
1	branch	build/a_b
1	branch	claude/a_b
1	branch	claude/project-thread-acdldd
0	branch	main
1	branch	main2
1	branch	main/a_b
1	branch	master
0	branch	renovate/vite-8.x
0	branch	dependabot/npm_and_yarn/apps/web/vite-8.0.1
1	branch	renovate
1	branch	renovate/
1	branch	dependabot/
1	branch	xrenovate/a_b
1	branch	feat/a_b\n
1	branch	main\n
1	branch	feat/a_b\nfeat/c_d
1	branch	x\nfeat/a_b
0	commit-msg	feat: 要約
0	commit-msg	feat: 要約\n\n本文
0	commit-msg	# コメント\n\n\nfeat: 要約\n# コメント
0	commit-msg	\n  \nfeat: 要約
1	commit-msg	要約\n\nfeat: 本文だけ合う
1	commit-msg	# feat: コメントだけ
1	commit-msg	\n\n
1	commit-msg	
0	commits	
0	commits	{sha}\tfeat: a\n{sha}\tfix: b\n
2	commits	\n
2	commits	feat: sha が無い
2	commits	\tfeat: sha が空
2	commits	xyz\tfeat: sha が 16 進でない
0	pre-push	
0	pre-push	refs/heads/feat/a_b {sha} refs/heads/feat/a_b {zero}\n
0	pre-push	refs/heads/feat/a_b {sha} refs/heads/feat/a_b {zero}
1	pre-push	refs/heads/claude/x {sha} refs/heads/claude/x {zero}\n
1	pre-push	refs/heads/claude/x {sha} refs/heads/claude/x {zero}
0	pre-push	refs/heads/claude/x {sha} refs/heads/feat/a_b {zero}\n
1	pre-push	refs/heads/feat/a_b {sha} refs/heads/claude/x {sha}\n
0	pre-push	(delete) {zero} refs/heads/claude/x {sha}\n
0	pre-push	refs/tags/v1 {sha} refs/tags/v1 {zero}\n
0	pre-push	refs/notes/commits {sha} refs/notes/commits {zero}\n
0	pre-push	HEAD^{/a b} {sha} refs/heads/feat/a_b {zero}\n
1	pre-push	HEAD^{/a b} {sha} refs/heads/a_b {zero}\n
0	pre-push	refs/heads/main {sha} refs/heads/main {sha}\nrefs/heads/feat/a_b {sha} refs/heads/feat/a_b {zero}\n
1	pre-push	refs/heads/x {sha} refs/heads/x {zero}\nrefs/heads/feat/a_b {sha} refs/heads/feat/a_b {zero}\n
1	pre-push	refs/heads/feat/a_b {sha} refs/heads/feat/a_b {zero}\nrefs/heads/x {sha} refs/heads/x {zero}
1	pre-push	(delete) {zero} refs/heads/y {sha}\nrefs/heads/x {sha} refs/heads/x {zero}\n
2	pre-push	\n
2	pre-push	refs/heads/feat/a_b {sha}\n
2	pre-push	{sha} refs/heads/feat/a_b {zero}\n'

while IFS= read -r line; do
	want=${line%%"$tab"*}
	rest=${line#*"$tab"}
	sub=${rest%%"$tab"*}
	input=$(printf '%s\n' "${rest#*"$tab"}" | sed "s/{sha}/$sha/g; s/{zero}/$zero/g")
	printf '%b' "$input" >"$tmp/input"
	case "$sub" in
	title | branch)
		# 末尾の改行が $( ) で消えないよう、印を付けて後で外す
		arg=$(printf '%b.' "$input")
		arg=${arg%.}
		out=
		[ "$sub:$want" != title:0 ] || out=${arg%%[(!:]*}
		check "$want" "$out" /dev/null "$sub" "$arg"
		;;
	commit-msg) check "$want" '' /dev/null "$sub" "$tmp/input" ;;
	*) check "$want" '' "$tmp/input" "$sub" ;;
	esac
done <<CASES
$cases
CASES

# コミットの 1 行目は commit-msg と commits の両方で見る。期待する終了コードを commit-msg・commits の順に置く
commits='0	0	feat: 要約
0	0	feat(web)!: 要約
1	1	要約
1	1	build: 知らない type
1	1	feat:要約
0	0	Merge branch '\''main'\'' into feat/a_b
0	0	Merge branch '\''main'\'' of https://example.com/a
0	0	Merge branches '\''a'\'' and '\''b'\''
0	0	Merge remote-tracking branch '\''origin/main'\'' into feat/a_b
0	0	Merge remote-tracking branches '\''origin/a'\'' and '\''origin/b'\''
0	0	Merge tag '\''v1'\''
0	0	Merge tags '\''v1'\'' and '\''v2'\''
0	0	Merge commit '\''abc'\''
0	0	Merge commits '\''abc'\'' and '\''def'\''
0	0	Merge pull request #50 from a/b
1	1	Merge pull request
1	1	Merge main
1	1	Merged branch '\''main'\''
1	1	merge branch '\''main'\''
0	0	Revert "feat: 要約"
0	0	Revert "Reapply "feat: 要約""
0	0	Reapply "feat: 要約"
1	1	Revert feat: 要約
1	1	Revert ""
0	1	fixup! feat: 要約
0	1	squash! feat: 要約
0	1	amend! feat: 要約
1	1	fixup!
1	1	fixup feat: 要約'

while IFS= read -r line; do
	want_msg=${line%%"$tab"*}
	rest=${line#*"$tab"}
	want_commits=${rest%%"$tab"*}
	subject=${rest#*"$tab"}
	printf '%s\n' "$subject" >"$tmp/input"
	check "$want_msg" '' /dev/null commit-msg "$tmp/input"
	printf '%s\t%s\n' "$sha" "$subject" >"$tmp/input"
	check "$want_commits" '' "$tmp/input" commits
done <<CASES
$commits
CASES

# 引数の数と、無いファイル
check 2 '' /dev/null
check 2 '' /dev/null unknown
check 2 '' /dev/null title
check 2 '' /dev/null title 'feat: a' 'feat: b'
check 2 '' /dev/null branch
check 2 '' /dev/null commit-msg
check 2 '' /dev/null commit-msg ''
check 2 '' /dev/null commit-msg "$tmp/none"
check 2 '' /dev/null commits x
check 2 '' /dev/null pre-push x

# 標準エラーに、合わないコミットの sha だけが並び、入力の文字列が出ない
expect_err() {
	text=$1
	shift
	err=$(sh .github/scripts/naming.sh "$@" <"$tmp/input" 2>&1 >/dev/null) || :
	case "$err" in
	*'::error'*) ;;
	*"$text"*) return ;;
	esac
	echo "$*: 標準エラーに「${text}」が無いか、入力が出ている: ${err}" >&2
	fail=1
}
printf '%s\t%s\n' aaaaaaaaaa '::error::a' bbbbbbbbbb 'feat: b' cccccccccc '::error::c' >"$tmp/input"
expect_err '合わないコミット: aaaaaaa ccccccc（' commits
printf '%s\n' "HEAD $sha refs/heads/::error::a $zero" >"$tmp/input"
expect_err 'push 先のブランチ名' pre-push
printf '%s\n' '::error::a' >"$tmp/input"
expect_err 'コミットの 1 行目' commit-msg "$tmp/input"
expect_err 'タイトル' title '::error::a'
expect_err 'ブランチ名' branch '::error::a'
expect_err '使い方' '::error::a'
expect_err '使い方' commits

[ "$fail" -eq 0 ] || exit 1
echo "naming.sh のテストは通った"
