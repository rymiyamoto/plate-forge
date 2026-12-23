# 構成と依存の向き

## コア（packages/core）

`packages/core` は、依存が上から下への一方向になるように層を分ける。逆向きの import と、`cmd/` の外からの `syscall/js` は golangci-lint の depguard（`.golangci.yml`）が落とす。

```
cmd/wasm   JS との入口。変換と生成をつなぐ
  ↓
adapter/   外の形式との変換
  ↓
usecase/   プレートの生成の手順
  ↓
domain/    寸法の決まり、輪郭、部品、三角形
```

上の層は、すぐ下に限らず下のどの層を使ってもよい。

| 場所 | 役目 |
| --- | --- |
| `domain/params` | 寸法、既定値、範囲の検査と警告 |
| `domain/outline` | 塗りを描く順に重ねて 1 つの領域にまとめ（切り抜く塗りは、下にある塗りを除く）、切り取り、mm の格子（0.001 mm）に置く。塗りは、別の形（`Fill.Mask`）で切り取ってから重ねられる。同じ曲線を共有する塗りの間に折れ線のずれがかけらとして残らないよう、切り抜く塗りがあるときは、続けて描いた同じ種類（残すか切り抜くか）の塗りを 1 つの層とし、別の層の辺どうしを、近ければ同じ折れ線に寄せる。寄せる幅は絵ごとに 1 つで、`Fill.Tolerance`（曲線と折れ線のずれの上限）のいちばん大きいものの 8 倍（SVG の曲線の細かさでは、長辺 170 mm の絵で 0.08 mm。形が置く大きさで変わらないよう、大きく置けば比例して広がる）。曲線を共有しない辺にも効き、線や隙間の両側の辺がそれぞれ寄るので、幅の 2 倍（長辺 170 mm の絵で 0.16 mm ほど）までの線と隙間は消えることがある。直線だけの絵では寄せない |
| `domain/trace` | 画像を、明るさの中間で暗い所と明るい所に分け、輪郭の輪にする（マーチングスクエア）。縁の階調から画素より細かい位置を求め、丸まった角を戻し、階調のない縁の段をならしてから点を減らす（Douglas–Peucker）。1 画素のごみは落とす |
| `domain/mesh` | 三角形の組み立て。箱と、`domain/outline` の領域の押し出し |
| `domain/mesh/internal/earcut` | 多角形の三角形分割。mapbox/earcut（ISC）を Go に書き直して取り込んだもの |
| `domain/plate` | フィラメントの番号を付けた部品 |
| `usecase/generate` | 寸法から土台を作り、ロゴの塗りを余白を残して中央に置き、土台の上に押し出す |
| `adapter/paramsjson` | 寸法の JSON の読み取り |
| `adapter/svg` | SVG の塗りの図形を `domain/outline` にする。白い塗り（RGB の最小の成分が 240 以上）は盛り上げず、切り抜く塗りにする（白しかなければ `domain/outline` がそれを残す）。不透明度が 0.5 未満の白は、何も切り抜かないよう最初に描いたことにする。曲線は折れ線にし、読めないものは警告のコードで返す。画像の扱いは下の「SVG の中の画像」 |
| `adapter/png` | PNG を `domain/trace` の明るさと不透明度にする。画素数は、展開する前に呼び出し側が確かめられる |
| `adapter/wasmapi` | WASM の入口のうち JS に触れない部分。SVG を読んで生成に渡し、警告をまとめる |
| `cmd/wasm` | `globalThis.plateForge` と Node での確認（smoke.mjs・gc.mjs） |

### SVG の中の画像

- 読むのは、base64 の data: URI で埋め込んだ PNG だけ。`<image>`（`<use>` で参照したものも）と、`<image>` 1 枚だけを中身に持つ `<pattern>` で塗った図形を扱う。pattern は図形の形で切り取り、繰り返しも並べる
- 明るさ（0〜255）が 127 以下の所を盛り上げ、128 以上の所は白い塗りと同じに扱う（下を切り抜き、明るい所しかない絵なら盛り上げる）。不透明度が半分に満たない所には何も描かない
- 明るさ 64〜239 の、まわりとの差が 32 に満たない画素が、白でない画素の 1 割を超えたら、写真や色の絵とみなして警告する（`svg_image_tones`）
- 読めない画像（ほかの形式、外の URL、壊れた PNG）は警告して省き（`svg_image`）、それで塗った図形も、べた塗りにはせずに省く。外の URL は取りに行かない
- 画素の合計は 4096×4096 までで、輪郭の点も SVG 全体の上限（6 万点）に含める。超える画像は警告して省き（`svg_image_too_large`）、ほかの図形は残す
- pattern の中身が画像 1 枚でなければ、グラデーションと同じく、べた塗りにして警告する（`svg_paint_server`）

### できないこと

- 大きい図形を、軸に沿った四角 1 枚ではない白で隠し、その上の小さい絵だけが残る SVG では、細い線と隙間が消えることがある（隠れた図形が隙間に出て、埋まることもある）。`domain/outline` が辺を寄せる幅は隠れた図形の大きさで決まり、残った絵と一緒に拡大されるため。長辺 170 mm に置くと、残る絵が全体の 1/5 なら 0.8 mm、1/10 なら 1.6 mm ほどまでが消えうる

### これから足すもの

- 文字の読み取りは `adapter/font` に置き、SVG と同じ `domain/outline` の輪郭にする。`usecase` は SVG を知らず、入口が変換した輪郭を受け取る
- STL・3MF・色替えの G-code の書き出しは `adapter/stl`・`adapter/threemf`・`adapter/gcode` に置き、`domain/plate` の部品を受け取る
- 共有リンクなどの API は `apps/api` に置き、`domain` と `adapter/paramsjson` で画面と同じ決まりの検査をする

## 画面（apps/web/src）

ここでも依存を一方向にする。逆向きの import と、層の外での `vue`・`three` は oxlint の `no-restricted-imports`（`.oxlintrc.json`）が落とす。

```
App.vue・components/   画面と文言
  ↓              ↓
composables/     preview/
画面の状態と操作   three.js の描画
  ↓
core/            Worker の起動・期限・作り直しと、メッセージの型
  ↓ メッセージ
worker/          WASM を呼ぶ

model/           寸法と部品の型、寸法の既定値。どの層からも使う
```

- `vue` を使うのは画面と `composables`、`three` を使うのは `preview` だけにする
- `worker/` はクラシックな Worker なので import 文を書けない。型は `import()` で `core/protocol.ts` と `model/plate.ts` から読む（この向きは lint で見ていない）
- SVG の選択は画面に置き、ファイルの読み込みは `composables/useLogo.ts`、形式の変換はコアでする。10 MiB を超えるファイルと空のファイルは読む前に断る
- コアに渡す入力は寸法の JSON と SVG のバイト列の組（`CoreInput`）。同じ入力かは、寸法は文字列で、SVG は配列の参照で見分ける（ファイルを選ぶたびに新しい配列になり、中身は比べない）。寸法だけの変更や再試行でも送り直すので、SVG は Worker に転送せず、写しを渡す
- TinyGo の GC は大きい確保を回収し損ねることがあり、WASM のメモリは縮まない。要求を終えるたびに Worker がメモリの大きさを知らせ、`core/coreClient.ts` の上限を超えていたら Worker ごと作り直す。落ちたときの作り直しと違い、結果は残し、画面には知らせない（起動に失敗したときは、ほかの起動の失敗と同じく知らせて再試行を待つ）
- コアの警告と SVG のエラーを日本語の文にするのは画面（`components/warningMessages.ts`・`coreErrorMessage.ts`）
- STL・3MF のダウンロードも画面に置く（これから足す）
