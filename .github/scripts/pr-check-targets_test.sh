#!/bin/sh
# pr-check-targets.sh のテスト。リポジトリの最上位で動かす
set -eu

script=$PWD/.github/scripts/pr-check-targets.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com

git init -q "$tmp/repo"
cd "$tmp/repo"
mkdir -p old
echo x >old/a.go
echo x >keep
git add -A
git commit -qm base
base=$(git rev-parse HEAD)

# PR で files を変えたときのマージコミットを HEAD にする。- で始まるものは消す
merge() {
	git reset -q --hard "$base"
	for file in $1; do
		case "$file" in
		-*) rm "${file#-}" ;;
		*)
			mkdir -p "$(dirname "$file")"
			echo y >"$file"
			;;
		esac
	done
	git add -A
	git commit -qm head --allow-empty
	git reset -q --hard "$(git commit-tree -p "$base" -p HEAD -m merge 'HEAD^{tree}')"
}

fail=0
# 期待する終了コード・期待する出力・変えるファイル・一覧をタブで区切る。出力と一覧の改行は ; で書く
cases='0	a=true	x/b	[*];all;[a];x/**
0	a=true	x/y/b	[*];all;[a];x/**
0	a=true	x/.b	[*];all;[a];x/**
0	a=false	xx/b	[*];all;[a];x/**
0	a=false	z/x/b	[*];all;[a];x/**
0	a=true	b.sh	[*];all;[a];**/*.sh
0	a=true	x/y/b.sh	[*];all;[a];**/*.sh
0	a=false	b.shx	[*];all;[a];**/*.sh
0	a=true	x/b.go	[*];all;[a];x/**/*.go
0	a=true	x/y/z/b.go	[*];all;[a];x/**/*.go
0	a=true	x/b.sh	[*];all;[a];x/*.sh
0	a=false	x/y/b.sh	[*];all;[a];x/*.sh
0	a=false	x/y.sh/b	[*];all;[a];x/*.sh
0	a=true	x/n.sh	[*];all;[a];x/n*.sh
0	a=true	x/n_t.sh	[*];all;[a];x/n*.sh
0	a=true	M	[*];all;[a];M
0	a=false	x/M	[*];all;[a];M
0	a=false	m	[*];all;[a];M
0	a=true	あ/b.go	[*];all;[a];**/*.go
0	a=true	-old/a.go	[*];all;[a];old/**
0	a=true;b=true	-old/a.go new/a.go	[*];all;[a];old/**;[b];new/**
0	a=true;b=false	x	[*];all;[a];x;[b];y
0	a=true;b=true	x y	[*];all;[a];x;[b];y
0	a=false;b=true	y	[*];all;[a];x;[b];z;y
0	a=true		[*];all;[a]
0	a=false		[*];all;[a];**
0	a=true;b=true;c=true	all	[*];all;[a];x;[b];y;[c]
0	a=true	y	[*];[a];x
0	a-1=true	x	# 説明;;[*];# 説明;[a-1];;# 説明;x
1		x	
1		x	[*];x
1		x	[a];x
1		x	x;[*];[a];x
1		x	[*];[a];x;[*];y
1		x	[*];[];x
1		x	[*];[a];x;[]
1		x	[*];[A];x
1		x	[*];[a=true];x
1		x	[*];[a];!x
1		x	[*];[a];x?
1		x	[*];[a];x+
1		x	[*];[a];[xy]z
1		x	[*];[a];a**
1		x	[*];[a];**.sh
1		x	[*];[a];x/***
1		x	[*];[a];x y'

tab=$(printf '\t')
while IFS= read -r line; do
	want=${line%%"$tab"*}
	rest=${line#*"$tab"}
	out=${rest%%"$tab"*}
	rest=${rest#*"$tab"}
	files=${rest%%"$tab"*}
	list=${rest#*"$tab"}
	merge "$files"
	code=0
	got=$(printf '%s' "$list" | tr ';' '\n' | sh "$script" 2>"$tmp/err") || code=$?
	# 落ちた回の出力は使われない
	[ "$want" -eq 0 ] || got=
	[ "$code" -eq "$want" ] && [ "$(printf '%s' "$got" | tr '\n' ';')" = "$out" ] || {
		echo "「${files}」と「${list}」: 期待 ${want}（${out}）、結果 ${code}（${got}）$(cat "$tmp/err")" >&2
		fail=1
	}
done <<CASES
$cases
CASES

# HEAD がマージコミットでないときと、git が親を読めないとき
expect_broken() {
	if printf '[*]\n[a]\nx\n' | sh "$script" >/dev/null 2>&1; then
		echo "$1 のに通った" >&2
		fail=1
	fi
}
merge x
git reset -q --hard 'HEAD^2'
expect_broken "マージコミットでない"
merge x
git update-ref --no-deref HEAD "$(git commit-tree -p HEAD -p "$base" -m broken 'HEAD^{tree}')"
tree=$(git rev-parse 'HEAD^1^{tree}')
rm -f ".git/objects/$(printf '%s' "$tree" | cut -c1-2)/$(printf '%s' "$tree" | cut -c3-)"
expect_broken "比べる木を読めない"

[ "$fail" -eq 0 ] || exit 1
echo "pr-check-targets.sh のテストは通った"
