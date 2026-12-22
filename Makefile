# PATH 上のコマンド名か絶対パスで渡す（道具は packages/core などに移ってから流すので相対パスは不可）。
# Go の検査と WASM のターゲット（clean も）は、道具を動かすのに PATH の go と tools/ の依存の取得（初回）も要る
GO ?= go
GO_TEST_FLAGS ?=
GOLANGCI_LINT ?= golangci-lint
# 版ごとに検査の結果が変わるので、手元の版をここで止める。mise.toml の golangci-lint（CI も同じ版を入れる）は
# この系列に入れる（CI も make golangci を通るので、ずれると CI が落ちる）
override GOLANGCI_LINT_MINOR := 2.16
TINYGO ?= tinygo
NODE ?= node
NPM ?= npm
JQ ?= jq
# 消す場所を決めるので、WASM_DIR_BIN か WASM_DIR_WEB を引数でだけ受ける
override WASM_DIR_BIN := bin/wasm
override WASM_DIR_WEB := apps/web/public/wasm
WASM_DIR ?= bin/wasm
# 引数の値はレシピの環境へ書き出すときに展開されるので書き出さない
unexport WASM_DIR
# 値は展開せずに文字列で比べ、レシピは許可した定数の WASM_OUT だけを使う
override WASM_OUT :=
ifeq ($(value WASM_DIR),$(WASM_DIR_BIN))
override WASM_OUT := $(WASM_DIR_BIN)
else ifeq ($(value WASM_DIR),$(WASM_DIR_WEB))
override WASM_OUT := $(WASM_DIR_WEB)
endif
# $ を含む値は展開すると別のコマンドが走りうるので、展開する前に止める
ifneq ($(findstring $$,$(value GO)$(value GO_TEST_FLAGS)$(value GOLANGCI_LINT)$(value TINYGO)$(value NODE)$(value NPM)$(value JQ)$(value MUTATION_BASE)$(value MUTATION_ALLOW_IGNORE)),)
$(error GO・GO_TEST_FLAGS・GOLANGCI_LINT・TINYGO・NODE・NPM・JQ・MUTATION_BASE・MUTATION_ALLOW_IGNORE に $$ は使えない)
endif
# 差分版で比べるコミット。値をレシピに展開せず、環境変数としてシェルに渡す
export MUTATION_BASE
# 外から渡ると web-mutation が全体でなくその一覧だけを流すので、web-mutation-diff の中でだけ置く
unexport STRYKER_MUTATE

override GOMU := github.com/sivchari/gomu/cmd/gomu@v0.3.0
override MUTATION_THRESHOLD := 85
# --ci-mode を付けないと --threshold を見ずに 0 で終わる。console の出力は数だけなので、
# 生き残った変異の場所が載る text のレポート（mutation-report.txt）も書かせる。
# gomu は一時ディレクトリに入れてから流す（gomu_get で $$tmp と $$gomu を決める）。
# 取ってくる gomu を sum.golang.org の記録と照らすよう、入れるときだけ照合を外せる設定を
# 環境変数でも go env のファイル（GOENV）でも効かせない。流すときは手元の環境のままにして、
# gomu が中で流す go test を test_core と同じ環境にする。
# gomu（gomu_overlay_*）と go（go-build*）は TMPDIR に作業場所を作り、止められると残すので、
# go と gomu を流すときは TMPDIR を $$tmp/t にして、trap でまとめて消す
override gomu_get = tmp="$$(mktemp -d)" && [ -d "$$tmp" ] && trap 'rm -rf "$$tmp"' EXIT && trap 'exit 1' HUP INT TERM && \
	mkdir "$$tmp/t" && \
	GOENV=off GOSUMDB=sum.golang.org GONOSUMDB= GOPRIVATE= GOINSECURE= GOFLAGS= GOBIN="$$tmp/bin" TMPDIR="$$tmp/t" \
	$(GO) install $(GOMU) && gomu="$$tmp/bin/gomu" && [ -x "$$gomu" ]
GOMU_RUN = TMPDIR="$$tmp/t" "$$gomu" run . --ci-mode --threshold $(MUTATION_THRESHOLD) --workers 4 --output text
# gomu の門は 1 回に流したファイルの合計の点だけを見て、ファイルごとには見ないので、
# --ci-mode で書く mutation-report.json からファイルごとの点も同じしきい値で確かめる。
# 点は killed ÷ (全体 − not viable) で、not viable を除くと 0 になるファイルは見ない。
# レポートの中身が空か files が無ければ、何も確かめられないので落とす。files が 0 件なのは、
# 型や定数だけのファイルのように変異が 1 件も作られなかったときで、確かめるものが無いので通す
override gomu_count_files = $(JQ) -n -r \
	'input | if (.files | type) != "object" then error("files が無い") else .files | length end' mutation-report.json
override gomu_low_files = $(JQ) -n -r --argjson t $(MUTATION_THRESHOLD) \
	'input | .files[] | (.totalMutants - .notViable) as $$v | \
	select($$v > 0 and .killedMutants * 100 < $$t * $$v) | "  \(.filePath): \(.killedMutants)/\($$v)"' mutation-report.json
# 引数は (1) 流すディレクトリ、(2) gomu に足すフラグ。
# 門で落ちても生き残った変異が見えるよう、レポートを出してから終了コードを返す。
# .gomu_history.json が残っていると前回から変わっていないファイルを飛ばし、
# 前のレポートが残っていると今回のものと取り違えるので、流す前に消す。
# 対象が無いと gomu はレポートを書かずに 0 で終わるので、そのときは何も確かめない
override gomu_in = (cd "$(1)" && rm -f .gomu_history.json mutation-report.txt mutation-report.json && \
	{ r=0; $(GOMU_RUN) $(2) || r=$$?; [ ! -f mutation-report.txt ] || cat mutation-report.txt; \
	if [ -f mutation-report.json ]; then \
		low= && cnt="$$($(gomu_count_files))" && \
		{ [ "$$cnt" != 0 ] || echo "変異が 0 件だったので、ファイルごとの点は確かめない"; } && \
		low="$$($(gomu_low_files))" || { echo "mutation-report.json からファイルごとの点を読めない" >&2; r=1; }; \
		[ -z "$$low" ] || { echo "ファイルごとの点がしきい値 $(MUTATION_THRESHOLD)% を下回る（killed/viable）:" >&2; \
			printf '%s\n' "$$low" >&2; r=1; }; \
	elif [ -f mutation-report.txt ]; then echo "mutation-report.json が無く、ファイルごとの点を確かめられない" >&2; r=1; fi; \
	exit $$r; })
# テストが落ちたままだと、gomu はどの変異も killed と数えて門を通すので、先に流して止める。
# gomu_get の後で使う（TMPDIR に $$tmp/t を使う）
override test_core = (cd ./packages/core && TMPDIR="$$tmp/t" $(GO) test ./...)
# (1) の下の (2) までの途中にシンボリックリンクがあれば止める。リンクの先に書いたり読んだりすると、
# 比べる 2 つの木が同じものを見てしまうため
override no_link_under = r="$(2)" && q="$(1)" && \
	while [ -n "$$r" ] && [ "$$r" != . ]; do q="$$q/$${r%%/*}"; \
		[ ! -L "$$q" ] || { echo "$$q がシンボリックリンクなので比べられない" >&2; exit 1; }; \
		case "$$r" in */*) r="$${r\#*/}" ;; *) r= ;; esac; done
# .gomuignore で外したファイルと、先頭に「// Code generated ... DO NOT EDIT.」がある生成コードは
# 門に掛からないので、packages/core ごと流しても外れたことは見えない。そこで HEAD の木を、HEAD の
# .gomuignore のまま gomu --dry-run にかけたものと、base の .gomuignore にして生成コードも含めて
# （--include-generated）かけたものとで比べ、HEAD 側でだけ外れるファイルがあれば落とす。
# 生成コードの印は .gomuignore を変えなくても付けられるので、差分版では毎回確かめる。
# 生成コードを足すときも、外れるファイルとして出るのでレビューで認める。
# base の時点ですでに生成コードだったファイルは、認めて入れたものなので比べない
# （base の木を、生成コードを含めた dry-run と含めない dry-run にかけ、その差を除く）。比べるのは、最上位（差分版を流す所）・packages/core（全体版を
# 流す所）・変えた .gomuignore のある packages/core の下のディレクトリ（gomu は近いほうの .gomuignore だけを
# 読み、パスも流した場所からの相対で比べるので、場所ごとに当たり方が変わる）。
# 木は一時の index から checkout-index で取り出す。git archive は .gitattributes の export-ignore で
# .gomuignore を落とせてしまい、比べる前に外れ方が変わるため。
# .gomuignore がシンボリックリンクだと両側で同じものを読むので、通常のファイルでなければ止める。
# 移したファイル（mutation_renames の対）は、base を流しても外れていたなら数えない。base は同じ場所で流すか、
# モジュールの根を移したとき（移る前の根は HEAD に無く、移った先の根 packages/core は HEAD にあり base に無い）だけ、
# 根からのパスが同じ移る前の場所で流す。
# gomu は流した場所から上へたどって最初の .gomuignore だけを読むので、ほかの場所で流した結果では判断できない。
# レビューで認めたときは環境変数 MUTATION_ALLOW_IGNORE=true で通す（CI は PR のラベルから渡す）。
# mutation-diff の中で、no_newline_names を通り、$$tmp・$$gomu・$$base・$$list と $$tmp/ren が決まってから使う
override ignore_check = ( \
	echo "HEAD で門から外れるファイル（.gomuignore・生成コード）が増えていないかを確かめる" && \
	mkdir "$$tmp/h" "$$tmp/b" && GIT_INDEX_FILE="$$tmp/index" git read-tree HEAD && \
	GIT_INDEX_FILE="$$tmp/index" git checkout-index -a -f --prefix="$$tmp/h/" && \
	GIT_INDEX_FILE="$$tmp/index" git checkout-index -a -f --prefix="$$tmp/b/" && \
	mkdir "$$tmp/g" && GIT_INDEX_FILE="$$tmp/index.base" git read-tree "$$base" && \
	GIT_INDEX_FILE="$$tmp/index.base" git checkout-index -a -f --prefix="$$tmp/g/" && \
	mkdir "$$tmp/g0" && GIT_INDEX_FILE="$$tmp/index.base" git checkout-index -a -f --prefix="$$tmp/g0/" && \
	find "$$tmp/g0" -name .gomuignore -type f -exec rm -f {} + && \
	[ -f "$$tmp/h/packages/core/go.mod" ] && [ -f "$$tmp/b/packages/core/go.mod" ] && \
	odd="$$(find "$$tmp/h" -name .gomuignore ! -type f)" && \
	{ [ -z "$$odd" ] || { echo "HEAD の .gomuignore に通常のファイルでないものがある:" >&2; printf '%s\n' "$$odd" >&2; exit 1; }; } && \
	find "$$tmp/b" -name .gomuignore -type f -exec rm -f {} + && \
	git ls-tree -r -z "$$base" > "$$tmp/ls" && \
	ign="$$(tr '\000' '\012' < "$$tmp/ls" | \
		awk '{ i = index($$0, "\t"); p = substr($$0, i + 1); if (p ~ /(^|\/)\.gomuignore$$/) print substr($$0, 1, 6) " " p }')" && \
	nl="$$(printf '\nx')" && nl="$${nl%x}" && IFS="$$nl" && set -f && \
	for e in $$ign; do \
		m="$${e%% *}"; p="$${e\#* }"; \
		case "$$m" in 100644|100755) ;; *) echo "base の $$p が通常のファイルでない（mode $$m）" >&2; exit 1 ;; esac; \
		case "$$p" in */*) d="$${p%/*}" ;; *) d=. ;; esac; \
		$(call no_link_under,$$tmp/b,$$d); \
		[ -d "$$tmp/b/$$d" ] || continue; \
		git cat-file blob "$$base:$$p" > "$$tmp/b/$$p" || exit 1; \
	done && \
	mkdir "$$tmp/c" && : > "$$tmp/c/map" && \
	base_lists() { \
		k="$$(D="$$1" awk '{ i = index($$0, "\t"); if (substr($$0, i + 1) == ENVIRON["D"]) { print substr($$0, 1, i - 1); exit } }' "$$tmp/c/map")" || exit 1; \
		[ -z "$$k" ] || return 0; \
		k="$$(($$(wc -l < "$$tmp/c/map") + 1))"; \
		$(call no_link_under,$$tmp/g,$$1); \
		$(call no_link_under,$$tmp/g0,$$1); \
		out="$$(cd "$$tmp/g0/$$1" && TMPDIR="$$tmp/t" "$$gomu" run . --dry-run --incremental=false --include-generated)" || exit 1; \
		printf '%s\n' "$$out" | sed -n 's/ ([0-9]* mutants)$$//p' > "$$tmp/c/$$k.all" || exit 1; \
		out="$$(cd "$$tmp/g/$$1" && TMPDIR="$$tmp/t" "$$gomu" run . --dry-run --incremental=false)" || exit 1; \
		printf '%s\n' "$$out" | sed -n 's/ ([0-9]* mutants)$$//p' > "$$tmp/c/$$k.in" || exit 1; \
		printf '%s\t%s\n' "$$k" "$$1" >> "$$tmp/c/map" || exit 1; } && \
	bad= && \
	for d in . packages/core $$(printf '%s\n' "$$list" | sed -n 's/^ignoredir //p'); do \
		$(call no_link_under,$$tmp/h,$$d); \
		[ -d "$$tmp/h/$$d" ] || continue; \
		$(call no_link_under,$$tmp/g,$$d); \
		for v in h b gi gn; do \
			case "$$v" in h) w=h; gen= ;; b) w=b; gen=--include-generated ;; \
				gi) w=g; gen=--include-generated ;; *) w=g; gen= ;; esac; \
			if [ -d "$$tmp/$$w/$$d" ]; then \
				out="$$(cd "$$tmp/$$w/$$d" && TMPDIR="$$tmp/t" "$$gomu" run . --dry-run --incremental=false $$gen)" || exit 1; \
				printf '%s\n' "$$out" | sed -n 's/ ([0-9]* mutants)$$//p' | sort > "$$tmp/$$v.files" || exit 1; \
			else : > "$$tmp/$$v.files" || exit 1; fi; \
		done; \
		case "$$d" in .|packages/core) [ -s "$$tmp/b.files" ] || { echo "gomu --dry-run から $$d の対象を読めない" >&2; exit 1; } ;; esac; \
		comm -23 "$$tmp/gi.files" "$$tmp/gn.files" > "$$tmp/gen.files" || exit 1; \
		gone="$$(comm -13 "$$tmp/h.files" "$$tmp/b.files" | comm -23 - "$$tmp/gen.files")"; \
		kept=; \
		for x in $$gone; do \
			case "$$d" in .) t="$$x" ;; *) t="$$d/$$x" ;; esac; \
			o="$$(T="$$t" awk 'NR % 2 == 1 { o = $$0 } NR % 2 == 0 && $$0 == ENVIRON["T"] { print o; exit }' "$$tmp/ren")" || exit 1; \
			db=; case "$$o" in "$$x") db=. ;; */"$$x") db="$${o%/"$$x"}" ;; esac; \
			case "$$d" in .) mh=.; u= ;; packages/core) mh="$$d"; u= ;; packages/core/*) mh=packages/core; u="$${d\#packages/core/}" ;; *) db= ;; esac; \
			mb="$$db"; \
			[ -z "$$db" ] || [ -z "$$u" ] || case "$$db" in "$$u") mb=. ;; */"$$u") mb="$${db%/"$$u"}" ;; *) db= ;; esac; \
			[ -z "$$db" ] || { [ -f "$$tmp/g/$$mb/go.mod" ] && [ ! -L "$$tmp/g/$$mb/go.mod" ] && \
				[ ! -e "$$tmp/h/$$mb/go.mod" ] && [ ! -L "$$tmp/h/$$mb/go.mod" ] && \
				[ -f "$$tmp/h/$$mh/go.mod" ] && [ ! -L "$$tmp/h/$$mh/go.mod" ] && \
				[ ! -e "$$tmp/g/$$mh/go.mod" ] && [ ! -L "$$tmp/g/$$mh/go.mod" ]; } || db=; \
			case "$$d" in .) rel="$$o" ;; *) case "$$o" in "$$d"/*) rel="$${o\#"$$d"/}" ;; *) rel= ;; esac ;; esac; \
			ok=; \
			for pr in "$$db$$nl$$x" "$$d$$nl$$rel"; do \
				pd="$${pr%%"$$nl"*}"; pf="$${pr\#*"$$nl"}"; \
				[ -n "$$o" ] && [ -n "$$pd" ] && [ -n "$$pf" ] || continue; \
				base_lists "$$pd"; \
				grep -Fxq -- "$$pf" "$$tmp/c/$$k.all" && ! grep -Fxq -- "$$pf" "$$tmp/c/$$k.in" && ok=1 && break; \
			done; \
			[ -z "$$ok" ] || { echo "$$t は base の $$o から移ったもので、base でも外れていたので数えない"; continue; }; \
			kept="$$kept$$x$$nl"; \
		done; \
		gone="$${kept%"$$nl"}"; \
		[ -z "$$gone" ] || { echo "HEAD で、$$d で流すときに門から外れるファイル（.gomuignore か生成コードの印）が増えた（外すならレビューで認めてから）:" >&2; \
			printf '%s\n' "$$gone" >&2; bad=1; }; \
	done && { [ -z "$$bad" ] || { [ "$${MUTATION_ALLOW_IGNORE:-}" = true ] && \
		echo "MUTATION_ALLOW_IGNORE=true なので、レビューで認めたものとして続ける" >&2; }; } )

# base から HEAD への移動（中身の 9 割以上が同じもの）を、$$tmp/ren に移動元・移動先の 2 行ずつで書く。
# git の既定（5 割）より上げるのは、名前が同じだけの別のファイルを移したものと取り違えないため
# （import の書き換えで 9 割を切ると対にならず、安全側に落ちる）。
# 名前を 1 行に 1 つで書くので、no_newline_names の後で使う
override mutation_renames = { { git diff -z --raw --no-abbrev -M90% --diff-filter=R "$$base" HEAD > "$$tmp/ren.z" && \
	tr '\000' '\012' < "$$tmp/ren.z" | awk 'NR % 3 == 1 { if (NF != 5 || $$1 !~ /^:/ || $$5 !~ /^R[0-9]+$$/) exit 1; next } \
		{ print } END { if (NR % 3) exit 1 }' > "$$tmp/ren"; } || \
	{ echo "MUTATION_BASE から HEAD への移動を読めない" >&2; exit 1; }; }

# 移動の対・base の .gomuignore の一覧・gomu --dry-run の出力は 1 行に 1 つの名前として読むので、
# base か HEAD の木に改行を含む名前があると別のファイルと取り違える。そうなる前に止める。
# BSD tr は UTF-8 のロケールで正しくないバイト列に当たると途中で止まるので、C ロケールで読む
override no_newline_names = { for c in "$$base" HEAD; do \
	git ls-tree -r -z --name-only "$$c" > "$$tmp/names" || { echo "$$c の木のファイル名を読めない" >&2; exit 1; }; \
	LC_ALL=C tr -cd '\012' < "$$tmp/names" > "$$tmp/names.nl" || exit 1; \
	[ ! -s "$$tmp/names.nl" ] || { echo "$$c の木に改行を含むファイル名があり、移動や門から外れたファイルを名前で突き合わせられない" >&2; exit 1; }; \
	done; }

# 守りの補助は引数や make -e で差し替えられないよう override にする
ifneq ($(strip $(MAKEFILE_LIST)),Makefile)
$(error リポジトリの最上位で make か make -C <repo> として実行する（別の Makefile を先に読ませない）)
endif
override IN_ROOT = { [ -f Makefile ] && [ ! -L Makefile ] && [ -f packages/core/go.mod ] && [ -f tools/go.mod ]; } || \
	{ echo "リポジトリの最上位で実行する（make -C <repo>）: $$(pwd)" >&2; exit 1; }
# 空のままだと "cd packages/core && test ./..." がシェル組み込みの test になり、黙って成功する
override require = $(if $(strip $($(1))),,$(error $(1) が空))
override have = command -v $(1) >/dev/null || { echo "$(1) が見つからない" >&2; exit 1; }
override require_wasm_dir = \
	$(if $(filter environment%,$(origin WASM_DIR)),$(error WASM_DIR は make の引数で渡す（make wasm WASM_DIR=...）)) \
	$(if $(WASM_OUT),,$(error WASM_DIR は $(WASM_DIR_BIN) か $(WASM_DIR_WEB)))
override no_link = p= && for c in $(subst /, ,$(1)); do p="$${p:+$$p/}$$c"; \
	[ ! -L "$$p" ] || { echo "$$p がシンボリックリンク" >&2; exit 1; }; done

# make 3.81 は -e を付けられないので、書き込む処理は守りの検査と && でつなぐ
override SHELL := /bin/sh
override .SHELLFLAGS := -c
unexport CDPATH
# smoke は成果物を読むので、-j でも書いた順に動かす
.NOTPARALLEL:

.PHONY: lint fmt vet golangci go-build test wasm wasm-std smoke smoke-std clean \
	web-install web-wasm web-dev dev web-typecheck web-lint web-fmt web-fmt-check web-test web-mutation web-mutation-diff build web-preview \
	web-e2e-install web-e2e web-clean mutation mutation-diff

lint: fmt vet golangci

# Go の検査と WASM のビルド・確かめは tools/ の Go に書いている（tools/cmd/gocheck・tools/cmd/wasmtool）。
# 道具は PATH の go で一時の場所にビルドし（初回は tools/ の依存を取ってくる）、tools/ に移ってから動かす
# （道具は tools/ の親を最上位とみなす）。最上位かはビルドの前に確かめる（別の場所の tools/ を作って動かさないため）。
# 呼ぶ行は長いので @ でエコーを抑える（make -n では見える）。
# GO はフラグで渡す（GO で道具を作ると、GO=true のようなものでは何も確かめずに通る）。
# ビルドには手元の GOFLAGS・GOOS・GOARCH（環境変数でも go env -w でも）を効かせない。GOFLAGS=-n や -exec=true では
# 道具が動かずに 0 で終わり、GOOS=js GOARCH=wasm では道具が js/wasm 向けになって動かないため。
# go は環境変数が空だと go env -w の値に戻るので、空でない値で上書きする。GOENV=off にはしない
# （GOTOOLCHAIN=local や GOPROXY・GOPRIVATE などの go env -w の設定まで消えるため）。
# GOHOSTOS・GOHOSTARCH は go 自身の OS・CPU で、GOOS・GOARCH や go env -w の値に左右されない。
# -buildvcs=false は、git が落ちる環境（所有者の違うリポジトリなど）でもビルドできるようにするため。
# go env は値ごとに 1 行出す（空の値も空行）。$(...) が末尾の空行を落とさないよう最後に . の行を足し、
# go env の出力が 3 行でないもの（値に改行がある・出力が足りない）と、GOHOSTOS・GOHOSTARCH が空のものは止める。
# 道具を置く場所は、noexec の /tmp を GOTMPDIR で避けている環境でも動かせるよう、GOTMPDIR があればその下に作る（絶対パスに限る）。
# 道具そのものは元の環境のまま動かすので、道具が起こす go などには手元の設定が元どおり効く。
# 値は単一引用符で囲んで 1 つの引数として渡す（中の ' は '\'' に置き換える）
override sq = '$(subst ','\'',$(1))'
override run_tool = $(IN_ROOT) && \
	goenv="$$(go env GOHOSTOS GOHOSTARCH GOTMPDIR && echo .)" && \
	lines="$$(printf '%s\n' "$$goenv" | sed -n '$$=')" && \
	{ [ "$$lines" = 4 ] || { echo "go env GOHOSTOS GOHOSTARCH GOTMPDIR の出力が 3 行でない（$$((lines - 1)) 行。値に改行がある・出力が足りないなど）" >&2; exit 1; }; } && \
	hostos="$$(printf '%s\n' "$$goenv" | sed -n 1p)" && hostarch="$$(printf '%s\n' "$$goenv" | sed -n 2p)" && \
	gotmp="$$(printf '%s\n' "$$goenv" | sed -n 3p)" && \
	{ [ -n "$$hostos" ] || { echo "go env GOHOSTOS が空" >&2; exit 1; }; } && \
	{ [ -n "$$hostarch" ] || { echo "go env GOHOSTARCH が空" >&2; exit 1; }; } && \
	{ case "$$gotmp" in ""|/*) ;; *) echo "GOTMPDIR は絶対パスで渡す（相対だと mktemp は最上位から、go は tools/ から読んで食い違う）: $$gotmp" >&2; exit 1;; esac; } && \
	if [ -n "$$gotmp" ]; then tmp="$$(mktemp -d "$$gotmp/plate-forge-tool.XXXXXX")"; else tmp="$$(mktemp -d)"; fi && \
	[ -d "$$tmp" ] && trap 'rm -rf "$$tmp"' EXIT && trap 'exit 1' HUP INT TERM && \
	GOFLAGS=-buildvcs=false GOOS="$$hostos" GOARCH="$$hostarch" go -C tools build -o "$$tmp/$(1)" ./cmd/$(1) && \
	cd tools && "$$tmp/$(1)"
override GOCHECK = $(call run_tool,gocheck)
override WASM_TOOL = $(call run_tool,wasmtool)

fmt:
	$(call require,GO)
	@$(GOCHECK) fmt -go $(call sq,$(GO))

vet:
	$(call require,GO)
	@$(GOCHECK) vet -go $(call sq,$(GO))

golangci:
	$(call require,GO)
	$(call require,GOLANGCI_LINT)
	@$(GOCHECK) golangci -go $(call sq,$(GO)) -golangci-lint $(call sq,$(GOLANGCI_LINT)) -golangci-minor $(GOLANGCI_LINT_MINOR)

go-build:
	$(call require,GO)
	@$(GOCHECK) build -go $(call sq,$(GO))

# GO_TEST_FLAGS は引用符で囲まずにシェルに分けさせ（中の引用符も解く）、-- の後ろに引数として渡す
test:
	$(call require,GO)
	@$(GOCHECK) test -go $(call sq,$(GO)) -- $(GO_TEST_FLAGS)

mutation:
	$(call require,GO)
	$(call require,JQ)
	$(IN_ROOT)
	$(call have,$(GO))
	$(call have,$(JQ))
	$(gomu_get) && \
	$(test_core) && \
	$(call gomu_in,./packages/core,--incremental=false)

# MUTATION_BASE からの差分にある Go のファイル（_test.go を除く）を流す。
# gomu は渡した場所の直下に .git が無いと黙ってすべてを流し、git diff のパスを
# その場所からの相対で読むので、packages/core でなくリポジトリの最上位で動かす。
# gomu は _test.go と testdata の変更を見ず、テストを弱めただけの差分が通ってしまうので、
# それらを変えたパッケージはディレクトリごと流す。外れるファイルが増えていないかは毎回 ignore_check で
# 確かめ、.gomuignore を変えたときは、外すのをやめたファイルも門に掛かるよう packages/core ごと流す。
# gomu はディレクトリを下の階層まで流すので、差分の Go ファイルがどれもディレクトリごと流す所にあるなら、差分だけを流す回は省く。
# 差分の一覧は、どの文字を含むファイル名も落とさないよう NUL 区切りで読み、改行は ? に
# 置き換える（Go のパッケージのディレクトリ名に改行や ? は使えないので、見分けには障らない）。
# git が成功したことは、最後に足した「/」だけの行（git のパスには無い形）で確かめる。
# gomu の中の git が ASCII 以外のファイル名を引用符で囲むと、gomu が Go のファイルと見なさずに
# 黙って飛ばすので core.quotePath を切る。手元の GIT_CONFIG_COUNT の設定は残して後ろに足す
mutation-diff:
	$(call require,GO)
	$(call require,JQ)
	$(call require,MUTATION_BASE)
	$(IN_ROOT)
	$(call have,$(GO))
	$(call have,$(JQ))
	n="$${GIT_CONFIG_COUNT:-0}" && \
	case "$$n" in *[!0-9]*|0?*) echo "GIT_CONFIG_COUNT が 0 以上の整数でない: $$n" >&2; exit 1;; esac && \
	export "GIT_CONFIG_KEY_$$n=core.quotePath" "GIT_CONFIG_VALUE_$$n=false" "GIT_CONFIG_COUNT=$$((n + 1))" && \
	{ [ -e .git ] || { echo ".git が無いと gomu が差分でなくすべてを流す" >&2; exit 1; }; } && \
	{ base="$$(git rev-parse --verify --quiet --end-of-options "$${MUTATION_BASE}^{commit}")" && [ -n "$$base" ] || \
		{ echo "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: $${MUTATION_BASE}" >&2; exit 1; }; } && \
	{ list="$$( { git diff -z --no-renames --name-only "$$base" HEAD && printf '\000/'; } | tr '\012\000' '?\012' | \
		awk '$$0 == "/" { ok = 1; next } \
			/(^|\/)\.gomuignore$$/ { dir["packages/core"] = 1; \
				if ($$0 ~ /^packages\/core\//) { d = $$0; sub(/\/[^\/]*$$/, "", d); idir[d] = 1 } next } \
			/^packages\/core\// && (i = index($$0, "/testdata/")) { dir[substr($$0, 1, i - 1)] = 1; next } \
			/\/testdata\// { next } \
			/^packages\/core\/.*_test\.go$$/ { d = $$0; sub(/\/[^\/]*$$/, "", d); dir[d] = 1; next } \
			/\.go$$/ && !/_test\.go$$/ { src[$$0] = 1; nsrc++ } \
			END { if (!ok) exit 1; \
				for (d in idir) print "ignoredir " d; \
				for (d in dir) { top = 1; for (e in dir) if (e != d && index(d, e "/") == 1) top = 0; if (top) print "dir " d } \
				for (s in src) { hit = 0; for (d in dir) if (index(s, d "/") == 1) hit = 1; if (!hit) { print "diff"; exit 0 } } \
				if (nsrc) print "covered" }')" || \
		{ echo "MUTATION_BASE からの差分のファイルを読めない" >&2; exit 1; }; } && \
	$(gomu_get) && \
	$(test_core) && \
	$(no_newline_names) && \
	$(mutation_renames) && \
	$(ignore_check) && \
	{ rc=0; ran=; \
		dirs="$$(printf '%s\n' "$$list" | sed -n 's/^dir //p' | sort)"; \
		if printf '%s\n' "$$list" | grep -qx diff; then \
			$(call gomu_in,.,--base-sha "$$base") || rc=$$?; \
			[ ! -f mutation-report.txt ] || ran=1; \
		elif printf '%s\n' "$$list" | grep -qx covered; then \
			echo "差分の Go ファイルはどれもディレクトリごと流すので、差分だけを流す回は省く"; \
		fi; \
		nl="$$(printf '\nx')"; nl="$${nl%x}"; oldifs="$$IFS"; IFS="$$nl"; set -f; \
		for d in $$dirs; do \
			[ -d "$$d" ] || continue; \
			echo "テストか testdata か .gomuignore を変えたので、$$d をディレクトリごと流す"; \
			$(call gomu_in,$$d,--incremental=false) || rc=$$?; \
			[ ! -f "$$d/mutation-report.txt" ] || ran=1; \
		done; \
		IFS="$$oldifs"; set +f; \
		[ -n "$$ran" ] || [ "$$rc" -ne 0 ] || echo "差分に変異の対象の Go ファイルがないので流さない"; \
		exit $$rc; }

wasm:
	$(call require,TINYGO)
	$(require_wasm_dir)
	@$(WASM_TOOL) build -dir $(call sq,$(WASM_OUT)) -tinygo $(call sq,$(TINYGO))

wasm-std:
	$(call require,GO)
	@$(WASM_TOOL) build-std -go $(call sq,$(GO))

# smoke・smoke-std はビルドしない（make wasm smoke のように並べる）
smoke:
	$(call require,NODE)
	$(require_wasm_dir)
	@$(WASM_TOOL) smoke -dir $(call sq,$(WASM_OUT)) -node $(call sq,$(NODE))

smoke-std:
	$(call require,NODE)
	@$(WASM_TOOL) smoke-std -node $(call sq,$(NODE))

clean:
	$(require_wasm_dir)
	@$(WASM_TOOL) clean -dir $(call sq,$(WASM_OUT))

# npm ci はリンク先を消し、Vite は中にキャッシュを書くので、リンクなら止める
override need_installed = $(call no_link,apps/web/node_modules) && \
	{ [ -d apps/web/node_modules ] || { echo "apps/web/node_modules がない。先に make web-install を実行する" >&2; exit 1; }; }

web-install:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(call no_link,apps/web/node_modules) && \
	$(NPM) ci --prefix ./apps/web

# 引数の WASM_DIR より、ここで渡す値が勝つ
web-wasm:
	$(IN_ROOT) && \
	$(MAKE) wasm WASM_DIR=$(WASM_DIR_WEB)

web-dev: web-wasm
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run dev --prefix ./apps/web

# 依存が無いか、入れた後に package-lock.json が変わっていれば、dev-install.ts が 3 で終わるので
# make web-install で入れ直す。make はシェルから起こす（Node を挟むと jobserver が切れる）
dev:
	$(call require,NPM)
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NODE)) && \
	{ rc=0; $(NODE) apps/web/scripts/dev-install.ts || rc=$$?; \
		case "$$rc" in 0) ;; 3) $(MAKE) web-install ;; *) exit "$$rc" ;; esac; } && \
	$(MAKE) web-dev

# vize が結果を左右する環境変数として挙げるもの（node_modules/vize/dist/cli.mjs の TURBO_HASHED_ENV）は引き継がない。
# 型の検査器の差し替え（CORSA・TSGO・TSRS の _PATH・_EXECUTABLE）、型の解決先や進め方（VIZE_CHECKERS など、NODE_PATH）、
# ネイティブの読み込み（NAPI_RS_*、VIZE_ALLOW_NATIVE_VERSION_MISMATCH）を変え、型の誤りがあっても通りうる
unexport CORSA_PATH CORSA_EXECUTABLE TSGO_PATH TSGO_EXECUTABLE TSRS_PATH TSRS_EXECUTABLE \
	VIZE_CHECKERS VIZE_CHECK_SHARE_DECLARATIONS VIZE_RUNTIME_NODE_MODULES \
	VIZE_VUE_PACKAGE VIZE_VUE_NAMESPACE_PACKAGE VIZE_VUE_RUNTIME_DOM_PACKAGE VIZE_VITE_PACKAGE NODE_PATH \
	NAPI_RS_FORCE_WASI NAPI_RS_NATIVE_LIBRARY_PATH VIZE_ALLOW_NATIVE_VERSION_MISMATCH
web-typecheck:
	$(call require,NPM)
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(call have,$(NODE)) && \
	$(NODE) apps/web/scripts/check-tsconfig.ts apps/web && \
	$(NPM) run typecheck --prefix ./apps/web

web-lint:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run lint --prefix ./apps/web

web-fmt:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run fmt --prefix ./apps/web

web-fmt-check:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run fmt:check --prefix ./apps/web

web-test:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run test --prefix ./apps/web

# 流し方（前のレポートを消す・ファイルごとの点を確かめる）は apps/web/scripts/web-mutation.ts にある
web-mutation:
	$(call require,NPM)
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(call have,$(NODE)) && \
	$(need_installed) && \
	$(NODE) apps/web/scripts/web-mutation.ts all $(NPM)

# MUTATION_BASE と HEAD の分かれ目からのコミット済みの差分にある apps/web/src の .ts・.vue を流す。
# ファイルの選び方と、web 全体を流す条件は apps/web/scripts/web-mutation.ts にある
web-mutation-diff:
	$(call require,NPM)
	$(call require,NODE)
	$(call require,MUTATION_BASE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(call have,$(NODE)) && \
	$(need_installed) && \
	$(NODE) apps/web/scripts/web-mutation.ts diff $(NPM)

# 型検査は web-typecheck で別に流す
build: web-wasm
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run build --prefix ./apps/web

web-preview: build
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run preview --prefix ./apps/web

# Playwright のブラウザ（Chromium の headless shell）を手元のキャッシュに入れる。OS のライブラリは入れない
web-e2e-install:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run e2e:install --prefix ./apps/web

# Playwright が結果を左右する環境変数として読むものは引き継がない。報告の差し替え（PW_TEST_REPORTER）は
# 失敗しても終了コードを 0 にでき、ソースの変換（PW_TEST_SOURCE_TRANSFORM*）はテストの中身を、
# 接続先（PW_TEST_CONNECT_*・SELENIUM_REMOTE_URL）は試すブラウザを、PW_TEST_REUSE_CONTEXT・PWDEBUG は動かし方を、
# PLAYWRIGHT_HTML_*・PW_TEST_HTML_REPORT_OPEN・PWTEST_WATCH は報告の置き場所を変えるか、終わらずに待ち続けさせる
unexport PW_TEST_REPORTER PW_TEST_SOURCE_TRANSFORM PW_TEST_SOURCE_TRANSFORM_SCOPE \
	PW_TEST_CONNECT_WS_ENDPOINT PW_TEST_CONNECT_HEADERS PW_TEST_CONNECT_EXPOSE_NETWORK \
	PW_TEST_REUSE_CONTEXT PWDEBUG PLAYWRIGHT_HTML_REPORT PLAYWRIGHT_HTML_OUTPUT_DIR \
	PW_TEST_HTML_REPORT_OPEN PLAYWRIGHT_HTML_OPEN PLAYWRIGHT_HTML_HOST PLAYWRIGHT_HTML_PORT \
	PWTEST_WATCH SELENIUM_REMOTE_URL
# 本物の WASM を含む配信用のビルドを作り直してから試す（古いビルドを試さない）。
# プレビューのサーバーも同じ npm で立てるよう、E2E_NPM で渡す
web-e2e: build
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	E2E_NPM="$(NPM)" $(NPM) run e2e --prefix ./apps/web

# 消すものとその守りは apps/web/scripts/web-clean.ts にある
web-clean:
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NODE)) && \
	$(NODE) apps/web/scripts/web-clean.ts
