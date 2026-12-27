# plate-forge

決まりと手順は docs/ と CONTRIBUTING.md にある。ここは AI 向けの入口。

@docs/conventions.md

必要なときに読むもの:

- [CONTRIBUTING.md](CONTRIBUTING.md): PR を出すとき
- [docs/development.md](docs/development.md): 環境を作る、make のターゲットを探す、検査が落ちたとき
- [docs/architecture.md](docs/architecture.md): packages/core か apps/web/src のコードを変えるとき
- [docs/tech-selection.md](docs/tech-selection.md): ライブラリを足す・替える、WASM や Web Worker まわりを変えるとき
- [docs/tool-versions.md](docs/tool-versions.md): 道具の版を上げるとき
- [docs/deploy.md](docs/deploy.md): 公開の設定や Web deploy の workflow を変えるとき
- [docs/printing.md](docs/printing.md): 寸法・色替え・スタンドを変えるとき
- [docs/fonts.md](docs/fonts.md): 同梱のフォントを変えるとき

## AI だけに要る注意

- シェルで mise が有効になっていないことがある。版が違うと言われたら `mise exec -- make …` で流す
- 決まりを足すときは docs/ に書き、ここにだけある決まりを作らない
