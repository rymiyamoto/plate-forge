# make のターゲット

make はリポジトリの最上位で実行する（別の場所からは `make -C <repo>`）。道具は[手元で動かす準備](setup.md)で入れておく。

```sh
make dev            # 依存が無いか古ければ入れ、web-dev を流す（ふだんはこれ）
make web-install    # web の依存を入れる（npm ci）
make web-dev        # WASM を apps/web/public/wasm に作り、Vite の開発サーバーを起動する
make build          # 配信用のビルド（apps/web/.cloudflare/output）
make web-preview    # 配信用のビルドを Workers のランタイムで開く
make web-typecheck  # web の型検査（vize check）
make web-lint       # web の lint（ts・js は oxlint、.vue は vize lint も）
make web-fmt        # web の整形（.vue は vize fmt、ほかは oxfmt）
make web-fmt-check  # 整形済みかを確かめる（CI）
make web-test       # web の単体テスト（Vitest）
make web-e2e-install  # e2e 用のブラウザ（Playwright の Chromium）を入れる（最初の 1 回と Playwright を上げたとき）
make web-e2e        # WASM と配信用のビルドを作り直し、本物のコアで画面を試す（Playwright）
make web-mutation   # web のミューテーションテスト（Stryker。apps/web の src と scripts の全体で数分。static な変異も流す）
make web-mutation-diff MUTATION_BASE=main  # main との分かれ目からのコミット済みの差分の src だけを流す（テスト・設定・apps/web/scripts・Makefile・CI を変えたら全体。コミットしていない変更は見ない。static な変異は点に数えない）
make lint go-build test  # Go の検査とテスト（lint・test は packages/core と tools/。中身は tools/cmd/gocheck）
make mutation       # Go のミューテーションテスト（gomu。packages/core と tools/ の全体。中身は tools/cmd/mutation）
make mutation-diff MUTATION_BASE=main  # main からの差分の Go ファイルだけを流す（テストだけの変更は流さない。.gomuignore を変えたら全体。門から外れるファイルが増えたら落とす）
MUTATION_SHARD=1/8 make mutation  # 対象を 8 台に分けた 1 台目の担当だけを流す（mutation-diff でも使える。CI の台分けと同じ）
make mutation-merge MUTATION_OUT=/絶対/パス  # MUTATION_OUT に各台が書いた結果を読み、対象の一覧がそろい、担当を合わせると全体になるかを確かめる（CI の最後のジョブが使う）
make wasm smoke     # TinyGo の WASM を bin/wasm に作り、入口を Node で確かめる（中身は tools/cmd/wasmtool）
make wasm-size      # bin/wasm の core.wasm が上限の大きさを超えていないかを確かめる（ビルドはしない。make wasm の後に流す）
make wasm-std smoke-std  # 標準の Go で bin/core-std.wasm を作り、入口を Node で確かめる
make wasm-std wasm-gc check-gc  # GC を頻繁に走らせるコアを作り、使用中のメモリが回収されて形が壊れないかを標準の Go のコアと比べる
make clean          # WASM の成果物を消す（空になった置き場所も。web の置き場所は make clean WASM_DIR=apps/web/public/wasm）
make web-clean      # web の成果物と Stryker・Playwright の結果を消す
```

WASM（`core.wasm`）と `wasm_exec.js` はビルドのたびに作るので、リポジトリには含めない。
