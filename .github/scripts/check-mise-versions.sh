#!/bin/sh
# shellcheck disable=SC2016 # awk のプログラムの $ は awk のもの
# 手元の mise と CI が別々に固定している道具の版（と CI が照らす sha256）が揃っているかを確かめる。
# CI は第三者の action を使えず mise を入れないので、mise.toml・mise.lock を読んで workflow と比べる。
# CI でも固定する道具を足すときは、下の TINYGO|GOLANGCI_LINT の箇所と check_pinned を直す。
# リポジトリの最上位で、git の作業ツリーの中で動かす
set -eu

fail=0
err() {
	echo "$*" >&2
	fail=1
}

# 1 件だけ見つかることを確かめてから値を返す（0 件や重複は読み違いになるので止める）
one() {
	label=$1
	shift
	out=$("$@") || {
		echo "$label を読めない" >&2
		exit 1
	}
	n=$(printf '%s' "$out" | grep -c '' || :)
	[ "$n" -eq 1 ] || {
		echo "$label が 1 件でない（$n 件）" >&2
		exit 1
	}
	printf '%s\n' "$out"
}

[ -f mise.toml ] && [ -f mise.lock ] && [ -f .node-version ] || {
	echo "mise.toml・mise.lock・.node-version が無い（リポジトリの最上位で動かす）" >&2
	exit 1
}

# mise は mise.toml のほかにも設定ファイル・版のファイル・タスクのディレクトリを探して読み、[env] の _.source・
# [hooks]・[tasks] はコマンドを動かせるので、決めた 3 つのほかはリポジトリに入れさせない
# quotePath を切っても、改行や " を含む名前は引用符で囲まれて読み違えるので止める
files=$(git -c core.quotePath=false ls-files) || {
	echo "git ls-files が失敗した（git の作業ツリーの中で動かす）" >&2
	exit 1
}
quoted=$(printf '%s\n' "$files" | grep '^"' || :)
[ -z "$quoted" ] || {
	printf '改行や " を含むファイル名は扱えない:\n%s\n' "$quoted" >&2
	exit 1
}
others=$(printf '%s\n' "$files" | awk '
	{ n = $0; sub(/.*\//, "", n) }
	$0 == "mise.toml" || $0 == "mise.lock" || $0 == ".node-version" { next }
	n ~ /^\.?mise(\..*)?\.(toml|lock)$/ || n ~ /^\.?rtx(\..*)?\.toml$/ ||
	n == ".tool-versions" || n == ".node-version" || n == ".nvmrc" ||
	$0 ~ /(^|\/)\.config\/mise(\.toml|\/)/ || $0 ~ /(^|\/)\.?mise(-tasks)?\// { print }
')
[ -z "$others" ] || err "mise.toml・mise.lock・.node-version のほかに mise が読むファイルがある:
$others"

# mise.toml を、行末のコメント・空白・CRLF を除いて読む。[tools] は 名前 = "数字の版"（backend なし）、
# [settings] は下の 3 つを値まで決めた形でだけ認める（照合を緩める設定や、node 以外の版のファイルを読ませない）。
# tool <名前> <版>・bad <理由> を出す
toml=$(awk '
	BEGIN { want["locked=true"]; want["lockfile=true"]; want["idiomatic_version_file_enable_tools=[\"node\"]"] }
	{ sub(/\r$/, ""); sub(/[ \t]*#.*$/, ""); sub(/^[ \t]+/, "") }
	$0 == "" { next }
	/^\[/ {
		sec = $0
		if (sec != "[tools]" && sec != "[settings]") print "bad mise.toml に [tools]・[settings] 以外の節がある: " $0
		next
	}
	sec == "" { print "bad mise.toml の節の前にキーがある: " $0; next }
	sec == "[tools]" {
		if ($0 !~ /^[a-z0-9-]+[ \t]*=[ \t]*"[0-9.]+"$/) { print "bad mise.toml の [tools] は 名前 = \"版\" で書く: " $0; next }
		v = $0; sub(/[ \t]*=.*/, ""); sub(/^[^"]*"/, "", v); sub(/"$/, "", v)
		if ($0 == "node") print "bad mise.toml に node を書かない（.node-version から読む）"
		else print "tool " $0 " " v
		next
	}
	sec == "[settings]" {
		s = $0; gsub(/[ \t]/, "", s)
		if (s in want) seen[s]++
		else { print "bad mise.toml の [settings] は locked = true・lockfile = true・idiomatic_version_file_enable_tools = [\"node\"] だけを認める: " $0; other = 1 }
	}
	END { if (!other) for (s in want) if (seen[s] != 1) print "bad mise.toml の [settings] に " s " が 1 つでない" }
' mise.toml) || {
	echo "mise.toml を読めない" >&2
	exit 1
}
bad=$(printf '%s\n' "$toml" | sed -n 's/^bad //p')
[ -z "$bad" ] || err "$bad"

mise_tool() {
	one "mise.toml の $1" awk -v t="$1" '$1 == "tool" && $2 == t { print $3 }' <<EOF
$toml
EOF
}

# mise.lock の [[tools.<名前>]] の version・specifiers と、linux-x64（CI の runner）の checksum
lock_field() {
	one "mise.lock の $1 の $2" awk -v t="$1" -v f="$2" '
		/^\[/ { sec = $0 }
		sec == "[[tools." t "]]" && f == "version" && $1 == "version" { gsub(/"/, "", $3); print $3 }
		sec == "[[tools." t "]]" && f == "specifiers" && $1 == "specifiers" { print }
		sec == "[tools." t ".\"platforms.linux-x64\"]" && f == "checksum" && $1 == "checksum" {
			gsub(/"/, "", $3); sub(/^sha256:/, "", $3); print $3 }
	' mise.lock
}

# mise.toml の版（系列でも）で mise.lock が作られているか
tools=$(printf '%s\n' "$toml" | awk '$1 == "tool" { print $2 }')
for t in $tools; do
	v=$(mise_tool "$t")
	spec=$(lock_field "$t" specifiers)
	lv=$(lock_field "$t" version)
	[ "$spec" = "specifiers = [\"$v\"]" ] || err "mise.lock の $t が mise.toml の $v で作られていない（mise lock を流す）: $spec"
	case "$lv" in
	"$v" | "$v".*) ;;
	*) err "mise.lock の $t $lv が mise.toml の $v の系列でない（mise lock を流す）" ;;
	esac
done

# CI が版を書く場所。action を workflow の外に分けても見落とさないよう、.github/actions の下も見る
wfs=$(printf '%s\n' "$files" | grep -E '^\.github/(workflows/[^/]*\.ya?ml|actions/(.*/)?action\.ya?ml)$' || :)
[ -n "$wfs" ] || {
	echo ".github/workflows に workflow が無い" >&2
	exit 1
}

# 版と sha256 は step の env に NAME: 値 の 1 行で書く。ダウンロードするファイルでは、URL を *_VERSION から作り、
# sha256sum で *_SHA256 と照らしていることを確かめる（版や sha256 を直書きすると、ここで比べられない）。
# def <名前> <値>・gover <値>・bad <場所> <理由> を出す
oldifs=$IFS
IFS='
'
set -f
# shellcheck disable=SC2086 # 改行区切りのファイルの一覧を引数に分ける
scan=$(awk '
	/^[ \t]*#/ { next }
	{ l = $0; sub(/\r$/, "", l); at = FILENAME ":" FNR; x = (l ~ /TINYGO_/) ? "TINYGO" : "GOLANGCI_LINT" }
	l ~ /^[ \t]+(TINYGO|GOLANGCI_LINT)_(VERSION|SHA256)[ \t]*:/ {
		k = l; sub(/^[ \t]+/, "", k); sub(/[ \t]*:.*/, "", k)
		v = l; sub(/^[^:]*:[ \t]*/, "", v); sub(/[ \t]+#.*$/, "", v); sub(/[ \t]+$/, "", v)
		if (v ~ /^"[0-9a-f.]+"$/ || v ~ /^\047[0-9a-f.]+\047$/) v = substr(v, 2, length(v) - 2)
		if (v ~ /^[0-9a-f.]+$/) { print "def " k " " v; defs[FILENAME, k] = 1 }
		else { print "bad " at " " k " の値を読めない: " v; ng[FILENAME, x] = 1 }
		next
	}
	l ~ /(TINYGO|GOLANGCI_LINT)_(VERSION|SHA256)["\047]?[ \t]*:/ {
		print "bad " at " 読めない書き方（env に NAME: 値 の 1 行で書く）"; ng[FILENAME, x] = 1; next
	}
	l ~ /^[ \t]*(-[ \t]+)?go-version[ \t]*:/ {
		v = l; sub(/^[^:]*:[ \t]*/, "", v); sub(/[ \t]+#.*$/, "", v); gsub(/["\047 \t]/, "", v)
		if (v ~ /^[0-9.]+(\.x)?$/) print "gover " v
		else if (v !~ /^\$\{\{matrix\./) print "bad " at " go-version は数字の版か ${{ matrix.… }} で書く: " v
		next
	}
	l ~ /go-version["\047]?[ \t]*:/ { print "bad " at " go-version が読めない書き方（with に go-version: 値 の 1 行で書く）"; next }
	l ~ /tinygo-org\/tinygo\/releases/ {
		dl[FILENAME, "TINYGO"] = 1
		if (l !~ /TINYGO_VERSION/) { print "bad " at " TinyGo の URL を TINYGO_VERSION から作っていない"; ng[FILENAME, "TINYGO"] = 1 }
	}
	l ~ /golangci\/golangci-lint\/releases/ {
		dl[FILENAME, "GOLANGCI_LINT"] = 1
		if (l !~ /GOLANGCI_LINT_VERSION/) { print "bad " at " golangci-lint の URL を GOLANGCI_LINT_VERSION から作っていない"; ng[FILENAME, "GOLANGCI_LINT"] = 1 }
	}
	l ~ /sha256sum/ && l ~ /TINYGO_SHA256/ { sha[FILENAME, "TINYGO"] = 1 }
	l ~ /sha256sum/ && l ~ /GOLANGCI_LINT_SHA256/ { sha[FILENAME, "GOLANGCI_LINT"] = 1 }
	END {
		for (fk in dl) {
			if (fk in ng) continue
			split(fk, p, SUBSEP)
			if (!((p[1], p[2] "_VERSION") in defs) || !((p[1], p[2] "_SHA256") in defs))
				print "bad " p[1] " で落としているのに、" p[2] "_VERSION・" p[2] "_SHA256 を env に書いていない"
			else if (!(fk in sha))
				print "bad " p[1] " で落としたものを、sha256sum で " p[2] "_SHA256 と照らしていない"
		}
	}
' $wfs) || {
	echo ".github の workflow を読めない" >&2
	exit 1
}
IFS=$oldifs
set +f

bad=$(printf '%s\n' "$scan" | sed -n 's/^bad //p')
[ -z "$bad" ] || {
	err "$bad"
	exit 1
}

# def の値を並べる（1 件も無ければ、名前を変えたなどで比べられていないので落とす）
def_values() {
	out=$(printf '%s\n' "$scan" | awk -v k="$1" '$1 == "def" && $2 == k { print $3 }')
	[ -n "$out" ] || {
		echo ".github の workflow に $1 が無い" >&2
		exit 1
	}
	printf '%s\n' "$out"
}

# (1) 道具の名前、(2) workflow の変数の頭
check_pinned() {
	v=$(mise_tool "$1")
	sum=$(lock_field "$1" checksum)
	# for の一覧の中のコマンド置換は失敗しても set -e で止まらないので、先に変数に入れる
	vs=$(def_values "$2_VERSION")
	ss=$(def_values "$2_SHA256")
	for w in $vs; do
		[ "$w" = "$v" ] || err "workflow の $2_VERSION が $w で mise.toml の $1 $v と違う"
	done
	for w in $ss; do
		[ "$w" = "$sum" ] || err "workflow の $2_SHA256 が $w で mise.lock の $1 linux-x64 の sha256 と違う"
	done
}

check_pinned tinygo TINYGO
check_pinned golangci-lint GOLANGCI_LINT

gl=$(mise_tool golangci-lint)
minor=$(one "Makefile の GOLANGCI_LINT_MINOR" sed -n 's/^override GOLANGCI_LINT_MINOR := \([0-9.]*\)$/\1/p' Makefile)
case "$gl" in
"$minor".*) ;;
*) err "mise.toml の golangci-lint $gl が Makefile の GOLANGCI_LINT_MINOR $minor の系列でない" ;;
esac

# Go は「1.27」のように系列で固定する。workflow の go-version: に数字で書いた版（今は TinyGo の job だけ）は
# すべてこの系列（1.27 か 1.27.x）と比べる。${{ matrix.… }} と go-version-file は比べない（ほかの書き方は上で落とす）
go=$(mise_tool go)
printf '%s\n' "$go" | grep -Eqx '[0-9]+\.[0-9]+' || err "mise.toml の go は 1.27 のように系列で書く: $go"
gvs=$(printf '%s\n' "$scan" | awk '$1 == "gover" { print $2 }')
for w in $gvs; do
	[ "$w" = "$go" ] || [ "$w" = "$go.x" ] || err "workflow の go-version が $w で mise.toml の go $go と違う"
done
# go.mod は 1.26 とも 1.26.0 とも書けるので、系列どうしで比べる
mod=$(one "core/go.mod の go" sed -n 's/^go \([0-9][0-9.]*\)$/\1/p' core/go.mod)
mod=$(printf '%s\n' "$mod" | cut -d. -f1-2)
lower=$(printf '%s\n%s\n' "$mod" "$go" | sort -t. -k1,1n -k2,2n | head -n 1)
[ "$lower" = "$mod" ] || err "mise.toml の go $go が core/go.mod の go $mod より古い"

# Node は .node-version を mise も CI（node-version-file）も読む。mise.lock がその版で作られているかだけを見る
node=$(one ".node-version" sed -n '1p' .node-version)
spec=$(lock_field node specifiers)
[ "$spec" = "specifiers = [\"$node\"]" ] || err "mise.lock の node が .node-version（$node）で作られていない（mise lock を流す）: $spec"

[ "$fail" -eq 0 ] || exit 1
echo "mise と CI の道具の版は揃っている"
