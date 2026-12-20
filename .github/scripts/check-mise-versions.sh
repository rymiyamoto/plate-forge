#!/bin/sh
# shellcheck disable=SC2016 # awk のプログラムの $ は awk のもの
# 手元の mise と CI が別々に固定している道具の版（と CI が照らす sha256）が揃っているかを確かめる。
# CI は第三者の action を使えず mise を入れないので、mise.toml・mise.lock を読んで workflow と比べる。
# 読めない書き方（決まった形から外れた行）は、比べ漏れになるので揃っていても落とす。
# リポジトリの最上位で動かす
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

# mise は mise.toml のほかにも設定ファイルや版のファイルを探して読み、[env] の _.source・[hooks]・[tasks] は
# コマンドを動かせるので、決めた 3 つのほかは置かせない（サブディレクトリのものも、そこで mise を使うと読まれる）
others=$(find . \( -name .git -o -name node_modules \) -prune -o \( -type f -o -type l \) -print | awk '
	{ n = $0; sub(/.*\//, "", n) }
	$0 == "./mise.toml" || $0 == "./mise.lock" || $0 == "./.node-version" { next }
	n ~ /^\.?mise(\..*)?\.(toml|lock)$/ || n ~ /^\.?rtx(\..*)?\.toml$/ ||
	n == ".tool-versions" || n == ".node-version" || n == ".nvmrc" ||
	$0 ~ /\/\.config\/mise(\.toml|\/)/ || $0 ~ /\/\.?mise\// { print }
') || {
	echo "リポジトリのファイルを一覧できない" >&2
	exit 1
}
[ -z "$others" ] || err "mise.toml・mise.lock・.node-version のほかに mise が読むファイルがある:
$others"

# mise.toml は [tools] と [settings] だけにし、[tools] は 名前 = "版" の 1 行で書く。[settings] は今使うものだけを認める。
# 節の前のキーは env.x = ... のように別の節を書けるので置かせない
toml_bad=$(awk '
	/^[ \t]*(#|$)/ { next }
	/^[ \t]*\[/ {
		if ($0 == "[tools]" || $0 == "[settings]") { sec = $0; next }
		print "mise.toml に [tools]・[settings] 以外の節がある: " $0; sec = "bad"; next
	}
	sec == "" { print "mise.toml の節の前にキーがある: " $0; next }
	sec == "[tools]" && $0 !~ /^[a-z0-9-]+ = "[0-9.]+"$/ { print "mise.toml の [tools] は 名前 = \"版\" の形で書く: " $0; next }
	sec == "[tools]" && $1 == "node" { print "mise.toml に node を書かない（.node-version から読む）"; next }
	sec == "[settings]" && $1 != "idiomatic_version_file_enable_tools" && $1 != "lockfile" && $1 != "locked" {
		print "mise.toml の [settings] に決めたもののほかの設定がある（照合を緩める設定もあるので、足すならこの検査も直す）: " $0; next
	}
	sec == "[settings]" && $0 !~ /^[a-z_]+ = [^{]/ { print "mise.toml の [settings] は 名前 = 値 の形で書く: " $0 }
' mise.toml) || {
	echo "mise.toml を読めない" >&2
	exit 1
}
[ -z "$toml_bad" ] || err "$toml_bad"

mise_tools() {
	awk '/^\[/ { sec = $0; next } sec == "[tools]" && /^[a-z0-9-]+ = "/ { print $1 }' mise.toml
}

mise_tool() {
	one "mise.toml の $1" awk -v t="$1" '
		/^\[/ { sec = $0; next }
		sec == "[tools]" && $1 == t && $2 == "=" { v = $3; gsub(/"/, "", v); print v }
	' mise.toml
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
tools=$(mise_tools)
[ -n "$tools" ] || err "mise.toml の [tools] に道具が無い"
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
wfs=$(
	find .github/workflows -type f \( -name '*.yml' -o -name '*.yaml' \)
	[ ! -d .github/actions ] || find .github/actions -type f \( -name action.yml -o -name action.yaml \)
) || {
	echo ".github の workflow を一覧できない" >&2
	exit 1
}
[ -n "$wfs" ] || {
	echo ".github/workflows に workflow が無い" >&2
	exit 1
}

# 版と sha256 は step の env に 1 行ずつ書き、ダウンロードと sha256sum の行はその変数を使う形だけを読む。
# def <名前> <値> <場所>・gover <値> <場所>・読めない行の bad <場所> <理由> を出す
oldifs=$IFS
IFS='
'
set -f
# shellcheck disable=SC2086 # 改行区切りのファイルの一覧を引数に分ける
scan=$(awk '
	/^[ \t]*#/ { next }
	{ at = FILENAME ":" FNR; l = $0 }
	l ~ /(TINYGO|GOLANGCI_LINT)_/ {
		if (l ~ /^[ \t]+(TINYGO|GOLANGCI_LINT)_(VERSION|SHA256): ("[0-9a-f.]+"|[0-9a-f.]+)[ \t]*$/) {
			k = l; sub(/^[ \t]+/, "", k); v = k; sub(/:.*/, "", k); sub(/^[^:]*: /, "", v)
			gsub(/[" \t]/, "", v); print "def " k " " v " " at; defs[FILENAME, k] = 1
		} else {
			t = l; gsub(/\$\{(TINYGO|GOLANGCI_LINT)_(VERSION|SHA256)\}/, "", t)
			if (t ~ /(TINYGO|GOLANGCI_LINT)_/) print "bad " at " 読めない書き方（env に 名前: 値 の 1 行で書く）"
		}
	}
	l ~ /go-version/ {
		t = l; gsub(/go-version-file/, "", t)
		if (t ~ /go-version/) {
			if (l ~ /^[ \t]+go-version: ("[0-9.x]+"|[0-9.x]+)[ \t]*$/) {
				v = l; sub(/^[^:]*: /, "", v); gsub(/[" \t]/, "", v); print "gover " v " " at
			} else print "bad " at " go-version が読めない書き方（with に go-version: 値 の 1 行で書く）"
		}
	}
	l ~ /tinygo-org\/tinygo\/releases/ {
		dl[FILENAME, "TINYGO"] = 1
		if (l !~ /\$\{TINYGO_VERSION\}/) print "bad " at " TinyGo のダウンロードは ${TINYGO_VERSION} を使う"
	}
	l ~ /golangci\/golangci-lint\/releases/ {
		dl[FILENAME, "GOLANGCI_LINT"] = 1
		if (l !~ /\$\{GOLANGCI_LINT_VERSION\}/) print "bad " at " golangci-lint のダウンロードは ${GOLANGCI_LINT_VERSION} を使う"
	}
	l ~ /sha256sum/ && l ~ /tinygo/ && l !~ /\$\{TINYGO_SHA256\}/ { print "bad " at " TinyGo の sha256sum は ${TINYGO_SHA256} を使う" }
	l ~ /sha256sum/ && l ~ /golangci/ && l !~ /\$\{GOLANGCI_LINT_SHA256\}/ { print "bad " at " golangci-lint の sha256sum は ${GOLANGCI_LINT_SHA256} を使う" }
	END {
		for (fk in dl) {
			split(fk, p, SUBSEP)
			if (!((p[1], p[2] "_VERSION") in defs) || !((p[1], p[2] "_SHA256") in defs))
				print "bad " p[1] " " p[2] "_VERSION と " p[2] "_SHA256 を env に書かずにダウンロードしている"
		}
	}
' $wfs) || {
	echo ".github の workflow を読めない" >&2
	exit 1
}
IFS=$oldifs
set +f

bad=$(printf '%s\n' "$scan" | sed -n 's/^bad //p')
[ -z "$bad" ] || err "$bad"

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

# Go は「1.27」のように系列で固定し、TinyGo の job の go-version（1.27.x）と比べる。
# go-version-file で go.mod から取る job は、go.mod の最小の版で確かめるので比べない
go=$(mise_tool go)
printf '%s\n' "$go" | grep -Eqx '[0-9]+\.[0-9]+' || err "mise.toml の go は 1.27 のように系列で書く: $go"
gvs=$(printf '%s\n' "$scan" | awk '$1 == "gover" { print $2 }')
for w in $gvs; do
	[ "$w" = "$go.x" ] || err "workflow の go-version が $w で mise.toml の go $go と違う"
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
