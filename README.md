# plate-forge

ロゴから 3D プリント用の 2 色プレート（土台＋盛り上げた線と文字）を作るブラウザツール。
生成はすべてブラウザの中で、Go のコアを TinyGo で WebAssembly にしたものが行う。画面は Vue＋three.js で、Cloudflare Workers の静的アセットとして配信する。

> まだ骨組みの段階。今は SVG・PNG・JPG のロゴと、文字を載せたプレートを 2 色でプレビューし、STL / 3MF で保存できる。プレートを立てる台座（スタンド）の STL も保存できる。

## 構成

配るもの（今は画面だけ）は `apps/`、それらが使うもの（Go のコア）は `packages/` に置く。

```
apps/web/                 Vue＋three.js のプレビュー画面。コアは src/worker/ の Web Worker の中で動かす
packages/core/domain/     寸法の決まり（既定値、範囲、警告）、部品、三角形の組み立て
packages/core/usecase/    寸法からプレートの部品を作る
packages/core/adapter/    外の形式との変換（寸法の JSON、SVG、PNG、STL、3MF、WASM の入口の補助）
packages/core/cmd/wasm/   JS 向けの入口（globalThis.plateForge）と Node での確認（smoke.mjs・gc.mjs）
```

層の分け方と依存の向きは[構成と依存の向き](docs/architecture.md)にある。

## 始め方

必要なものや mise の注意は[手元で動かす準備](docs/setup.md)にある。シェルで mise を有効にしていなければ（`mise activate`）、`mise exec -- make dev` のように mise の道具を PATH の先にして流す（そうしないと手元の node・npm で進んでしまう）。

初回（と mise.toml・mise.lock・.node-version が変わったとき）は、道具を入れる。`mise trust` は設定ファイルを読んでから自分で流す（[mise の安全について](docs/setup.md)。make からは呼ばない）。

```sh
mise trust          # 初回だけ。mise.toml を読み込ませる
mise install        # mise.toml（Node は .node-version）の版を、mise.lock の sha256 と照らして入れる
```

ふだんは `make dev` だけで開発サーバーが立つ。web の依存が入っていないか apps/web/package-lock.json が入れた後に変わっていれば、先に `make web-install` を流してから `make web-dev` を流す。開くのは http://localhost:5173/ （IPv6 の `::1` だけで待ち受けるので、`127.0.0.1` では開けない）。

```sh
make dev            # シェルで mise を有効にしていなければ mise exec -- make dev
```

## ドキュメント

- [構成と依存の向き](docs/architecture.md): 層の分け方、依存の向き、これから足すものの置き場所
- [手元で動かす準備](docs/setup.md): 必要なもの、mise の入れ方、mise.lock の対応 OS、mise の安全について
- [make のターゲット](docs/commands.md): ビルド・検査・テストのコマンド一覧
- [A1 mini での印刷](docs/printing.md): AMS lite があるときとないときの色替え、スタンドの使い方と寸法
- [同梱しているフォント](docs/fonts.md): 出どころ、版、SHA-256、差し替え方
- [開発](docs/development.md): actions-lock、golangci-lint、npm の install スクリプトの承認、e2e、ミューテーションテスト、vize
- [道具の版](docs/tool-versions.md): 版の出どころ、CI の検査、版の上げ方
- [技術選定メモ](docs/tech-selection.md)

## ライセンス

[MIT](LICENSE)
