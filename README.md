# plate-forge

A browser tool that turns a logo into a two-colour plate for 3D printing.
Geometry is generated in the browser by a Go core compiled to WebAssembly (TinyGo); the UI is Vue + three.js, served from Cloudflare Workers.
Outputs (planned): STL with a pause-for-colour-change G-code snippet for single-extruder printers, and a colour-split 3MF for AMS.

---

ロゴから 3D プリント用の 2 色プレート（土台＋盛り上げた線と文字）を作るブラウザツールです。生成はすべてブラウザ内で行います。

> まだ骨組みの段階です。今はプレートの土台をプレビューできるだけで、ロゴの押し出しや STL / 3MF の書き出しはこれから実装します。

## 出力（予定）

- **単色機向け**: STL と、色替えの高さで一時停止する G-code。Bambu Studio の「Layer change G-code」に次のように入れる。
  ```
  {if layer_z > A and layer_z < B}M400 U1{endif}
  ```
  （Mac の Bambu Studio ではスライダーからの色替えが効かなかったため）
- **多色機（AMS）向け**: 土台と盛り上げ部を別パーツにして、フィラメント番号を指定した 3MF。

## 想定している寸法（Bambu Lab A1 mini）

- ベッド 180mm 四方
- 土台 2.4〜3.0mm ＋ 線と文字を 1.6mm 程度盛る
- スタンド: プレート下の 80×10mm のタブを、スロット幅 5.0mm の台座に差す
- 日本語の文字は 6mm 以上ないとつぶれる

## 構成

```
core/   Go のコア（ロゴ読み込み・押し出し・書き出し）。TinyGo で WASM にする
  plate/      ジオメトリ本体。syscall/js に依存しないので標準 Go でテストできる
  cmd/wasm/   JS 向けの入口（globalThis.plateForge）
web/    Vue + three.js のプレビュー画面。Cloudflare Workers の静的アセットとして配信
  src/worker/ WASM を動かす Web Worker
docs/   技術選定メモなど
```

JS と WASM の受け渡し:

- WASM は Web Worker 内で動かし、UI を止めない。
- `plateForge.generate(paramsJSON, svg?)` にパラメータを JSON、SVG などのバイナリを `Uint8Array` で渡す。
- 結果はパーツごとの頂点配列（`Float32Array`）で返り、Transferable でメインスレッドに渡して three.js の `BufferGeometry` にそのまま使う。

技術選定の経緯は [docs/tech-selection.md](docs/tech-selection.md) を参照。

## 開発

必要なもの: Go 1.24 以上（TinyGo 0.40 が対応するのは Go 1.25 まで）、[TinyGo](https://tinygo.org/getting-started/install/) 0.40 以上、Node.js 22 以上。

```sh
make web-install   # npm ci
make dev           # WASM をビルドして Vite の開発サーバーを起動
make test          # Go のテスト（標準 Go）
make build         # 配信用ビルド（web/.cloudflare/output）
make deploy        # Cloudflare Workers にデプロイ（cf CLI のログインが必要）
```

`*.wasm` と `wasm_exec.js` はビルド時に `web/public/wasm/` に作るので、リポジトリには含めません。

## ライセンス

[MIT](LICENSE)
