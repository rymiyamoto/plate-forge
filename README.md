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

必要なもの: [mise](https://mise.jdx.dev/)、GNU Make。Go 1.27 系（go.mod が 1.26、TinyGo 0.42 が 1.27 まで）、TinyGo 0.42.0、Node.js 26、golangci-lint 2.16.0、jq 1.8.2 は mise で入れる。
TinyGo は[技術選定](docs/tech-selection.md)で挙動を確かめた 0.42.0 にそろえている（上げるときは確かめ直す）。
make はリポジトリの最上位で実行する（別の場所からは `make -C <repo>`）。

```sh
mise trust          # 初回だけ。mise.toml を読み込ませる
mise install        # mise.toml（Node は .node-version）の版を、mise.lock の sha256 と照らして入れる
```

シェルで mise を有効にしていなければ（`mise activate`）、`mise exec -- make lint` のように mise の道具を PATH の先にして流す。
mise は mise.toml のほかにも、`.mise.toml`・`mise.local.toml`・`mise.<env>.toml`・`.config/mise.toml`・`.config/mise/config.toml`・`mise/config.toml`・`.tool-versions` などの設定ファイルを、今いるディレクトリから上に向かって探して読む。設定ファイルの `[env]` の `_.source`・`[hooks]`・`[tasks]` はシェルのコマンドを動かせるので、mise は信頼していない場所の設定ファイルを読まない（`mise trust` は場所ごとに覚え、中身が変わっても聞き直さない）。取り込んだ変更で mise の設定ファイルが変わったら中身を見る。
このリポジトリでは mise の設定ファイルを最上位の `mise.toml` だけにし（`mise-tasks/` のようなタスクのディレクトリも置かない）、`[tools]` と決めた `[settings]` のほかを書かない（CI の検査で落とす。手元だけの `mise.local.toml`・`mise.*.local.toml` は .gitignore に入れてある）。
`mise.toml` は `locked = true` なので、mise.lock に無い版は入れずに止まる。

```sh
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
- `make lint` は golangci-lint v2.16.x（CI は 2.16.0）を使う（`.golangci.yml`）。mise で入るもの以外を使うときは `make lint GOLANGCI_LINT=/絶対/パス/golangci-lint` で渡す
- `.golangci.yml` は linter を全部有効にして、合わないものだけ理由付きで外している。golangci-lint を上げて増えた linter の指摘は、外す前にまずコードで直す
- 道具の版は手元（mise）と CI で別々に固定していて、gh actions-lock も Dependabot も見ないので手で上げる。CI の verify-lockfile の `Verify mise versions match CI`（`.github/scripts/check-mise-versions.sh`）が、ずれていたら落とす。この検査は今は必須のチェックではない（必須は `Verify actions.lock` だけ）ので、落ちていないかは PR で見る。上げるときは次をまとめて直し、`mise lock` で mise.lock を作り直してから `mise install` する
  - TinyGo: `mise.toml` の `tinygo`、TinyGo を入れる workflow すべて（今は wasm.yml・web-build.yml・web-e2e.yml）の `TINYGO_VERSION`・`TINYGO_SHA256`（mise.lock の linux-x64 の checksum と同じ値）、wasm.yml と mise.toml のコメントの版、docs/tech-selection.md の「実装時の注意」の版。mise.lock の TinyGo の checksum は、TinyGo が checksum を公開していないので mise のサービス（`checksum_source = "mise-versions"`）から来る。上げるときは `gh api repos/tinygo-org/tinygo/releases/tags/v<版> --jq '.assets[] | "\(.name) \(.digest)"'` で GitHub のリリースの digest を出し、mise.lock の 4 つの checksum と手で照らす
  - golangci-lint: `mise.toml` の `golangci-lint`、go.yml の `GOLANGCI_LINT_VERSION`・`GOLANGCI_LINT_SHA256`（同上）、系列が変わるなら Makefile の `GOLANGCI_LINT_MINOR` と `.golangci.yml`
  - Go: `mise.toml` の `go`（1.27 のように系列で書く）と、TinyGo を入れる workflow すべての `go-version`（`1.27.x`）。パッチの版は、手元は mise.lock で固定し、CI はその時点の最新の 1.27.x を使う。ほかの job は core/go.mod の版で動かす
  - Node.js: `.node-version` だけ（mise も setup-node もこれを読む。パッチの版は手元が mise.lock、CI がその時点の最新）
  - jq: `mise.toml` の `jq` だけ（CI は runner に入っているものを使う）
  - README のこの節と「必要なもの」の版
- `mise.toml` の `[tools]` は `名前 = "版"`（数字の版で、`aqua:` のような backend は書かない）の 1 行で書く。`[settings]` は今の 3 つを値まで決めてあり、変えると CI の検査で落ちる
- CI でも固定する道具を足すときは、`.github/scripts/check-mise-versions.sh` の対象の名前（`TINYGO|GOLANGCI_LINT` の箇所と `check_pinned`）も直す
- gh と gh の拡張の gh actions-lock（`gh extension install github/gh-actions-lock`）は mise では入れない
- web の依存の install スクリプトは承認制。`make web-install` が止まったら変更内容を見て、`npm ci --prefix ./web --ignore-scripts` → `npm approve-scripts --prefix ./web <pkg>`（古い版の項目は置き換わる）→ `make web-install` で承認し直す
- e2e（`web/e2e/`）は `make build` の成果物を `vite preview` で開き、本物の Go/WASM のコアで画面を試す。サーバーは 127.0.0.1 の 4319 番で立てる（使われていたら止まる。`E2E_PORT=4400 make web-e2e` のように数字で変えられる）。ブラウザは Chromium だけ。Linux で OS のライブラリが足りないときは `cd web && npx playwright install-deps chromium`（sudo を使う）。失敗したときの結果は `web/playwright-report/`（`npx playwright show-report` で開く）と `web/test-results/` に残り、CI では artifact の playwright-report に上がる
- Go のミューテーションテストは gomu で、`make mutation`（すべて）か `make mutation-diff MUTATION_BASE=<ref>`（差分のファイルと、テストか testdata を変えたパッケージ。`.gomuignore` を変えたら core 全体）。`.gomuignore` で外したファイルと、先頭に `// Code generated ... DO NOT EDIT.` がある生成コードは門に掛からないので、差分版は外れるファイルが増えると落とす。レビューで認めたら PR に `mutation-ignore-reviewed` のラベルを付ける（手元では `MUTATION_ALLOW_IGNORE=true`）。ラベルを付けている間は、外れるファイルが増えても通す。後の push で外すファイルを増やすときはレビューで見る（気になるならラベルを外す）。しきい値は 85% で、1 回に流した合計とファイルごとの両方に掛ける（ファイルごとの確かめに jq を使う）。流す前に `go test` が通ることを確かめる。CI は PR で差分版、毎日 03:00 JST と手動で全体を流す
- gomu の版は Makefile の `GOMU` で固定していて、Dependabot は見ないので手で上げる
- `.vue` の lint と整形は web の下のすべての `.vue` が対象。vize は .gitignore にあるもの（node_modules・dist・.cloudflare・public/wasm）を飛ばす

## ライセンス

[MIT](LICENSE)
