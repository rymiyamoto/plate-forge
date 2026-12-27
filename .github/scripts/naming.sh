#!/bin/sh
# ブランチ名・コミットの 1 行目・PR のタイトルが決まり（docs/development/conventions.md の「PR の形」）に合うかを終了コードで返す。
# 0 は合う、1 は合わない、2 は使い方の誤り
#   naming.sh title <タイトル>       合えば type を出す
#   naming.sh branch <ブランチ名>
#   naming.sh commit-msg <ファイル>  commit-msg の hook 用
#   naming.sh commits                CI 用。標準入力は「<sha><タブ><1 行目>」の並び
#   naming.sh pre-push               pre-push の hook 用。標準入力は git が hook に渡す形
# 入力の文字列は、CI のログに出すとワークフローコマンドとして読まれうるので、どこにも出さない（16 進と確かめた sha だけ出す）
set -eu
# 文字の範囲と [[:space:]] がロケールで変わるので固定する
export LC_ALL=C

types='feat|fix|refactor|perf|test|docs|ci|chore|revert'
nl='
'
tab=$(printf '\t')

usage() {
	echo "使い方: naming.sh title <タイトル> | branch <ブランチ名> | commit-msg <ファイル> | commits | pre-push" >&2
	exit 2
}

type_names() {
	printf '%s\n' "$types" | sed 's/|/・/g'
}

# 入力を待って固まらないよう、端末なら読まない
need_input() {
	[ ! -t 0 ] || usage
}

is_hex() {
	case "$1" in
	'' | *[!0-9a-f]*) return 1 ;;
	esac
}

matches() {
	# grep は行ごとに見るので、改行を含むものは 1 行だけ合っても通らないよう先に外す
	case "$1" in
	*"$nl"*) return 1 ;;
	esac
	printf '%s\n' "$1" | grep -Eq "$2"
}

title_ok() {
	matches "$1" "^($types)(\([^()[:space:]]+\))?!?:[[:space:]]+[^[:space:]]"
}

branch_ok() {
	matches "$1" "^(main|(renovate|dependabot)/.+|($types)/[a-z0-9]+(_[a-z0-9]+){1,3})\$"
}

# git が自分で付ける 1 行目は直さずに使えるようにする
commit_ok() {
	title_ok "$1" ||
		matches "$1" "^Merge ((remote-tracking )?branch(es)?|tags?|commits?) '." ||
		matches "$1" '^Merge pull request #[0-9]+ from .' ||
		matches "$1" '^(Revert|Reapply) ".+"$'
}

autosquash() {
	matches "$1" '^(fixup|squash|amend)! .'
}

title_help() {
	echo "$1が「type: 日本語の要約」の形でない（例 fix: 小さい文字が欠けるのを直す）。type は $(type_names)。コロンの後に半角の空白を置く" >&2
}

branch_help() {
	echo "$1が「type/snake_case」の形でない（例 feat/strict_csp）。type は $(type_names)。その後は小文字の英数字の語を _ で 2〜4 語つなぐ" >&2
}

check_title() {
	title_ok "$1" || {
		title_help "タイトル"
		exit 1
	}
	printf '%s\n' "$1" | sed -E 's/^([a-z]+).*$/\1/'
}

check_branch() {
	branch_ok "$1" || {
		branch_help "ブランチ名"
		exit 1
	}
}

check_commit_msg() {
	[ -f "$1" ] || usage
	msg=$(git stripspace --strip-comments <"$1")
	line=${msg%%"$nl"*}
	commit_ok "$line" || autosquash "$line" || {
		title_help "コミットの 1 行目"
		exit 1
	}
}

check_commits() {
	need_input
	bad=
	while IFS= read -r line || [ -n "$line" ]; do
		sha=${line%%"$tab"*}
		{ [ "$sha" != "$line" ] && is_hex "$sha"; } || usage
		commit_ok "${line#*"$tab"}" || bad="$bad $(printf '%.7s' "$sha")"
	done
	[ -z "$bad" ] || {
		title_help "コミットの 1 行目"
		echo "合わないコミット:${bad}（fixup!・squash!・amend! は元のコミットにまとめる）" >&2
		exit 1
	}
}

check_pre_push() {
	need_input
	bad=
	while IFS= read -r line || [ -n "$line" ]; do
		# local ref は HEAD^{/a b} のように空白を含みうるので、後ろから切り出す
		rest=${line% *}
		remote_ref=${rest##* }
		rest=${rest% *}
		local_oid=${rest##* }
		{ is_hex "${line##* }" && is_hex "$local_oid" && [ "$local_oid" != "$rest" ]; } || usage
		# 削除は、合わない名前のブランチを片付けられるよう止めない
		case "$local_oid" in
		*[!0]*) ;;
		*) continue ;;
		esac
		case "$remote_ref" in
		refs/heads/*) branch_ok "${remote_ref#refs/heads/}" || bad=1 ;;
		esac
	done
	[ -z "$bad" ] || {
		branch_help "push 先のブランチ名"
		echo "手元のブランチは git branch -m <新しい名前> で変えられる" >&2
		exit 1
	}
}

case "$#:${1-}" in
2:title) check_title "$2" ;;
2:branch) check_branch "$2" ;;
2:commit-msg) check_commit_msg "$2" ;;
1:commits) check_commits ;;
1:pre-push) check_pre_push ;;
*) usage ;;
esac
