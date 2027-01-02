# PATH 上のコマンド名か絶対パスで渡す（ツールは packages/core などに移ってから実行するので相対パスは不可）。
# Go の検査・ミューテーションテストと WASM のターゲット（clean も）は、ツールを動かすのに PATH の go と
# tools/ の依存の取得（初回）も要る
GO ?= go
GO_TEST_FLAGS ?=
GOLANGCI_LINT ?= golangci-lint
# バージョンごとに検査の結果が変わるので、手元のバージョンをここで止める。mise.toml の golangci-lint（CI も同じバージョンを入れる）は
# この系列に入れる（CI も make golangci を通るので、ずれると CI が落ちる）
override GOLANGCI_LINT_MINOR := 2.16
TINYGO ?= tinygo
NODE ?= node
NPM ?= npm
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
ifneq ($(findstring $$,$(value GO)$(value GO_TEST_FLAGS)$(value GOLANGCI_LINT)$(value TINYGO)$(value NODE)$(value NPM)$(value MUTATION_BASE)$(value MUTATION_SHARD)$(value MUTATION_OUT)$(value MUTATION_RECORDS)$(value MUTATION_INCREMENTAL)$(value MUTATION_ALLOW_IGNORE)$(value DEPLOY_FORCE)$(value E2E_PROJECT)),)
$(error GO・GO_TEST_FLAGS・GOLANGCI_LINT・TINYGO・NODE・NPM・MUTATION_BASE・MUTATION_SHARD・MUTATION_OUT・MUTATION_RECORDS・MUTATION_INCREMENTAL・MUTATION_ALLOW_IGNORE・DEPLOY_FORCE・E2E_PROJECT に $$ は使えない)
endif
# 差分版で比べるコミット。値をレシピに展開せず、環境変数としてツール（tools/cmd/mutation）に渡す
export MUTATION_BASE
# 複数のシャードに分けて実行するときの「番号/シャード数」（web-mutation・web-mutation-diff も）。MUTATION_BASE と同じく環境変数として渡す
export MUTATION_SHARD
# 分けて実行したシャードごとの結果を書き、mutation-merge・web-mutation-merge が読むディレクトリ（絶対パス）。これも環境変数として渡す
export MUTATION_OUT
# 分けて実行するときに読む、前回の記録のファイル（絶対パス）。渡さなければ前の結果は使わない。
# mutation-merge に渡すと、シャードごとの結果の記録をここにまとめる
export MUTATION_RECORDS
# true なら web-mutation-diff は前の結果を使い、web-mutation はすべて実行して次に使う結果を残す。これも環境変数として渡す
export MUTATION_INCREMENTAL
# web-e2e で実行する Playwright の project（chromium か iphone）。渡さなければ両方を実行する。
# これも環境変数として渡し、値は apps/web/playwright.config.ts が確かめる
export E2E_PROJECT
# 外から渡ると web-mutation が全体でなくその一覧だけを対象にしたり、static な変異を外したり、前の結果を使ったりするので、
# web-mutation・web-mutation-diff の中でだけ置く
unexport STRYKER_MUTATE STRYKER_IGNORE_STATIC STRYKER_INCREMENTAL

# 安全確認用の変数は引数や make -e で差し替えられないよう override にする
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

# make 3.81 は -e を付けられないので、書き込む処理は安全確認と && でつなぐ
override SHELL := /bin/sh
override .SHELLFLAGS := -c
unexport CDPATH
# smoke・check-gc・wasm-size は成果物を読むので、-j でも書いた順に動かす
.NOTPARALLEL:

.PHONY: lint fmt vet golangci go-build test govulncheck ci-lint actionlint shellcheck sh-fmt-check sh-fmt zizmor lychee renovate-check scorecard wasm wasm-std wasm-gc smoke smoke-std check-gc wasm-size clean \
	web-install web-wasm web-dev dev web-typecheck web-lint web-fmt web-fmt-check web-test web-mutation web-mutation-diff web-mutation-merge build web-preview \
	deploy-check deploy deploy-upload \
	web-e2e-install web-e2e web-clean mutation mutation-diff mutation-merge commit-msg-check push-ref-check \
	worktree-clean worktree-clean-check worktree-clean-hook

lint: fmt vet golangci

# Go・workflow・シェルの検査、ミューテーションテスト、WASM のビルド・確認は tools/ の Go に書いている
# （tools/cmd/gocheck・tools/cmd/mutation・tools/cmd/wasmtool）。
# ツールは PATH の go で一時ディレクトリにビルドし（初回は tools/ の依存を取ってくる）、tools/ に移ってから動かす
# （ツールは tools/ の親を最上位とみなす）。最上位かはビルドの前に確かめる（別の場所の tools/ を作って動かさないため）。
# 呼ぶ行は長いので @ でエコーを抑える（make -n では見える）。
# GO はフラグで渡す（GO でツールを作ると、GO=true のようなものでは何も確かめずに通る）。
# ビルドには手元の GOFLAGS・GOOS・GOARCH（環境変数でも go env -w でも）を効かせない。GOFLAGS=-n や -exec=true では
# ツールが動かずに 0 で終わり、GOOS=js GOARCH=wasm ではツールが js/wasm 向けになって動かないため。
# go は環境変数が空だと go env -w の値に戻るので、空でない値で上書きする。GOENV=off にはしない
# （GOTOOLCHAIN=local や GOPROXY・GOPRIVATE などの go env -w の設定まで消えるため）。
# GOHOSTOS・GOHOSTARCH は go 自身の OS・CPU で、GOOS・GOARCH や go env -w の値に左右されない。
# -buildvcs=false は、git が落ちる環境（所有者の違うリポジトリなど）でもビルドできるようにするため。
# go env は値ごとに 1 行出す（空の値も空行）。$(...) が末尾の空行を落とさないよう最後に . の行を足し、
# go env の出力が 3 行でないもの（値に改行がある・出力が足りない）と、GOHOSTOS・GOHOSTARCH が空のものは止める。
# ツールを置く場所は、noexec の /tmp を GOTMPDIR で避けている環境でも動かせるよう、GOTMPDIR があればその下に作る（絶対パスに限る）。
# ツールそのものは元の環境のまま動かすので、ツールが起動する go などには手元の設定が元どおり効く。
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
override MUTATION_TOOL = $(call run_tool,mutation)
override WASM_TOOL = $(call run_tool,wasmtool)
override WORKTREES = $(call run_tool,worktrees)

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

# 脆弱性の一覧を取ってくるのにネットが要り、コードを変えなくても落ちるようになるので、lint やフックには入れない
govulncheck:
	$(call require,GO)
	@$(GOCHECK) govulncheck -go $(call sq,$(GO))

ci-lint: actionlint shellcheck sh-fmt-check zizmor

# 検査を弱められる環境変数は引き継がない
unexport SHELLCHECK_OPTS ZIZMOR_CONFIG
actionlint:
	$(call require,GO)
	@$(GOCHECK) actionlint -go $(call sq,$(GO))

shellcheck:
	$(call require,GO)
	@$(GOCHECK) shellcheck -go $(call sq,$(GO))

sh-fmt-check:
	$(call require,GO)
	@$(GOCHECK) shfmt -go $(call sq,$(GO))

sh-fmt:
	$(call require,GO)
	@$(GOCHECK) shfmt-write -go $(call sq,$(GO))

zizmor:
	$(call require,GO)
	@$(GOCHECK) zizmor -go $(call sq,$(GO))

lychee:
	$(call require,GO)
	@$(GOCHECK) lychee -go $(call sq,$(GO))

# lefthook の commit-msg・pre-push から呼ぶ。ファイルの場所は $ を含みうるので、make で展開せずシェルに読ませる
commit-msg-check:
	@$(IN_ROOT) && \
	sh .github/scripts/naming.sh commit-msg "$$COMMIT_MSG_FILE"

# git が pre-push の hook に渡す標準入力を、そのまま読ませる
push-ref-check:
	@$(IN_ROOT) && \
	sh .github/scripts/naming.sh pre-push

# マージ済みの PR の worktree とブランチを消す。消す条件は tools/cmd/worktrees にある
worktree-clean:
	@$(WORKTREES) clean

worktree-clean-check:
	@$(WORKTREES) check

# lefthook の pre-push から呼ぶ。CI と、go を動かせないとき（mise が trust していないなど）は黙って飛ばす。
# push を待たせないよう、ツールのダウンロードはさせず、片付けにも時間の上限を付ける
worktree-clean-hook:
	@export MISE_AUTO_INSTALL=false GOTOOLCHAIN=local GOPROXY=off; \
	if [ -n "$$CI" ] || ! go version </dev/null >/dev/null 2>&1; then exit 0; fi; \
	$(WORKTREES) clean -timeout 30s

# install スクリプトは re2 だけ動かす。無いと JS の正規表現で確かめることになり、Renovate で使える (?m) が誤りになる
renovate-check:
	$(call require,NPM)
	@$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	tmp="$$(mktemp -d)" && [ -d "$$tmp" ] && trap 'rm -rf "$$tmp"' EXIT && trap 'exit 1' HUP INT TERM && \
	$(NPM) install --prefix "$$tmp" --ignore-scripts --min-release-age=7 renovate && \
	$(NPM) rebuild --prefix "$$tmp" re2 && \
	"$$tmp/node_modules/.bin/renovate-config-validator" --strict

# スコアが低くても 0 で終わる。API の枠が尽きると戻るまで待つ。トークンが無いと枠が小さく、すぐ尽きるので先に止める
scorecard:
	@$(IN_ROOT) && \
	$(call have,scorecard) && \
	{ [ -n "$$GITHUB_AUTH_TOKEN" ] || { echo "GITHUB_AUTH_TOKEN が要る" >&2; exit 1; }; } && \
	scorecard --repo=github.com/rymiyamoto/plate-forge --show-details

# 実行方法（gomu を一時ディレクトリに入れる・先にテストを実行する・ファイルごとのスコアを確かめる）は tools/cmd/mutation にある。
# packages/core と tools/ の Go を変異の対象にする。MUTATION_SHARD=1/4 のように渡すと、分けた 1 シャード分だけを実行する（mutation-diff も）
mutation:
	$(call require,GO)
	@$(MUTATION_TOOL) all -go $(call sq,$(GO))

# MUTATION_BASE からの差分を変異の対象にする。ファイルの選び方と、ゲートの対象から外れるファイルが増えていないかの
# 確認（MUTATION_ALLOW_IGNORE=true で通す）は tools/cmd/mutation にある
mutation-diff:
	$(call require,GO)
	$(call require,MUTATION_BASE)
	@$(MUTATION_TOOL) diff -go $(call sq,$(GO))

# 全シャードの結果を MUTATION_OUT に集めてから実行する。どのシャードも担当していないファイルが無いかを確かめる
mutation-merge:
	$(call require,GO)
	$(call require,MUTATION_OUT)
	@$(MUTATION_TOOL) merge -go $(call sq,$(GO))

wasm:
	$(call require,TINYGO)
	$(require_wasm_dir)
	@$(WASM_TOOL) build -dir $(call sq,$(WASM_OUT)) -tinygo $(call sq,$(TINYGO))

wasm-std:
	$(call require,GO)
	@$(WASM_TOOL) build-std -go $(call sq,$(GO))

# GC を頻繁に走らせ、解放したメモリをすぐ上書きするコアを作る（check-gc 用）。TinyGo のソースは書き換えない
wasm-gc:
	$(call require,TINYGO)
	@$(WASM_TOOL) build-gc -tinygo $(call sq,$(TINYGO))

# smoke・smoke-std・check-gc・wasm-size はビルドしない（make wasm smoke wasm-size のように並べる）
smoke:
	$(call require,NODE)
	$(require_wasm_dir)
	@$(WASM_TOOL) smoke -dir $(call sq,$(WASM_OUT)) -node $(call sq,$(NODE))

smoke-std:
	$(call require,NODE)
	@$(WASM_TOOL) smoke-std -node $(call sq,$(NODE))

# 使用中のメモリを GC に回収されていないかを、標準の Go のコアと形を比べて見る（make wasm-std wasm-gc check-gc）
check-gc:
	$(call require,NODE)
	@$(WASM_TOOL) check-gc -node $(call sq,$(NODE))

wasm-size:
	$(require_wasm_dir)
	@$(WASM_TOOL) size -dir $(call sq,$(WASM_OUT))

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
# make web-install で入れ直す。make はシェルから起動する（Node を挟むと jobserver が切れる）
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
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(call have,$(NODE)) && \
	$(NODE) apps/web/scripts/check-folders.ts apps/web && \
	$(NODE) apps/web/scripts/check-lockfile.ts apps/web $(NPM) && \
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

# 実行方法（前のレポートを消す・ファイルごとのスコアを確かめる）は apps/web/scripts/web-mutation.ts にある
web-mutation:
	$(call require,NPM)
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(call have,$(NODE)) && \
	$(need_installed) && \
	$(NODE) apps/web/scripts/web-mutation.ts all $(NPM)

# MUTATION_BASE と HEAD の分かれ目からのコミット済みの差分にある apps/web/src の .ts・.vue を変異の対象にする。
# ファイルの選び方と、web 全体を実行する条件は apps/web/scripts/web-mutation.ts にある
web-mutation-diff:
	$(call require,NPM)
	$(call require,NODE)
	$(call require,MUTATION_BASE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(call have,$(NODE)) && \
	$(need_installed) && \
	$(NODE) apps/web/scripts/web-mutation.ts diff $(NPM)

# 全シャードの結果を MUTATION_OUT に集めてから実行する。どのシャードも担当していないファイルが無いかを確かめる
web-mutation-merge:
	$(call require,NODE)
	$(call require,MUTATION_OUT)
	$(IN_ROOT) && \
	$(call have,$(NODE)) && \
	$(NODE) apps/web/scripts/web-mutation.ts merge

# 型検査は web-typecheck で別に実行する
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

# 認証なしで、何も送らずに確かめる。cf は利用状況の送信が既定で有効なので止める
deploy-check: build
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	CF_SEND_TELEMETRY=false $(NPM) run deploy:check --prefix ./apps/web

deploy: build
	$(IN_ROOT) && \
	$(MAKE) deploy-upload

# 今あるビルドをそのまま公開する。CI で、ビルドのステップに Cloudflare のトークンを渡さないために分けている。
# DEPLOY_FORCE=true は、cf が上書きを確かめるために止まる所（docs/deploy/deploy.md）を通す
deploy-upload:
	$(call require,NPM)
	$(if $(filter-out true false,$(DEPLOY_FORCE)),$(error DEPLOY_FORCE は true か false))
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	CF_SEND_TELEMETRY=false $(NPM) run deploy --prefix ./apps/web $(if $(filter true,$(DEPLOY_FORCE)),-- --force)

# Playwright のブラウザ（Chromium の headless shell と WebKit）を手元のキャッシュに入れる。OS のライブラリは入れない
web-e2e-install:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run e2e:install --prefix ./apps/web

# Playwright が結果を左右する環境変数として読むものは引き継がない。レポーターの差し替え（PW_TEST_REPORTER）は
# 失敗しても終了コードを 0 にでき、ソースの変換（PW_TEST_SOURCE_TRANSFORM*）はテストの中身を、
# 接続先（PW_TEST_CONNECT_*・SELENIUM_REMOTE_URL）は試すブラウザを、PW_TEST_REUSE_CONTEXT・PWDEBUG は動かし方を、
# PLAYWRIGHT_HTML_*・PW_TEST_HTML_REPORT_OPEN・PWTEST_WATCH はレポートの置き場所を変えるか、終わらずに待ち続けさせる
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

# 消すものとその前の安全確認は apps/web/scripts/web-clean.ts にある
web-clean:
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NODE)) && \
	$(NODE) apps/web/scripts/web-clean.ts
