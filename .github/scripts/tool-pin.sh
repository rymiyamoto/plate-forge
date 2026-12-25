#!/bin/sh
# shellcheck disable=SC2015 # A && B || C の C は止めるだけなので、B のあとに走っても同じ
# CI と手元で道具の版の出どころを mise.toml・mise.lock の 1 つにするため、CI はここから版と sha256 を読む。
#   tool-pin.sh series <道具>      mise.toml の版（node は .node-version）
#   tool-pin.sh <platform> <道具>  mise.lock のその platform の「版 sha256 URL」
# mise.lock は手で書き換えられるので、backend・URL の形（決まったホストとパス）・sha256 の形・版が mise.toml の
# 系列に入るかを確かめてから返す。道具を足すときは下の case に足す。リポジトリの最上位で動かす
set -eu
# macOS の awk と tr は UTF-8 の環境だと、UTF-8 として読めないバイトを自分の文で理由に出して落ちるので固定する
export LC_ALL=C

# 理由には外から来る値が入る。改行や CR のまま出すと、CI のログの行頭にワークフローコマンド（::warning:: など）を
# 置けるので、空白にして 1 行で出す。echo は dash などで文字どおりの \n も改行に変えるので使わない
fail() {
	printf '%s\n' "$(printf '%s' "$1" | tr '\r\n' '  ')" >&2
	exit 1
}

[ $# -eq 2 ] || fail "使い方: tool-pin.sh series|<platform> <道具>"
mode=$1
tool=$2

nl='
'
cr=$(printf '\r')
case "$tool" in
node) series=$(sed -n '1{s/\r$//;p;}' .node-version) ;;
# 正規表現として読めない名前は awk が自分の文で理由に出し、fail を通らないので、改行と CR を含むものは awk に渡さない。
# -v は文字どおりの \n を改行に変えるので、環境変数で渡す
*"$nl"* | *"$cr"*) series= ;;
*)
	# $( ) は末尾の空行を落とすので、2 つ目が空の版でも 2 つあると分かるよう個数の行を足す
	series=$(tool="$tool" awk '
		BEGIN { t = ENVIRON["tool"] }
		{ sub(/\r$/, ""); sub(/[ \t]*#.*$/, ""); sub(/^[ \t]+/, "") }
		/^\[/ { sec = $0; next }
		sec == "[tools]" && $0 ~ "^" t "[ \t]*=" { v = $0; sub(/^[^"]*"/, "", v); sub(/"$/, "", v); print v; n++ }
		END { if (n > 1) print "（" n " 個）" }
	' mise.toml)
	;;
esac
[ "$(printf '%s\n' "$series" | grep -c '')" -eq 1 ] && printf '%s\n' "$series" | grep -Eqx '[0-9]+(\.[0-9]+)*' ||
	fail "mise.toml（node は .node-version）の $tool の版を 1 つの数字の版として読めない: $series"
if [ "$mode" = series ]; then
	printf '%s\n' "$series"
	exit 0
fi

case "$mode" in
linux-x64 | linux-arm64 | macos-x64 | macos-arm64) ;;
*)
	fail "知らない platform: $mode"
	;;
esac

# [[tools.<道具>]] は 1 つだけ（版が 2 つあると、どちらを使うか決まらない）。値は "…" の中を丸ごと取り出し、
# 形はあとで確かめる（空白や引用符を含む値を前だけ読んで通さない）
lock=$(awk -v t="$tool" -v p="$mode" '
	{ sub(/\r$/, "") }
	/^\[/ { sec = $0; if (sec == "[[tools." t "]]") n++; next }
	{ k = $1; v = $0; if (!sub(/^[a-z_]+[ \t]*=[ \t]*"/, "", v) || !sub(/"[ \t]*$/, "", v)) next }
	sec == "[[tools." t "]]" && (k == "version" || k == "backend") { print k "\t" v }
	sec == "[tools." t ".\"platforms." p "\"]" && (k == "url" || k == "checksum") { print k "\t" v }
	END { if (n != 1) print "entries\t" n }
' mise.lock)
field() {
	printf '%s\n' "$lock" | awk -F '\t' -v k="$1" '$1 == k { sub(/^[^\t]*\t/, ""); print; c++ } END { if (c != 1) exit 1 }' ||
		fail "mise.lock の ${tool}（${mode}）の $1 が 1 つでない"
}
! printf '%s\n' "$lock" | grep -q '^entries' || fail "mise.lock の [[tools.$tool]] が 1 つでない（mise lock で作り直す）"
version=$(field version)
backend=$(field backend)
url=$(field url)
checksum=$(field checksum)

# URL に入れる版なので、数字と . だけにする。go・node は系列で、ほかは mise.toml の版そのもので固定する
printf '%s\n' "$version" | grep -Eqx '[0-9]+(\.[0-9]+)*' ||
	fail "mise.lock の $tool の version が数字の版でない: $version"
case "$tool:$version" in
go:"$series".* | node:"$series".* | *:"$series") ;;
*)
	fail "mise.lock の $tool $version が mise.toml の $series と合わない（mise lock を流す）"
	;;
esac
sha=${checksum#sha256:}
printf '%s\n' "$checksum" | grep -Eqx 'sha256:[0-9a-f]{64}' ||
	fail "mise.lock の ${tool}（${mode}）の checksum が sha256:<64 桁> でない: $checksum"

case "$tool" in
go) want_backend=core:go prefix="https://dl.google.com/go/go$version." ;;
node) want_backend=core:node prefix="https://nodejs.org/dist/v$version/node-v$version-" ;;
tinygo) want_backend=aqua:tinygo-org/tinygo prefix="https://github.com/tinygo-org/tinygo/releases/download/v$version/tinygo$version." ;;
golangci-lint) want_backend=aqua:golangci/golangci-lint prefix="https://github.com/golangci/golangci-lint/releases/download/v$version/golangci-lint-$version-" ;;
lefthook) want_backend=aqua:evilmartians/lefthook prefix="https://github.com/evilmartians/lefthook/releases/download/v$version/lefthook_${version}_" ;;
actionlint) want_backend=aqua:rhysd/actionlint prefix="https://github.com/rhysd/actionlint/releases/download/v$version/actionlint_${version}_" ;;
shellcheck) want_backend=aqua:koalaman/shellcheck prefix="https://github.com/koalaman/shellcheck/releases/download/v$version/shellcheck-v$version." ;;
shfmt) want_backend=aqua:mvdan/sh prefix="https://github.com/mvdan/sh/releases/download/v$version/shfmt_v${version}_" ;;
zizmor) want_backend=aqua:zizmorcore/zizmor prefix="https://github.com/zizmorcore/zizmor/releases/download/v$version/zizmor-" ;;
scorecard) want_backend=aqua:ossf/scorecard prefix="https://github.com/ossf/scorecard/releases/download/v$version/scorecard_${version}_" ;;
lychee) want_backend=aqua:lycheeverse/lychee prefix="https://github.com/lycheeverse/lychee/releases/download/lychee-v$version/lychee-" ;;
*)
	fail "知らない道具: ${tool}（tool-pin.sh に backend と URL の形を足す）"
	;;
esac
[ "$backend" = "$want_backend" ] || fail "mise.lock の $tool の backend が $want_backend でない: $backend"
# 前を決まった形と比べ、残りはファイル名に使う文字だけにする。URL 全体にも、別の場所を指せる
# ..・%（%2e など）・スキームの後の //・空白が無いことを確かめる
rest=${url#"$prefix"}
ok=
case "$url" in
*..* | *%* | https://*//* | *[[:space:]]*) ;;
*) [ "$rest" = "$url" ] || ! printf '%s\n' "$rest" | grep -Eqx '[A-Za-z0-9_][A-Za-z0-9._-]*' || ok=1 ;;
esac
[ -n "$ok" ] || fail "mise.lock の ${tool}（${mode}）の URL が決まった形でない: $url"

printf '%s %s %s\n' "$version" "$sha" "$url"
