#!/bin/sh
# PR check の needs（toJSON(needs)）を標準入力で受け、実行するはずの検査がすべて通り、ほかは飛ばされたときだけ 0 で終わる
set -eu

result=$(jq -r '
	.changes as $changes
	| if $changes.result != "success" then "fail\t実行する検査を選べていない（changes: \($changes.result)）"
		else (keys + ($changes.outputs | keys) | unique - ["changes"])[] as $name
			| [$changes.outputs[$name], .[$name].result] as $state
			| if $state == ["true", "success"] then "ok\t\($name)"
				elif $state == ["false", "skipped"] then "skip\t\($name)"
				else "fail\t\($name)（対象: \($state[0])、結果: \($state[1])）"
				end
		end
') && [ -n "$result" ] || {
	echo "検査の結果を読めない" >&2
	exit 1
}

pick() {
	printf '%s\n' "$result" | awk -F '\t' -v k="$1" '$1 == k { print "  " $2 }'
}

printf '通った:\n%s\n変更に関係しないので実行していない:\n%s\n' "$(pick ok)" "$(pick skip)"
failed=$(pick fail)
if [ -n "$failed" ]; then
	printf '通っていない:\n%s\n' "$failed"
	echo "直して push するか、落ちた job を再実行する（この job も自動でやり直される）"
	exit 1
fi
