# plate-forge

ロゴから 3D プリント用の 2 色プレート（土台＋盛り上げた線と文字）を作るブラウザツール。
生成はすべてブラウザの中で、Go のコアを TinyGo で WebAssembly にしたものが行う。画面は Vue＋three.js で、Cloudflare Workers の静的アセットとして配信する。

> まだ骨組みの段階。今はプレートの土台をプレビューできるだけで、ロゴの押し出しや STL / 3MF の書き出しはこれから作る。

## 構成

```
core/        Go のコア。plate/ がジオメトリ本体、cmd/wasm/ が JS 向けの入口（globalThis.plateForge）
web/         Vue＋three.js のプレビュー画面。コアは src/worker/ の Web Worker の中で動かす
```

## 手元で動かす

必要なもの: Go 1.26〜1.27（go.mod が 1.26、TinyGo 0.42 が 1.27 まで）、[TinyGo](https://tinygo.org/getting-started/install/) 0.42.0、Node.js 26、GNU Make。
TinyGo は、[技術選定](docs/tech-selection.md)で WASM のサイズや速さを測り直し、panic を recover できないことやスタックの溢れ方を確かめた 0.42.0 にそろえている（0.43.0 から recover が効くなど挙動が変わるので、上げるときは確かめ直す）。
make はリポジトリの最上位で実行する（別の場所からは `make -C <repo>`）。

```sh
make web-install    # web の依存を入れる（npm ci）
make web-dev        # WASM を web/public/wasm に作り、Vite の開発サーバーを起動する
make build          # 配信用のビルド（web/.cloudflare/output）
make web-preview    # 配信用のビルドを Workers のランタイムで開く
make web-typecheck  # web の型検査
make test lint      # Go のテストと検査
make smoke          # TinyGo の WASM の入口を Node で確かめる
make web-clean      # web の成果物（web/public/wasm と web/.cloudflare の output・types）を消す
```

WASM（`core.wasm`）と `wasm_exec.js` はビルドのたびに作るので、リポジトリには含めない。

## A1 mini での色替え（予定している使い方）

寸法は Bambu Lab A1 mini で確かめたもの。ベッドは 180 mm 四方で、土台は 2.4〜3.0 mm（既定 2.6 mm）、線と文字は 1.6 mm ほど盛る。日本語の文字は 6 mm 以上ないとつぶれる（手元の A1 mini・0.4 mm ノズルで試したときの経験の値）。

- AMS lite あり: 土台と盛り上げを別パーツにした 3MF を Bambu Studio で開くと、土台がフィラメント 1、盛り上げがフィラメント 2 になる。
- AMS lite なし（単色）: STL を開き、Bambu Studio の「Layer change G-code」に、土台の上面の高さで一時停止する行を足す（Mac の Bambu Studio ではスライダーからの色替えが効かなかったため）。欄には既にプリンターのテンプレートの中身があるので、置き換えずに後ろに足す。A と B（mm）は、盛り上げの最初の層の高さだけがはさまるように選ぶ（土台 2.6 mm・ピッチ 0.2 mm なら layer_z = 2.8 の層なので、A = 2.7、B = 2.9 など）。
  ```
  {if layer_z > A and layer_z < B}M400 U1{endif}
  ```
  （土台の厚さ − 初層の高さ）が積層ピッチで割り切れるようにすると、色替えが層の境目にそろう（例: 初層 0.2 mm・ピッチ 0.2 mm・土台 2.6 mm）。

## ライセンス

[MIT](LICENSE)
