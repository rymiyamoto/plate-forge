# plate-forge

決まりと手順は docs/ と CONTRIBUTING.md にある。ここは AI 向けの入口。

@docs/development/conventions.md

必要なときに読むもの:

- [CONTRIBUTING.md](CONTRIBUTING.md): PR を出すとき
- [docs/development/setup.md](docs/development/setup.md): 環境を作る、make のターゲットを探す、検査が落ちたとき
- [docs/design/architecture.md](docs/design/architecture.md): packages/core か apps/web/src のコードを変えるとき
- [docs/design/core.md](docs/design/core.md): ロゴ・文字・3MF の処理を変えるとき
- [docs/design/web.md](docs/design/web.md): 画面の色・明暗・3D の表示・文言・入力・Worker を変えるとき
- [docs/design/tech-selection.md](docs/design/tech-selection.md): ライブラリを足す・替える、WASM や Web Worker まわりを変えるとき
- [docs/development/tool-versions.md](docs/development/tool-versions.md): ツールのバージョンを上げるとき
- [docs/deploy/deploy.md](docs/deploy/deploy.md): 公開の設定や Web deploy・Web preview の workflow を変えるとき、公開したものを戻すとき
- [docs/deploy/setup.md](docs/deploy/setup.md): Cloudflare や GitHub の environment の設定を変えるとき
- [docs/deploy/token-leak.md](docs/deploy/token-leak.md): Cloudflare のトークンが漏れたとき
- [docs/printing.md](docs/printing.md): 寸法・色替え・スタンドを変えるとき
- [docs/design/fonts.md](docs/design/fonts.md): 同梱のフォントを変えるとき

## AI だけに必要な注意

- シェルで mise が有効になっていないことがある。バージョンが違うと言われたら `mise exec -- make …` で実行する
- 決まりを足すときは docs/ に書き、ここにだけある決まりを作らない
