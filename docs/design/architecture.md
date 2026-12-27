# 構成と依存の向き

```
apps/web/        画面（Vue＋three.js）。コアは Web Worker の中で動かす
packages/core/   プレートを作る Go のコア。TinyGo で WebAssembly にする
tools/           手元と CI で実行する Go のツール
```

共有リンクなどの API を足すときは `apps/api` に置き、`domain` と `adapter/paramsjson` を使って画面と同じ検査をする。

## コア（packages/core）

依存は上から下への一方向。上の層は、下のどの層を使ってもよい。
逆向きの import と、`cmd/` の外からの `syscall/js` は depguard（`.golangci.yml`）でエラーになる。

```
cmd/wasm   JS との入口。変換と生成をつなぐ
  ↓
adapter/   外の形式との変換
  ↓
usecase/   プレートの生成の手順
  ↓
domain/    寸法の決まり、輪郭、部品、三角形
```

| 場所 | 役割 |
| --- | --- |
| `domain/params` | 寸法の既定値・範囲・警告、色を替える層、スタンドの寸法 |
| `domain/outline` | 塗りを重ねて 1 つの領域にまとめ、0.001 mm の格子に置く |
| `domain/trace` | 画像の濃い所か、背景と違う色の所から、輪郭を作る |
| `domain/mesh` | 箱、領域の押し出し、断面を重ねた殻 |
| `domain/mesh/internal/earcut` | 多角形の三角形分割（mapbox/earcut を Go に移植したもの） |
| `domain/plate` | フィラメントの番号を付けた部品 |
| `usecase/generate` | 土台・ロゴ・文字・タブを組み立てる。台座も作る（形を変えるのはプレートの縦だけ） |
| `adapter/paramsjson` | 寸法と文字の JSON の読み取り |
| `adapter/svg` | SVG の塗りの図形と、埋め込んだ PNG の読み取り |
| `adapter/png` | PNG のデコード |
| `adapter/raster` | ロゴとして渡された PNG を塗りにする |
| `adapter/font` | TTF・OTF の字形を行に並べる |
| `adapter/stl`・`adapter/threemf` | STL と、Bambu Studio 向けの 3MF の書き出し |
| `adapter/gcode` | 色を替える層で一時停止する G-code の行 |
| `adapter/internal` | 曲線を折れ線にする計算と、CRC-32 |
| `adapter/wasmapi` | WASM の入口のうち、JS に触れない部分 |
| `cmd/wasm` | `globalThis.plateForge` と、Node での確認 |

ロゴ・文字・3MF の扱いは[コアの処理](core.md)にある。

## 画面（apps/web/src）

依存は一方向。逆向きの import と、層の外での `vue`・`three`・`element-plus` は oxlint の `no-restricted-imports`（`.oxlintrc.json`）でエラーになる。

```
App.vue・components/   画面
  ↓              ↓
composables/     preview/
画面の状態と操作   three.js の描画
  ↓
core/            Worker の起動・期限・作り直しと、メッセージの型
  ↓ メッセージ
worker/          WASM を呼ぶ

content/         画面の文言と、表示するもの（警告の文、ヘルプ、対処のボタン、大きさ比べの図）
input/           入力の扱い（数字の読み取り、全選択、タッチ操作かの判定）
files/           ファイルと sessionStorage の読み書き（ロゴとフォントの読み込み、保存、入力の控え）

model/           寸法と部品の型、既定値、選べる大きさと範囲、見本の色、画面に出すメッセージの型、同梱のフォントの一覧、失敗の内容をコンソールに残す関数、動きを減らす設定かを調べる関数（`reducedMotion.ts`）。どの層からも使う
```

- `vue` を使うのは画面と `composables`、`three` を使うのは `preview`、`element-plus` を使うのは `App.vue` と `components` だけ
- `worker/` はクラシックな Worker なので import 文を書けない。型は `import()` で読む（この向きは lint の対象外）
- `components/` に置くのは `.vue` だけ、`composables/` に置くのは `use` で始まる `.ts` だけ。`make web-lint` が `scripts/check-folders.ts` でチェックする
- テストは `test/` に、対象の `src/` と同じフォルダに分けて置く（`src/core/coreClient.ts` なら `test/core/coreClient.test.ts`）。`scripts/` のテストと、それだけが使う補助は `test/scripts/`、ほかの補助は `test/support/`、同じ名前の対象が無く、1 つに決まらないものは `test/` の直下に置く。置き間違いは、同じ `scripts/check-folders.ts` で失敗する
- `content`・`input` を使うのは `components` だけで、どちらも `model` 以外の層を使わない
- `files` を使うのは `composables`。`components` は、保存するファイル名を表示するための `files/saveFile.ts` だけを使う
- `files` が使うのは `model` と、フォントの取得の期限に使う `core/deadline.ts` だけ

色・3D の表示・文言・入力・Worker の扱いは[画面の処理](web.md)にある。
