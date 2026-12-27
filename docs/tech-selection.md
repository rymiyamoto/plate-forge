# 技術選定

採用したものと使わないもの、それぞれの理由、未決のことを書く。

| 論点 | 決めたこと |
| --- | --- |
| WASM のビルド | TinyGo。単体テストは標準の Go で実行する |
| 図形の和・差と切り取り | 自前で実装（`domain/outline`） |
| 三角形分割 | mapbox/earcut を Go に移植して取り込む |
| ロゴ | SVG・PNG・JPG |
| フォント | `golang.org/x/image/font/sfnt`。日本語の 3 書体を同梱する |
| 3MF の色分け | 1 オブジェクト 2 パーツと `model_settings.config` |
| UI の部品 | Element Plus。使う部品だけを読み込む |
| 配信 | Vite＋`@cloudflare/vite-plugin`、Workers Static Assets |
| JS と WASM の受け渡し | Web Worker の中で動かし、寸法と文字は JSON、ロゴとフォントは `Uint8Array`、頂点は `Float32Array` で渡す |

## TinyGo

転送サイズが標準の Go の約 1/4 で、生成時間はどちらも数十 ms だった。試作のコア（170×100 mm のプレート、ロゴと文字 14 字）を TinyGo 0.42.0・Go 1.27.5・Node 26 で測った値:

| | 圧縮なし | gzip | brotli | 生成（中央値） |
| --- | --- | --- | --- | --- |
| 標準の Go | 4.19 MiB | 1.15 MiB | 0.87 MiB | 25〜34 ms |
| TinyGo | 0.73 MiB | 0.28 MiB | 0.22 MiB | 20〜29 ms |

- `syscall/js` を使うのは JS との境界の `cmd/wasm` だけにし、ほかは標準の Go でテストする。標準の Go と TinyGo の両方でビルドできる状態を CI で保つ
- フォントは 1 回だけ渡してコアに保持させる。生成のたびにコピーすると、10.7 MiB のフォントでメモリが 192 MiB になった（保持させると 48 MiB）

## TinyGo の制約

TinyGo 0.42.0 で確認した。バージョンを上げるときに確認し直す。

- 対応する Go の系列がバージョンごとに決まっている（0.42.0 は 1.25〜1.27）。Go だけを上げるとビルドが失敗する
- **recover が効かない。** panic は例外（RuntimeError）になる。0.43.0 で対応したとリリースノートにある
  - 入力の検証で panic を起こさない。標準の Go のテストでは、recover に頼った誤りに気づけない
  - panic やスタックオーバーフローのあとも呼び出しに応答し続けることがあるが、状態が壊れている可能性がある。Worker ごと作り直す
  - 標準の Go のビルドでは例外にならない。`generate: internal error:` で始まるエラーか、`go.exited` が true になることで見分ける
- **再帰でスタックがあふれやすい。** スタックは 64 KiB で、1 段 260 B なら約 250 段。標準の Go では数千段でも通るので、深い入力は TinyGo のビルドでも試す
- **使用中のメモリを GC が回収し、エラーにならずに形が壊れることがある**（[tinygo#7260](https://github.com/tinygo-org/tinygo/issues/7260)、未解決）。リンク時のインライン化で、参照が GC から見えなくなるため
  - `make wasm` はリンク時のインライン化を止めている（`tools/cmd/wasmtool/build.go` の `linkFlags`）
  - 外側の変数を `append` で書き換えるクロージャで起きた。点の多い処理ではこの書き方を避け、引数と戻り値で受け渡す
  - 壊れていないかは、`make wasm-std wasm-gc check-gc` で標準の Go の結果と比べて確認する
- `wasm_exec.js` は標準の Go のものと互換性がない。同じバージョンの TinyGo のものとセットで配る

## 図形の計算

- **go-clipper2 は使わない。** v1.3.0 は移植のバグで領域が欠ける。三角形を 1 つ渡しただけで空が返ることがある（座標が 0〜200000 の乱数の三角形で 17.5%）。オフセットに使う前に、修正版が出ているかを確認する
- **rclancey/go-earcut は使わない。** 2018 年で更新が止まっていて、2 万点の渦巻きの押し出しに TinyGo で 20 秒以上かかる。本家の v3.3.0 を移植したものは約 0.4 秒
- **tdewolff/canvas は使わない。** SVG・フォント・ブーリアンがそろうが、標準の Go の最小のプログラムでも WASM が 7.76 MiB になる。TinyGo 0.42.0 ではビルドが 500 秒で終わらなかった
- 層の高さが割り切れるかは、µm の整数に四捨五入してから計算する。浮動小数点の剰余では、2.6 − 0.2 が 0.2 で割り切れない

## ロゴ

- **gotrace（potrace の Go 版）は使わない。** GPL-2.0 で、このリポジトリの MIT と両立しない。輪郭の抽出は自前で実装した（`domain/trace`）
- PNG は Go で読む。SVG に埋め込んだ PNG も同じ処理で読め、canvas の読み出しにノイズを加えるブラウザの影響も受けない
- 標準の `image/png` を使うと `core.wasm` が約 85 KB 増えるので、デコードも自前で実装した（`adapter/png`）
- JPG の読み込みはコアに入れず、ブラウザで読み込んで PNG に変換する

## フォント

- カーニングだけに対応し、シェーピングと縦書きはしない。WOFF と WOFF2 は読めない
- 細いとつぶれるので、Bold を 3 書体同梱する。既定は M PLUS Rounded 1c Bold、ほかは Zen Maru Gothic Bold と Noto Sans JP Bold
- どれも SIL OFL 1.1 で、中身を変えずに配る。サブセット化は改変にあたる。生成した STL・3MF に OFL はかからない
- Noto Sans JP は、google/fonts に 9.1 MiB の可変フォントしかないので、notofonts/noto-cjk の静的な Bold（4.4 MiB）を使う
- 1 書体で数 MiB あるので、文字が入力されてから、選ばれたものだけをダウンロードする

## 3MF

Mac の Bambu Studio（A1 mini）で開いて選んだ（2026-12-19）。

- **採用:** `model_settings.config` でパーツごとに `extruder` を指定する。開いた時点で土台がフィラメント 1、盛り上げが 2 になる
- **不採用:** アプリ情報のメタデータも付ける。「古いバージョンの Bambu Studio で作成された」という誤った通知が出る
- **不採用:** 標準の `<basematerials>` だけで色を付ける。開くときに色を割り当てる手順が増える。ほかのスライサー向けの選択肢としては残す
- 標準の `archive/zip` を使うと `core.wasm` が約 180 KB 増えるので、無圧縮の zip の書き出しを自前で実装した
- プライムタワーの場所は空けない。Bambu Studio は、ファイルに書いた位置によらずプレートを中央に置くため。代わりに画面で「全てをレイアウト」を案内する（[A1 mini での印刷](printing.md)）

## 画面の部品

- Element Plus は、数値の入力欄・選択ボタン・画面下から出るシート・吹き出しがそろい、日本語の文言もある
- 部品は使うものだけを import し、CSS も `base.css` と部品ごとのファイルだけを `style.css` で読み込む。`dist/index.css` は使わない。部品を追加したら CSS も追加する
- `style-src 'self'` のまま使える。style 属性を HTML の文字列で入れる書き方（`v-html`、テンプレートの静的な style 属性、テキストエリアの autosize）は CSP でブロックされるので避ける。違反が出ると e2e が落ちる
- `ElInputNumber` は、範囲外の値を黙って丸めてからイベントで渡す。キーボードからの入力は部品のイベントを使わず、自前で読み取る（`components/NumberField.vue`）
- JS は gzip で 182 KB から 266 KB に、CSS は 1 KB から 14 KB に増えた

## 配信

- Static Assets へのリクエストは無料で無制限。ファイルは 1 つ 25 MiB まで
- SPA のフォールバックがあるので、古いバージョンの消えたフォントや WASM を取得しようとすると、200 で index.html が返る。先頭のバイトなどで中身を確認する
- フォントは長くキャッシュさせるので、ファイル名にバージョンを入れる

## 未決・未対応

- **オフセット（縁取り、細すぎる線の検出）**: 使うライブラリが決まっていない
- **API（共有リンク・OGP）**: `/api/*` だけを API 用の Worker（`syumai/workers-go`）に渡す案。アセットにないパスが Worker に渡るか SPA のフォールバックになるかは、[公式ドキュメント](https://developers.cloudflare.com/workers/static-assets/routing/single-page-application/)の図と本文で食い違う
  - API を追加する PR で実際にデプロイし、ブラウザで開く場合、ページからの fetch、`Sec-Fetch-Mode` のないリクエスト（クローラー相当）の 3 つで確認する
  - Workers の無料枠の 1 日の上限を超えたときの挙動も確認する
- **フォントの持ち込み**: 未対応。可変フォントは既定のウェイトになり、TTC は別の読み込み方が必要。sfnt で読めない TTF・OTF もある
- **未確認**: 単色機での 2 パーツの 3MF、Bambu Studio 以外のスライサー、モバイルのブラウザでのメモリ使用量
