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

- [決まり](docs/conventions.md): PR の形、コメント、テスト、依存とライセンス
- [開発](docs/development.md): 環境の準備、make のターゲット、e2e、ミューテーションテスト
- [構成と依存の向き](docs/architecture.md): 層と各ディレクトリの役割、設計上の制約
- [技術選定](docs/tech-selection.md): 決めたことと理由、TinyGo の制約、未決のこと
- [道具の版](docs/tool-versions.md): バージョンの管理場所と上げ方
- [公開](docs/deploy.md): Cloudflare の準備、公開の流れ、戻し方
- [同梱しているフォント](docs/fonts.md): 入手元、ライセンス、差し替え方

## ライセンス

[MIT](LICENSE)
