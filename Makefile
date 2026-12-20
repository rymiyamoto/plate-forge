# PATH 上のコマンド名か絶対パスで渡す（レシピは packages/core で動くので相対パスは不可）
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
# 改行を含む名前の .gomuignore は ? に置き換わって base から取り出せず、そこで止まる。
# .gomuignore がシンボリックリンクだと両側で同じものを読むので、通常のファイルでなければ止める。
# 移したファイルは、base の同じ場所の .gomuignore では外れないので増えたように見える。そこで HEAD 側でだけ
# 外れるファイルのうち、base のファイルから移ったもの（mutation_renames の対）は、base を流したときにも
# 外れていたなら（.gomuignore か生成コード）数えない。base を流す場所は、流した場所から下のパスが移る前と
# 同じならその前の場所（モジュールの根を移したとき）、移動元が流した場所の下にあれば同じ場所とする。
# 移った先で外れるようになったものは、移る前に外れていないので今までどおり落とす。
# base の dry-run は場所ごとに 1 回だけ流し、$$tmp/c に置いて使い回す。
# レビューで認めたときは環境変数 MUTATION_ALLOW_IGNORE=true で通す（CI は PR のラベルから渡す）。
# mutation-diff の中で、$$tmp・$$gomu・$$base・$$list と $$tmp/ren が決まってから使う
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
	ign="$$(tr '\012\000' '?\012' < "$$tmp/ls" | \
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
			o="$$(T="$$t" awk 'NR % 3 == 2 { o = $$0 } NR % 3 == 0 && $$0 == ENVIRON["T"] { print o; exit }' "$$tmp/ren")" || exit 1; \
			case "$$o" in "") db= ;; "$$x") db=. ;; */"$$x") db="$${o%/"$$x"}" ;; *) db= ;; esac; \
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

# base から HEAD への移動（中身の 9 割以上が同じもの）を、$$tmp/ren に「移動先の mode・blob・中身が同じなら 1」、
# 移動元、移動先の 3 行ずつで書く。git の既定（5 割）より上げるのは、名前が同じだけの別のファイルを移したものと
# 取り違えないため（import の書き換えで 9 割を切ると対にならず、安全側に落ちる）。
# 改行を含む名前は ? に置き換わって一致しないので、移したものと見なさない。
# gomu の --base-sha は git diff --name-only の一覧をすべて流し、中身が同じまま移ったファイルも流すので、
# base の木でそれらを移動先に置き換えた木を $$rbase にして差分を取る。置き換えるのは、同じディレクトリの中での
# 名前の変更と、ディレクトリ丸ごとの移動（移動元の base のファイルがすべて中身が同じまま同じ名前で一つの
# 移動先へ移り、移動元は HEAD に無く、移動先は base で空で、ほかから移ってくるものも無い）だけ。
# ファイルをパッケージの間で移すと周りのテストが変わるので、それ以外は差分に残す。
# .gomuignore は移すと当たる場所が変わるので置き換えない（それを含むディレクトリは丸ごとの移動にならない）。
# 木はリポジトリに書かず一時の object の置き場に入れる（置き場をつなぐ環境変数は : で区切るので、
# : を含むパスなら置き換えずに base のまま比べる）
override mutation_renames = { \
	{ git diff -z --raw --no-abbrev -M90% --diff-filter=R "$$base" HEAD > "$$tmp/ren.z" && \
		tr '\012\000' '?\012' < "$$tmp/ren.z" | awk 'NR % 3 == 1 { if (NF != 5 || $$1 !~ /^:/ || $$5 !~ /^R[0-9]+$$/) exit 1; \
			print $$2 " " $$4 " " ($$3 == $$4); next } { print } END { if (NR % 3) exit 1 }' > "$$tmp/ren"; } || \
		{ echo "MUTATION_BASE から HEAD への移動を読めない" >&2; exit 1; }; \
	git ls-tree -r -z --name-only "$$base" > "$$tmp/ls.bz" && tr '\012\000' '?\012' < "$$tmp/ls.bz" > "$$tmp/ls.b" && \
	git ls-tree -r -z --name-only HEAD > "$$tmp/ls.hz" && tr '\012\000' '?\012' < "$$tmp/ls.hz" > "$$tmp/ls.h" && \
	RM="$$tmp/pure.rm" ADD="$$tmp/pure.add" awk ' \
		function dn(p) { if (p !~ /\//) return "."; sub(/\/[^\/]*$$/, "", p); return p } \
		function bn(p) { sub(/^.*\//, "", p); return p } \
		FNR == 1 { f++ } \
		f == 1 { nb[dn($$0)]++; next } \
		f == 2 { p = $$0; while (p ~ /\//) { sub(/\/[^\/]*$$/, "", p); hd[p] = 1 } next } \
		FNR % 3 == 1 { s = $$3; m = $$1 " " $$2; next } \
		FNR % 3 == 2 { o = $$0; next } \
		!s || index(o $$0, "?") || o ~ /(^|\/)\.gomuignore$$/ || $$0 ~ /(^|\/)\.gomuignore$$/ { next } \
		{ n++; O[n] = o; N[n] = $$0; M[n] = m; od = dn(o); nd = dn($$0); \
			if (od == nd) { same[n] = 1; next } \
			if (bn(o) != bn($$0) || (od in tgt && tgt[od] != nd)) bad[od] = 1; \
			tgt[od] = nd; cnt[od]++ } \
		END { for (od in tgt) if ((tgt[od] in src) && src[tgt[od]] != od) { bad[od] = 1; bad[src[tgt[od]]] = 1 } else src[tgt[od]] = od; \
			for (i = 1; i <= n; i++) { od = dn(O[i]); \
				if (same[i] || (od != "." && !(od in bad) && cnt[od] == nb[od] && !(od in hd) && !(tgt[od] in nb))) { \
					print O[i] > (ENVIRON["RM"]); print M[i] "\t" N[i] > (ENVIRON["ADD"]) } } }' \
		"$$tmp/ls.b" "$$tmp/ls.h" "$$tmp/ren" && \
	touch "$$tmp/pure.rm" "$$tmp/pure.add" && \
	rbase="$$base" && objs="$$(git rev-parse --path-format=absolute --git-path objects)" && \
	if [ -s "$$tmp/pure.rm" ]; then case "$$objs" in \
		*:*) echo "object の置き場のパスに : があるので、中身が同じまま移ったファイルも差分に残す: $$objs" ;; \
		*) mkdir "$$tmp/obj" && \
			export GIT_OBJECT_DIRECTORY="$$tmp/obj" \
				GIT_ALTERNATE_OBJECT_DIRECTORIES="$$objs$${GIT_ALTERNATE_OBJECT_DIRECTORIES:+:$$GIT_ALTERNATE_OBJECT_DIRECTORIES}" && \
			GIT_INDEX_FILE="$$tmp/index.ren" git read-tree "$$base" && \
			tr '\012' '\000' < "$$tmp/pure.rm" | GIT_INDEX_FILE="$$tmp/index.ren" git update-index -z --force-remove --stdin && \
			tr '\012' '\000' < "$$tmp/pure.add" | GIT_INDEX_FILE="$$tmp/index.ren" git update-index -z --index-info && \
			rbase="$$(GIT_INDEX_FILE="$$tmp/index.ren" git write-tree)" && [ -n "$$rbase" ] || \
				{ echo "中身が同じまま移ったファイルを置き換えた木を作れない" >&2; exit 1; }; \
			echo "中身が同じまま移ったので差分から外す（移動元）:" && sed 's/^/  /' "$$tmp/pure.rm" ;; \
	esac; fi; }

# 守りの補助は引数や make -e で差し替えられないよう override にする
ifneq ($(strip $(MAKEFILE_LIST)),Makefile)
$(error リポジトリの最上位で make か make -C <repo> として実行する（別の Makefile を先に読ませない）)
endif
override IN_ROOT = { [ -f Makefile ] && [ ! -L Makefile ] && [ -f packages/core/go.mod ]; } || \
	{ echo "リポジトリの最上位で実行する（make -C <repo>）: $$(pwd)" >&2; exit 1; }
# 空のままだと "cd packages/core && test ./..." がシェル組み込みの test になり、黙って成功する
override require = $(if $(strip $($(1))),,$(error $(1) が空))
override have = command -v $(1) >/dev/null || { echo "$(1) が見つからない" >&2; exit 1; }
override need_out = [ -n "$(WASM_OUT)" ] || { echo "WASM_OUT が空" >&2; exit 1; }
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

# mtime だけを見るので、packages/core の下でファイルを足したり消したりしても古いとみなす
override fresh = newer="$$(find packages/core \( -type d -o \( -name '*.go' ! -name '*_test.go' \) -o -name go.mod -o -name go.sum \) \
	-newer "$(1)" -print)" && \
	{ [ -z "$$newer" ] || { echo "$(1) が packages/core のソースより古い。先に make $(2) を流す" >&2; exit 1; }; }

.PHONY: lint fmt vet golangci go-build test wasm wasm-std smoke smoke-std clean \
	web-install web-wasm web-dev dev web-typecheck web-lint web-fmt web-fmt-check web-test web-mutation web-mutation-diff build web-preview \
	web-e2e-install web-e2e web-clean mutation mutation-diff

lint: fmt vet golangci

# go.mod による toolchain の切り替えに揃えるため、packages/core の中で調べた GOROOT の gofmt を使う
fmt:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	gofmt="$$(cd ./packages/core && $(GO) env GOROOT)/bin/gofmt" && \
	out="$$(cd ./packages/core && "$$gofmt" -l .)" && \
	{ [ -z "$$out" ] || { echo "gofmt にかけていないファイルがある:" >&2; echo "$$out" >&2; exit 1; }; }

# 環境変数の GOOS・GOARCH を引き継ぐと最初の回も js/wasm 向けになるので、手元の OS・CPU を明示する
override NATIVE_ENV = goos="$$(cd ./packages/core && $(GO) env GOHOSTOS)" && goarch="$$(cd ./packages/core && $(GO) env GOHOSTARCH)"

# コアは WASM にもするので、js/wasm 向けでも vet する
vet:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	$(NATIVE_ENV) && cd ./packages/core && GOOS="$$goos" GOARCH="$$goarch" $(GO) vet ./...
	cd ./packages/core && GOOS=js GOARCH=wasm $(GO) vet ./...

# vet と同じく js/wasm 向けでも調べる。設定は上の階層から探させず、リポジトリのものに決める。
# run は設定のキーの綴り違いを黙って読み飛ばすので、先に config verify で止める。
# 版を確かめたものと同じものを流すよう、最初に絶対パスに決める（相対パスになったら止める）。
# 空白を含むパスのため引用符で囲むので、シェルがしない先頭の ~/ の展開はここでする
# 版は数字と . だけの 1 行で比べる（* は改行にも合うので、後ろに別の行が続く出力も通ってしまう）
# golangci-lint は GO でなく PATH の go を呼ぶので、GO を変えたときは PATH の go と同じものか確かめる
golangci:
	$(call require,GO)
	$(call require,GOLANGCI_LINT)
	$(IN_ROOT)
	$(call have,$(GO))
	gl="$(GOLANGCI_LINT)"; case "$$gl" in "~/"*) gl="$$HOME/$${gl#"~/"}" ;; esac; \
	gl="$$(command -v "$$gl")" || \
		{ echo "golangci-lint が見つからない: $(GOLANGCI_LINT)" >&2; exit 1; }; \
	case "$$gl" in /*) ;; *) \
		echo "golangci-lint は packages/core に移ってから動かすので、絶対パスか PATH 上のコマンド名で渡す: $$gl" >&2; exit 1 ;; \
	esac; \
	if [ "$(GO)" != go ]; then \
		a="$(GO)" && case "$$a" in "~/"*) a="$$HOME/$${a#"~/"}" ;; esac && \
		a="$$(command -v "$$a")" && a="$$(realpath "$$a")" && \
		b="$$(command -v go)" && b="$$(realpath "$$b")" && [ "$$a" = "$$b" ] || \
		{ echo "golangci-lint は PATH の go を使うので、GO と PATH の go を揃える: $(GO)" >&2; exit 1; }; \
	fi; \
	v="$$(cd ./packages/core && "$$gl" version --short)" || \
		{ echo "golangci-lint を動かせない: $$gl" >&2; exit 1; }; \
	case "$$v" in *[!0-9.]*) v_ok= ;; $(GOLANGCI_LINT_MINOR).*) v_ok=1 ;; *) v_ok= ;; esac; \
	[ -n "$$v_ok" ] || \
		{ echo "golangci-lint は $(GOLANGCI_LINT_MINOR).x を使う（いまは $$v）: $$gl" >&2; exit 1; }; \
	(cd ./packages/core && "$$gl" config verify --config ../../.golangci.yml) && \
	$(NATIVE_ENV) && \
	(cd ./packages/core && GOOS="$$goos" GOARCH="$$goarch" "$$gl" run --config ../../.golangci.yml ./...) && \
	(cd ./packages/core && GOOS=js GOARCH=wasm "$$gl" run --config ../../.golangci.yml ./...)

# タグの無いファイルが main パッケージに混ざると、vet は通ってもネイティブのビルドが壊れる
go-build:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	$(NATIVE_ENV) && cd ./packages/core && GOOS="$$goos" GOARCH="$$goarch" $(GO) build ./...

test:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	cd ./packages/core && $(GO) test $(GO_TEST_FLAGS) ./...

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
# 中身が同じまま、同じディレクトリの中で名前を変えたかディレクトリ丸ごと移したファイルは、テストや testdata も
# 含めて差分に入れない（mutation_renames の $$rbase と比べる）。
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
	$(gomu_get) && \
	$(mutation_renames) && \
	{ list="$$( { git diff -z --no-renames --name-only "$$rbase" HEAD && printf '\000/'; } | tr '\012\000' '?\012' | \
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
	$(test_core) && \
	$(ignore_check) && \
	{ rc=0; ran=; \
		dirs="$$(printf '%s\n' "$$list" | sed -n 's/^dir //p' | sort)"; \
		if printf '%s\n' "$$list" | grep -qx diff; then \
			$(call gomu_in,.,--base-sha "$$rbase") || rc=$$?; \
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

# 元が読み取り専用でも上書きできるようモードを写さず、失敗しても半端なものを $(2) に残さない
override put_js = rm -f -- "$(2)" "$(2).tmp" && cat "$(1)" > "$(2).tmp" && mv -f -- "$(2).tmp" "$(2)"

# TinyGo には GO でなく PATH の go が使われる。GOTOOLCHAIN=local で go.mod による toolchain の取得をさせない
wasm:
	$(call require,TINYGO)
	$(require_wasm_dir)
	$(need_out) && \
	$(IN_ROOT) && \
	$(call have,$(TINYGO)) && \
	$(call no_link,$(WASM_OUT)) && \
	root="$$($(TINYGO) env TINYGOROOT)" && \
	{ [ -f "$$root/targets/wasm_exec.js" ] || { echo "TinyGo の wasm_exec.js が見つからない: $$root" >&2; exit 1; }; } && \
	mkdir -p "$(WASM_OUT)" && \
	out="$$(cd "./$(WASM_OUT)" && pwd)" && \
	(cd ./packages/core && GOTOOLCHAIN=local $(TINYGO) build -target wasm -opt=2 -no-debug -o "$$out/core.wasm" ./cmd/wasm) && \
	$(call put_js,$$root/targets/wasm_exec.js,$$out/wasm_exec.js)

wasm-std:
	$(call require,GO)
	$(IN_ROOT) && \
	$(call have,$(GO)) && \
	$(call no_link,bin) && \
	goroot="$$(cd ./packages/core && $(GO) env GOROOT)" && \
	{ [ -n "$$goroot" ] && [ -f "$$goroot/lib/wasm/wasm_exec.js" ] || { echo "Go の wasm_exec.js が見つからない: $$goroot" >&2; exit 1; }; } && \
	mkdir -p bin && \
	(cd ./packages/core && GOOS=js GOARCH=wasm $(GO) build -o ../../bin/core-std.wasm ./cmd/wasm) && \
	$(call put_js,$$goroot/lib/wasm/wasm_exec.js,bin/wasm_exec-std.js)

# smoke・smoke-std はビルドしない（make wasm smoke のように並べる）
smoke:
	$(call require,NODE)
	$(require_wasm_dir)
	$(need_out) && \
	$(IN_ROOT) && \
	$(call have,$(NODE)) && \
	{ [ -f "$(WASM_OUT)/core.wasm" ] && [ -f "$(WASM_OUT)/wasm_exec.js" ] || { echo "先に make wasm を流す: $(WASM_OUT)" >&2; exit 1; }; } && \
	$(call fresh,$(WASM_OUT)/core.wasm,wasm) && \
	$(NODE) packages/core/cmd/wasm/smoke.mjs "$(WASM_OUT)/wasm_exec.js" "$(WASM_OUT)/core.wasm"

smoke-std:
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NODE)) && \
	{ [ -f bin/core-std.wasm ] && [ -f bin/wasm_exec-std.js ] || { echo "先に make wasm-std を流す" >&2; exit 1; }; } && \
	$(call fresh,bin/core-std.wasm,wasm-std) && \
	$(NODE) packages/core/cmd/wasm/smoke.mjs bin/wasm_exec-std.js bin/core-std.wasm

# mkdir -p で作った途中のディレクトリは、前からあったものと区別できないので残す
clean:
	$(require_wasm_dir)
	$(need_out) && \
	$(IN_ROOT) && \
	$(call no_link,$(WASM_OUT)) && \
	$(call no_link,bin) && \
	rm -f bin/core-std.wasm bin/wasm_exec-std.js bin/wasm_exec-std.js.tmp \
		"$(WASM_OUT)/core.wasm" "$(WASM_OUT)/wasm_exec.js" "$(WASM_OUT)/wasm_exec.js.tmp" && \
	for d in "$(WASM_OUT)" bin; do \
		[ ! -d "$$d" ] || [ -n "$$(ls -A "$$d")" ] || rmdir "$$d" || exit 1; \
	done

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

# npm ci は入れ終えたときに node_modules/.package-lock.json を書くので、それが無いか package-lock.json の方が
# 新しければ、入れていないか入れた後に依存が変わった（ブランチの切り替えなど）とみなして入れ直す
dev:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call no_link,apps/web/node_modules) && \
	if [ ! -f apps/web/node_modules/.package-lock.json ] || \
		[ -n "$$(find apps/web/package-lock.json -newer apps/web/node_modules/.package-lock.json -print)" ]; then \
		$(MAKE) web-install; \
	fi && \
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

# 前のレポートが残っていると今回のものと取り違えるので、流す前に消す。
# 引数は環境変数で、Stryker と、流した一覧を確かめるファイルごとの検査の両方に渡す
override stryker_run = $(call no_link,apps/web/reports/mutation) && rm -rf apps/web/reports/mutation && \
	$(1) $(NPM) run mutation --prefix ./apps/web && $(1) $(NODE) apps/web/scripts/mutation-per-file.ts

web-mutation:
	$(call require,NPM)
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(call have,$(NODE)) && \
	$(need_installed) && \
	$(stryker_run)

# MUTATION_BASE からの差分にある apps/web/src の .ts・.vue を流す。
# 差分は MUTATION_BASE と HEAD の分かれ目から HEAD までのコミット済みのもの（MUTATION_BASE が進んでもその変更は入らず、
# コミットしていない変更は見ない）。
# apps/web/test・Vitest と Stryker の設定・ファイルごとの検査・package の json・この Makefile・.node-version・
# web-mutation.yml・actions.lock を変えた差分は、弱めたテストや流し方の変更が通ってしまわないよう web 全体を流す
web-mutation-diff:
	$(call require,NPM)
	$(call require,NODE)
	$(call require,MUTATION_BASE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(call have,$(NODE)) && \
	$(call have,git) && \
	$(need_installed) && \
	{ base="$$(git rev-parse --verify --quiet --end-of-options "$${MUTATION_BASE}^{commit}")" && [ -n "$$base" ] || \
		{ echo "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: $${MUTATION_BASE}" >&2; exit 1; }; } && \
	{ base="$$(git merge-base "$$base" HEAD)" && [ -n "$$base" ] || \
		{ echo "MUTATION_BASE と HEAD の分かれ目が無い（浅い clone で取れていないことも）: $${MUTATION_BASE}" >&2; exit 1; }; } && \
	changed="$$(git -c core.quotePath=false diff --no-renames --name-only "$$base" HEAD -- \
		apps/web Makefile .node-version .github/workflows/web-mutation.yml .github/workflows/actions.lock)" && \
	{ ! printf '%s\n' "$$changed" | grep -q '^"' || \
		{ echo "改行や引用符を含むファイル名は扱えない" >&2; exit 1; }; } && \
	if printf '%s\n' "$$changed" | grep -qE '^apps/web/(test/|vitest\.config\.ts$$|stryker\.config\.ts$$|scripts/mutation-per-file\.ts$$|package(-lock)?\.json$$)|^(Makefile|\.node-version|\.github/workflows/(web-mutation\.yml|actions\.lock))$$'; then \
		echo "テスト・設定・流し方を変えたので web 全体を流す"; \
		$(stryker_run); \
	else \
		files="$$(printf '%s\n' "$$changed" | grep -E '^apps/web/src/.*\.(ts|vue)$$' | grep -vE '\.d\.ts$$' | \
			while IFS= read -r f; do [ ! -f "$$f" ] || printf '%s\n' "$${f#apps/web/}"; done)"; \
		if [ -z "$$files" ]; then \
			echo "差分に変異の対象の web のファイルがないので流さない"; \
		else \
			printf '%s\n' "$$files" | sed 's/^/流す: /'; \
			$(call stryker_run,STRYKER_MUTATE="$$files"); \
		fi; \
	fi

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

# 開発サーバーのローカルのデータ（apps/web/.cloudflare/state）は作り直せないことがあるので残す
web-clean:
	$(IN_ROOT) && \
	$(call no_link,$(WASM_DIR_WEB)) && \
	$(call no_link,apps/web/.cloudflare) && \
	$(call no_link,apps/web/reports) && \
	$(call no_link,apps/web/.stryker-tmp) && \
	$(call no_link,apps/web/test-results) && \
	$(call no_link,apps/web/playwright-report) && \
	$(call no_link,apps/web/blob-report) && \
	rm -f "$(WASM_DIR_WEB)/core.wasm" "$(WASM_DIR_WEB)/wasm_exec.js" "$(WASM_DIR_WEB)/wasm_exec.js.tmp" && \
	rm -rf apps/web/.cloudflare/output apps/web/.cloudflare/types apps/web/reports apps/web/.stryker-tmp \
		apps/web/test-results apps/web/playwright-report apps/web/blob-report && \
	for d in "$(WASM_DIR_WEB)" apps/web/public apps/web/.cloudflare; do \
		[ ! -d "$$d" ] || [ -n "$$(ls -A "$$d")" ] || rmdir "$$d" || exit 1; \
	done
