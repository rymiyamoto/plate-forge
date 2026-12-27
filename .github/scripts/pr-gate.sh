#!/bin/sh
# 同じコミットの run の一覧（gh run list --json conclusion,databaseId,name,number,status,url,workflowDatabaseId）を
# 標準入力で受け、マージしてよいかを終了コードで返す。0 は全部通った、1 は落ちたものがある、2 は使い方の誤り、3 はまだ待つ
#   pr-gate.sh <自分の run の id> <必ず動く workflow の name> [<結果を見ない workflow の name>...]
# gh run watch --exit-status は 1 つの run しか見られず skipped も失敗にし、gh pr checks --watch は自分の job も待って終わらないので使えない
set -eu

case "${1-}" in
'' | *[!0-9]*) set -- ;;
esac
[ $# -ge 2 ] && [ -n "$2" ] || {
	echo "使い方: pr-gate.sh <自分の run の id> <必ず動く workflow の name> [<結果を見ない workflow の name>...]" >&2
	exit 2
}

self=$1
required=$2
shift 2

# 関係ないラベルの付け外しで全部の job を飛ばした run は skipped で終わる。それを一番新しい結果とすると
# 前に落ちた run が隠れるので、skipped は、ほかの結果が無い workflow のときだけ使う
result=$(jq -r --argjson self "$self" --arg required "$required" '
	(map(select(.databaseId == $self)) | first) as $me
	| (map(select(.workflowDatabaseId != $me.workflowDatabaseId and (.name | IN($ARGS.positional[]) | not)))
		| group_by(.workflowDatabaseId)
		| map(sort_by(.number) | (map(select(.conclusion != "skipped")) | last) // last)) as $runs
	| (if $me == null then "wait\tこの run 自身がまだ一覧に無い" else empty end),
		(if any($runs[]; .name == $required) then empty else "wait\t\($required) の run がまだ無い" end),
		($runs[]
			| if .status != "completed" then "wait\t\(.name): \(.status)"
				elif IN(.conclusion; "success", "skipped", "neutral") then "ok\t\(.name): \(.conclusion)"
				else "fail\t\(.name): \(.conclusion) \(.url)"
				end)
' --args -- "$@") && [ -n "$result" ] || {
	echo "run の一覧を読めない" >&2
	exit 3
}

pick() {
	printf '%s\n' "$result" | awk -F '\t' -v k="$1" '$1 == k { print "  " $2 }'
}

waiting=$(pick wait)
if [ -n "$waiting" ]; then
	printf '待っている:\n%s\n' "$waiting"
	exit 3
fi
failed=$(pick fail)
if [ -n "$failed" ]; then
	printf '通っていない workflow がある:\n%s\n' "$failed"
	echo "コードを直すなら push する（この job も流れ直す）。流し直しで済むなら、上の run を流し直してから、この job も流し直す。"
	echo "フォークからの PR では、流し直しをメンテナーに頼む。"
	echo "action_required は承認待ちなので、承認してから、この job を流し直す。"
	exit 1
fi
printf 'すべて通った:\n%s\n' "$(pick ok)"
