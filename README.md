# plate-forge

ロゴから 3D プリント用の 2 色プレート（土台＋盛り上げた線と文字）を作るブラウザツール。
生成はすべてブラウザの中で、Go のコアを TinyGo で WebAssembly にしたものが行う。画面は Vue＋three.js で、Cloudflare Workers の静的アセットとして配信する。

> まだ骨組みの段階。今はプレートの土台をプレビューできるだけで、ロゴの押し出しや STL / 3MF の書き出しはこれから作る。

## 構成

配るもの（今は画面だけ）は `apps/`、それらが使うもの（Go のコア）は `packages/` に置く。

```
apps/web/                 Vue＋three.js のプレビュー画面。コアは src/worker/ の Web Worker の中で動かす
packages/core/params/     寸法の読み取り（JSON）、既定値、範囲の検査と警告
packages/core/mesh/       三角形の組み立て
packages/core/plate/      プレートの生成（ジオメトリ本体）
packages/core/wasmapi/    WASM の入口の補助（入力の読み取り、panic を error で返す）
packages/core/cmd/wasm/   JS 向けの入口（globalThis.plateForge）と Node での確認（smoke.mjs）
```

## 始め方

必要なものや mise の注意は[手元で動かす準備](docs/setup.md)にある。シェルで mise を有効にしていなければ（`mise activate`）、`mise exec -- make web-dev` のように mise の道具を PATH の先にして流す（そうしないと手元の node・npm で進んでしまう）。

```sh
mise trust          # 初回だけ。mise.toml を読み込ませる
mise install        # mise.toml（Node は .node-version）の版を、mise.lock の sha256 と照らして入れる
make web-install    # web の依存を入れる（npm ci）
make web-dev        # WASM を apps/web/public/wasm に作り、Vite の開発サーバーを起動する
```

## ドキュメント

- [手元で動かす準備](docs/setup.md): 必要なもの、mise の入れ方、mise.lock の対応 OS、mise の安全について
- [make のターゲット](docs/commands.md): ビルド・検査・テストのコマンド一覧
- [A1 mini での色替え](docs/printing.md): 予定している使い方
- [開発](docs/development.md): actions-lock、golangci-lint、npm の install スクリプトの承認、e2e、ミューテーションテスト、vize
- [道具の版](docs/tool-versions.md): 版の出どころ、CI の検査、版の上げ方
- [技術選定メモ](docs/tech-selection.md)

## ライセンス

[MIT](LICENSE)
