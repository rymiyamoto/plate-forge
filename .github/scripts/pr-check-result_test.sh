#!/bin/sh
# pr-check-result.sh のテスト。リポジトリの最上位で動かす
set -eu

fail=0
# 期待する終了コード・出力に含む文字・needs をタブで区切る。needs は「job:結果:対象」で、先頭は changes の結果。
# 対象か結果が - なら、その項目を書かない
cases='0	  a	success a:success:true
0	  b	success a:success:true b:skipped:false
0	  a	success a:skipped:false
1	a（対象: true、結果: skipped）	success a:skipped:true
1	a（対象: true、結果: cancelled）	success a:cancelled:true
1	a（対象: true、結果: failure）	success a:failure:true
1	a（対象: false、結果: failure）	success a:failure:false
1	a（対象: false、結果: cancelled）	success a:cancelled:false
1	a（対象: false、結果: success）	success a:success:false
1	a（対象: true、結果: neutral）	success a:neutral:true
1	a（対象: true、結果: ）	success a::true
1	a（対象: 、結果: success）	success a:success:
1	a（対象: 、結果: skipped）	success a:skipped:
1	a（対象: True、結果: success）	success a:success:True
1	a（対象: null、結果: success）	success a:success:-
1	a（対象: null、結果: skipped）	success a:skipped:-
1	a（対象: true、結果: null）	success a:-:true
1	a（対象: false、結果: null）	success a:-:false
1	b（対象: true、結果: failure）	success a:success:true b:failure:true c:success:true
1	changes: failure	failure a:skipped:-
1	changes: failure	failure a:success:true
1	changes: cancelled	cancelled a:skipped:-
1	changes: skipped	skipped a:skipped:-
1	読めない	success'

# shellcheck disable=SC2016 # $ は jq の変数
to_json='
	split(" ") as [$changes]
	| [split(" ")[1:][] | split(":") | {name: .[0], result: .[1], target: .[2]}] as $jobs
	| ($jobs | map(select(.result != "-") | {key: .name, value: {result, outputs: {}}}) | from_entries)
		+ {changes: {result: $changes,
			outputs: ($jobs | map(select(.target != "-") | {key: .name, value: .target}) | from_entries)}}'

check() {
	want=$1
	text=$2
	code=0
	got=$(printf '%s' "$3" | sh .github/scripts/pr-check-result.sh 2>&1) || code=$?
	case "$code:$got" in
	"$want:"*"$text"*) ;;
	*)
		echo "「$3」: 期待 ${want}（${text}）、結果 ${code}（${got}）" >&2
		fail=1
		;;
	esac
}

tab=$(printf '\t')
while IFS= read -r line; do
	rest=${line#*"$tab"}
	check "${line%%"$tab"*}" "${rest%%"$tab"*}" "$(printf '%s\n' "${rest#*"$tab"}" | jq -R "$to_json")"
done <<CASES
$cases
CASES

# 壊れた入力
while IFS= read -r input; do
	check 1 "" "$input"
done <<'INPUTS'

{
null
[]
{}
"success"
{"a": {"result": "success"}}
{"changes": {"result": "success"}, "a": {"result": "success"}}
{"changes": {"result": "success", "outputs": null}, "a": {"result": "success"}}
{"changes": {"result": "success", "outputs": {"a": "true"}}, "a": "success"}
{"changes": {"result": "success", "outputs": {"a": true}}, "a": {"result": "success"}}
INPUTS

[ "$fail" -eq 0 ] || exit 1
echo "pr-check-result.sh のテストは通った"
