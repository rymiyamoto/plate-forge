# plate-forge

ロゴから 3D プリント用の 2 色プレート（土台＋盛り上げた線と文字）を作るブラウザツール。
生成はすべてブラウザの中で、Go のコアを TinyGo で WebAssembly にしたものが行う。画面は Vue＋three.js で、Cloudflare Workers の静的アセットとして配信する。

> まだ骨組みの段階。今はプレートの土台をプレビューできるだけで、ロゴの押し出しや STL / 3MF の書き出しはこれから作る。

## 構成

```
core/params/    寸法の読み取り（JSON）、既定値、範囲の検査と警告
core/mesh/      三角形の組み立て
core/plate/     プレートの生成（ジオメトリ本体）
core/wasmapi/   WASM の入口の補助（入力の読み取り、panic を error で返す）
core/cmd/wasm/  JS 向けの入口（globalThis.plateForge）と Node での確認（smoke.mjs）
web/            Vue＋three.js のプレビュー画面。コアは src/worker/ の Web Worker の中で動かす
```

## 手元で動かす

必要なもの: [mise](https://mise.jdx.dev/) 2026.11.15 以上（mise.lock の lockfile_version 5 と `locked` のため。mise.toml の `min_version` で止まる）、GNU Make。Go 1.27 系（go.mod が 1.26、TinyGo 0.42 が 1.27 まで）、TinyGo 0.42.0、Node.js 26、golangci-lint 2.16.0、jq 1.8.2 は mise で入れる。
TinyGo は[技術選定](docs/tech-selection.md)で挙動を確かめた 0.42.0 にそろえている（上げるときは確かめ直す）。
make はリポジトリの最上位で実行する（別の場所からは `make -C <repo>`）。

初回（と mise.toml・mise.lock・.node-version が変わったとき）は、道具を入れる。`mise trust` は設定ファイルを読んでから自分で流す（下の「安全について」。make からは呼ばない）。

```sh
mise trust          # 初回だけ。mise.toml を読み込ませる
mise install        # mise.toml（Node は .node-version）の版を、mise.lock の sha256 と照らして入れる
```

ふだんは `make dev` だけで開発サーバーが立つ。web の依存が入っていないか web/package-lock.json が入れた後に変わっていれば、先に `make web-install` を流してから `make web-dev` を流す。開くのは http://localhost:5173/ （IPv6 の `::1` だけで待ち受けるので、`127.0.0.1` では開けない）。

```sh
make dev            # シェルで mise を有効にしていなければ mise exec -- make dev
```

シェルで mise を有効にしていなければ（`mise activate`）、`mise exec -- make lint` のように mise の道具を PATH の先にして流す。
mise.lock は linux-x64・linux-arm64・macos-x64・macos-arm64 の 4 つの URL と sha256 を持つ（ほかの OS・CPU では `mise lock` で足す）。`mise.toml` は `locked = true` なので、mise.lock に無い版は入れずに止まる。

安全について（mise の設定ファイルはコマンドを動かせる）:
- mise は mise.toml のほかにも、`.mise.toml`・`mise.local.toml`・`mise.<env>.toml`・`.config/mise.toml`・`.config/mise/config.toml`・`mise/config.toml`・`.miserc.toml`・`.tool-versions`・`mise-tasks/` などを、今いるディレクトリから上に向かって探して読む。`[env]` の `_.source`・`[hooks]`・`[tasks]` はシェルのコマンドを動かせる
- `mise trust` はディレクトリ単位で覚え、取り込んだ変更で設定ファイルの中身が変わっても聞き直さずに読む。TTY の無い実行（Claude やスクリプトからの `mise exec`・`mise install`）では、聞かずに trust することもある
- そのため、取り込む差分の mise.toml・mise.lock・mise の設定ファイルは読む（mise.lock は url と checksum が変わっていないか）。心配なら手元の全体設定（`~/.config/mise/config.toml`）の `[settings]` に `paranoid = true` を入れると、設定ファイルの中身が変わるたびに trust し直しを求められる（paranoid では `.node-version` も別に `mise trust .node-version` する）
- CI の検査（下の「開発」）は、mise.toml の形・mise.lock の URL と sha256 の形・知っている名前の設定ファイルを見るが、mise が読むファイルの名前は版で増えるので網羅はできない

```sh
make dev            # 依存が無いか古ければ入れ、web-dev を流す（ふだんはこれ）
make web-install    # web の依存を入れる（npm ci）
make web-dev        # WASM を web/public/wasm に作り、Vite の開発サーバーを起動する
make build          # 配信用のビルド（web/.cloudflare/output）
make web-preview    # 配信用のビルドを Workers のランタイムで開く
make web-typecheck  # web の型検査（vize check）
make web-lint       # web の lint（ts・js は oxlint、.vue は vize lint も）
make web-fmt        # web の整形（.vue は vize fmt、ほかは oxfmt）
make web-fmt-check  # 整形済みかを確かめる（CI）
make web-test       # web の単体テスト（Vitest）
make web-e2e-install  # e2e 用のブラウザ（Playwright の Chromium）を入れる（最初の 1 回と Playwright を上げたとき）
make web-e2e        # WASM と配信用のビルドを作り直し、本物のコアで画面を試す（Playwright）
make web-mutation   # web のミューテーションテスト（Stryker。全体で数分）
make web-mutation-diff MUTATION_BASE=main  # main との分かれ目からのコミット済みの差分の src だけを流す（テスト・設定・Makefile・CI を変えたら全体。コミットしていない変更は見ない）
make lint go-build test  # Go の検査とテスト
make wasm smoke     # TinyGo の WASM を作り、入口を Node で確かめる
make web-clean      # web の成果物と Stryker・Playwright の結果を消す
```

WASM（`core.wasm`）と `wasm_exec.js` はビルドのたびに作るので、リポジトリには含めない。

## A1 mini での色替え（予定している使い方）

寸法は Bambu Lab A1 mini で確かめたもの。ベッドは 180 mm 四方で、土台は 2.4〜3.0 mm（既定 2.6 mm）、線と文字は 1.6 mm ほど盛る。日本語の文字は 6 mm 以上ないとつぶれる（手元の A1 mini・0.4 mm ノズルで試したときの経験の値）。

- AMS lite あり: 土台と盛り上げを別パーツにした 3MF を Bambu Studio で開くと、土台がフィラメント 1、盛り上げがフィラメント 2 になる。
- AMS lite なし（単色）: STL を開き、Bambu Studio の「Layer change G-code」の後ろに（既にあるテンプレートは消さない）、盛り上げの最初の層で一時停止する行を足す（Mac の Bambu Studio ではスライダーからの色替えが効かなかった）。A と B（mm）はその層の高さだけをはさむ値（土台 2.6 mm・ピッチ 0.2 mm なら layer_z = 2.8 なので A = 2.7、B = 2.9）。
  ```
  {if layer_z > A and layer_z < B}M400 U1{endif}
  ```
  （土台の厚さ − 初層の高さ）が積層ピッチで割り切れるようにすると、色替えが層の境目にそろう（例: 初層 0.2 mm・ピッチ 0.2 mm・土台 2.6 mm）。

## 開発

- workflow の `uses:` を変えたら `gh actions-lock` でロックを作り直してコミットする（ロックとのずれは CI の verify-lockfile で落とす）
- `make lint` は golangci-lint 2.16.0（mise・CI とも）を使う（`.golangci.yml`）。mise で入るもの以外を使うときは `make lint GOLANGCI_LINT=/絶対/パス/golangci-lint` で渡す
- `.golangci.yml` は linter を全部有効にして、合わないものだけ理由付きで外している。golangci-lint を上げて増えた linter の指摘は、外す前にまずコードで直す
- 道具の版の出どころは mise.toml と mise.lock（Node は `.node-version`）だけ。CI は mise を入れず、TinyGo と golangci-lint は `.github/scripts/tool-pin.sh` で mise.lock の linux-x64 の URL と sha256 を読んで入れ、TinyGo の job の Go の系列も mise.toml から読む。gh actions-lock も Dependabot も見ないので手で上げる
- CI の verify-lockfile の `Verify mise pins`（`.github/scripts/check-mise-versions.sh`）は、mise.toml の形（`[tools]` は `名前 = "数字の版"` で backend を書かない、`[settings]` は今の 3 つを値まで決めてある）、mise.lock の backend・URL のホストとパス・sha256 の形・版の系列、知っている名前のほかの mise の設定ファイル、workflow・Makefile での TinyGo・golangci-lint の版・sha256・URL の直書き、別の入れ方（`go install …golangci-lint@`・golangci-lint-action・GOTOOLCHAIN、go.mod の toolchain 行）、setup-go・setup-node に版を直に渡すもの（`go-version` は mise.toml から読んだ steps の出力か `go-version-file`、Node は `node-version-file` だけ）を落とす。変数に分けて書いた版や apt で入れるものまでは追えないので、網羅はできない。この検査は必須のチェックにするべき（今の必須は `Verify actions.lock` だけ。ruleset はオーナーが変える。必須にすると job 名で結び付くので、名前を決めてから）
- 版を上げるときは mise.toml（Node は `.node-version`）を直し、`mise lock` で mise.lock を作り直してから `mise install` する。ほかに直すもの:
  - TinyGo: docs/tech-selection.md の「実装時の注意」の版、README の「必要なもの」とその下の行の版、ほかに版を書いたコメント（`git grep -n 'TinyGo 0\.'` で探す。core/cmd/wasm/main.go の recover のように、版で挙動が変わり得るものは確かめ直す）。mise.lock の TinyGo の checksum は、TinyGo が checksum を公開していないので mise のサービス（`checksum_source = "mise-versions"`）から来る。`gh api repos/tinygo-org/tinygo/releases/tags/v<版> --jq '.assets[] | "\(.name) \(.digest)"'` で GitHub のリリースの digest を出し、mise.lock の 4 つの checksum と手で照らす
  - golangci-lint: README の「必要なもの」と `make lint` の行の版。系列が変わるなら Makefile の `GOLANGCI_LINT_MINOR` と `.golangci.yml`
  - Go: mise.toml の `go` は 1.27 のように系列で書く。パッチの版は手元が mise.lock、CI（TinyGo の job）はその時点の最新の 1.27.x。ほかの job は core/go.mod の版で動かす
  - Node.js: パッチの版は手元が mise.lock、CI はその時点の最新
  - jq: CI は runner に入っているものを使う
- CI でも mise の版で入れる道具を足すときは、tool-pin.sh の case に backend と URL の形を足す
- gomu は Makefile の `GOMU`（@v0.3.0）と sum.golang.org で版と中身が決まるので mise では扱わない
- gh と gh の拡張の gh actions-lock（`gh extension install github/gh-actions-lock`）は mise では入れない
- web の依存の install スクリプトは承認制。`make web-install` が止まったら変更内容を見て、`npm ci --prefix ./web --ignore-scripts` → `npm approve-scripts --prefix ./web <pkg>`（古い版の項目は置き換わる）→ `make web-install` で承認し直す
- e2e（`web/e2e/`）は `make build` の成果物を `vite preview` で開き、本物の Go/WASM のコアで画面を試す。サーバーは 127.0.0.1 の 4319 番で立てる（使われていたら止まる。`E2E_PORT=4400 make web-e2e` のように数字で変えられる）。ブラウザは Chromium だけ。Linux で OS のライブラリが足りないときは `cd web && npx playwright install-deps chromium`（sudo を使う）。失敗したときの結果は `web/playwright-report/`（`npx playwright show-report` で開く）と `web/test-results/` に残り、CI では artifact の playwright-report に上がる
- Go のミューテーションテストは gomu で、`make mutation`（すべて）か `make mutation-diff MUTATION_BASE=<ref>`（差分のファイルと、テストか testdata を変えたパッケージ。`.gomuignore` を変えたら core 全体）。`.gomuignore` で外したファイルと、先頭に `// Code generated ... DO NOT EDIT.` がある生成コードは門に掛からないので、差分版は外れるファイルが増えると落とす。レビューで認めたら PR に `mutation-ignore-reviewed` のラベルを付ける（手元では `MUTATION_ALLOW_IGNORE=true`）。ラベルを付けている間は、外れるファイルが増えても通す。後の push で外すファイルを増やすときはレビューで見る（気になるならラベルを外す）。しきい値は 85% で、1 回に流した合計とファイルごとの両方に掛ける（ファイルごとの確かめに jq を使う）。流す前に `go test` が通ることを確かめる。CI は PR で差分版、毎日 03:00 JST と手動で全体を流す
- gomu の版は Makefile の `GOMU` で固定していて、Dependabot は見ないので手で上げる
- `.vue` の lint と整形は web の下のすべての `.vue` が対象。vize は .gitignore にあるもの（node_modules・dist・.cloudflare・public/wasm）を飛ばす

## ライセンス

[MIT](LICENSE)
