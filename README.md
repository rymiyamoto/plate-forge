# plate-forge

ロゴと文字から、3D プリント用の 2 色プレートを作るブラウザツール。Bambu Lab A1 mini に合わせている。
<https://plate-forge.pandam.dev/> で使える。

- SVG・PNG・JPG のロゴと文字を、土台の上に 2 色目として盛り上げる
- サイズ（小・中・大か、好きな寸法）や厚さを変えながら、3D でプレビューする
- STL（単色機向け）か 3MF（AMS lite 向け）で保存する。単色機で色を替えるための G-code の行も表示する
- プレートを立てる台座の STL も保存できる

生成はすべてブラウザ内で行い、ロゴはサーバーに送信しない。
印刷の方法は [A1 mini での印刷](docs/printing.md)にある。

## 手元で動かす

[mise](https://mise.jdx.dev/) と GNU Make が必要。

```sh
mise trust               # 初回だけ。mise.toml を読んでから実行する
mise install
mise exec -- make dev    # http://localhost:5173/ で開く
```

## 開発に加わる

[コントリビュートの手引き](CONTRIBUTING.md)から読む。

- 開発の進め方
  - [決まり](docs/development/conventions.md): PR の形、コメント、テスト、依存とライセンス
  - [開発](docs/development/setup.md): 環境の準備、make のターゲット、e2e、ミューテーションテスト
  - [ツールのバージョン](docs/development/tool-versions.md): バージョンの管理場所と上げ方
- 設計
  - [構成と依存の向き](docs/design/architecture.md): 層と各ディレクトリの役割
  - [コアの処理](docs/design/core.md): ロゴ・文字・3MF の扱い
  - [画面の処理](docs/design/web.md): 色と 3D の表示、文言、入力、Worker
  - [技術選定](docs/design/tech-selection.md): 決めたことと理由、TinyGo の制約、未決のこと
  - [同梱しているフォント](docs/design/fonts.md): 入手元、ライセンス、差し替え方
- 公開
  - [公開](docs/deploy/deploy.md): 公開の流れ、PR のプレビュー、戻し方
  - [公開の準備](docs/deploy/setup.md): Cloudflare と GitHub の設定
  - [トークンが漏れたとき](docs/deploy/token-leak.md)

## ライセンス

[MIT](LICENSE)
