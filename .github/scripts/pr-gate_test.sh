#!/bin/sh
# pr-gate.sh のテスト。リポジトリの最上位で動かす
set -eu

fail=0
# 期待する終了コード・出力に含む文字・run の並びをタブで区切る。run は「workflow:number:状態か結果」で、
# self は判定する側の run
cases='0	pins: success	self pins:1:success
0	go: success	self pins:1:success go:1:success
0	go: skipped	self pins:1:success go:1:skipped
0	go: neutral	self pins:1:success go:1:neutral
1	go: failure https://example.com/3	self pins:1:success go:1:failure
1	go: cancelled	self pins:1:success go:1:cancelled
1	go: timed_out	self pins:1:success go:1:timed_out
1	go: action_required	self pins:1:success go:1:action_required
1	go: startup_failure	self pins:1:success go:1:startup_failure
1	go: stale	self pins:1:success go:1:stale
1	go: 	self pins:1:success go:1:
1	pins: failure	self pins:1:failure
3	go: queued	self pins:1:success go:1:queued
3	go: in_progress	self pins:1:success go:1:in_progress
3	go: waiting	self pins:1:success go:1:waiting
3	go: pending	self pins:1:success go:1:pending
3	go: requested	self pins:1:success go:1:requested
3	web: in_progress	self pins:1:success go:1:failure web:1:in_progress
3	pins の run がまだ無い	self
3	pins の run がまだ無い	self go:1:success
3	pins の run がまだ無い	self go:1:failure
3	この run 自身がまだ一覧に無い	pins:1:success
3	この run 自身がまだ一覧に無い	
0	go: success	self pins:1:success go:9:cancelled go:10:success
0	go: success	self pins:1:success go:10:success go:9:failure
1	go: failure	self pins:1:success go:10:failure go:9:success
3	go: queued	self pins:1:success go:2:queued go:1:success
1	go: failure	self pins:1:success go:1:failure go:2:skipped go:3:skipped
0	go: success	self pins:1:success go:1:failure go:2:success go:3:skipped
3	go: in_progress	self pins:1:success go:1:in_progress go:2:skipped
0	go: skipped	self pins:1:success go:1:skipped go:2:skipped
0	pins: success	self gate:1:cancelled gate:2:failure pins:1:success
0	go: success	go:1:failure self pins:1:success go:2:success
0	pins: success	self pins:1:success preview:1:failure
0	pins: success	self pins:1:success preview:1:in_progress cleanup:1:queued
1	go: failure	self pins:1:success go:1:failure preview:1:success
3	pins の run がまだ無い	self preview:1:success'

# shellcheck disable=SC2016 # $ は jq の変数
to_json='
	[splits(" +") | select(. != "")
		| if . == "self" then {databaseId: 1, workflowDatabaseId: "gate", number: 100, status: "in_progress", conclusion: ""}
			else split(":") as [$wf, $n, $state]
			| {databaseId: 3, workflowDatabaseId: $wf, number: ($n | tonumber)}
				+ if IN($state; "queued", "in_progress", "waiting", "pending", "requested")
					then {status: $state, conclusion: ""}
					else {status: "completed", conclusion: $state} end
			end
		| . + {name: .workflowDatabaseId, url: "https://example.com/\(.databaseId)"}]'

tab=$(printf '\t')
while IFS= read -r line; do
	want=${line%%"$tab"*}
	rest=${line#*"$tab"}
	text=${rest%%"$tab"*}
	runs=${rest#*"$tab"}
	json=$(printf '%s\n' "$runs" | jq -R "$to_json")
	code=0
	got=$(printf '%s\n' "$json" | sh .github/scripts/pr-gate.sh 1 pins preview cleanup 2>&1) || code=$?
	case "$code:$got" in
	"$want:"*"$text"*) ;;
	*)
		echo "「${runs}」: 期待 ${want}（${text}）、結果 ${code}（${got}）" >&2
		fail=1
		;;
	esac
done <<CASES
$cases
CASES

# 読めない返事と引数の誤りは表に書きにくいので別に見る
expect() {
	want=$1
	input=$2
	shift 2
	code=0
	printf '%s' "$input" | sh .github/scripts/pr-gate.sh "$@" >/dev/null 2>&1 || code=$?
	[ "$code" -eq "$want" ] || {
		echo "入力「${input}」、引数 $# 個（$*）: 期待する終了コード ${want}、結果 $code" >&2
		fail=1
	}
}
failed_go=$(printf '%s\n' 'self pins:1:success go:1:failure' | jq -cR "$to_json")
expect 3 '' 1 pins
expect 3 '[{' 1 pins
expect 1 "$failed_go" 1 pins
expect 1 "$failed_go" 1 pins 'go x'
expect 0 "$failed_go" 1 pins 'x' go
expect 3 '{"message": "Server Error"}' 1 pins
expect 2 '[]'
expect 2 '[]' 1
expect 2 '[]' 1 ''
expect 2 '[]' '' pins
expect 2 '[]' x1 pins

[ "$fail" -eq 0 ] || exit 1
echo "pr-gate.sh のテストは通った"
