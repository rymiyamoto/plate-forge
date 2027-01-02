#!/bin/sh
# CI で mise 本体を入れ、渡したツールを mise.lock のバージョンと sha256 のとおりに入れて PATH に通す。
# job に要るツールだけを渡す（引数なしの mise install は mise.toml のすべてを入れる）。
# linux-x64 専用で、リポジトリの最上位で実行する
#   mise-install.sh <ツール>...
set -eu

# Renovate がこの 2 行をまとめて上げる（renovate.json の customManagers）。sha256 は linux-x64.tar.gz のもの
version=v2026.12.14
sha256=96d3df4db1da424866732d9b0c1b7341b9ecc7b8e683268b301369e7bd8321a3

[ $# -gt 0 ] || {
	echo "使い方: mise-install.sh <ツール>..." >&2
	exit 2
}

archive=$RUNNER_TEMP/mise.tar.gz
curl -fsSL --retry 3 -o "$archive" \
	"https://github.com/jdx/mise/releases/download/$version/mise-$version-linux-x64.tar.gz"
echo "$sha256  $archive" | sha256sum -c -
tar -xzf "$archive" -C "$RUNNER_TEMP"
mise=$RUNNER_TEMP/mise/bin/mise

# mise は install でも、.tool-versions や mise.<env>.toml などの設定に書かれたコマンドを実行する。リポジトリのほかの
# 設定が読まれないよう、mise.toml と mise.lock だけをコピーした場所で動かす（mise は親も探すが、checkout の先は
# RUNNER_TEMP の親ではない）。
# コピーした mise.toml の [env]・[hooks] は環境変数で止める。[tools] の postinstall と [vars] の exec() は止められず、
# check-mise-versions の検査だけが頼り
config=$(mktemp -d "$RUNNER_TEMP/mise-config.XXXXXX")
cp mise.toml mise.lock "$config"
cd "$config"
export MISE_NO_ENV=1 MISE_NO_HOOKS=1
"$mise" install "$@"
# shims は呼ぶたびに mise が動いて設定を読み直すので、実体のディレクトリを通す
for tool in "$@"; do
	# bin-paths は入っていないツールを黙って飛ばして 0 で終わる。そのままだと runner に元からある go や node で進む
	paths=$("$mise" bin-paths "$tool")
	[ -n "$paths" ] || {
		echo "$tool の PATH を mise から取れない" >&2
		exit 1
	}
	printf '%s\n' "$paths" >>"$GITHUB_PATH"
done
# go.mod の go 行が新しくても、go に mise.lock と違うバージョンを取りに行かせない
cat >>"$GITHUB_ENV" <<'ENV'
GOTOOLCHAIN=local
ENV
