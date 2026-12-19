# 技術選定メモ（2026-12-19）

大枠（Go→WASM のコア＋Vue＋three.js、Cloudflare Workers 配信）は決定済み。ここでは残りの論点を決める。
スパイクのコードは `spike/tech-selection` ブランチの `spike/wasm-core/`（ロゴのパス＋日本語テキスト → オフセット/ブーリアン → 押し出し → STL / 3MF）。

## まとめ

| 論点 | 推奨 | 状態 |
| --- | --- | --- |
| WASM ビルド | **TinyGo**（ネイティブのテストは標準 Go） | 推奨 |
| オフセット・ブーリアン | **go-clipper2**（Boost ライセンス） | 推奨 |
| 三角形分割 | **earcut の Go 移植**（ISC） | 推奨 |
| ベジェの折れ線化・SVG パス | 自前（小さい） | 推奨 |
| ロゴ入力 | v1 は **SVG のみ**。PNG/JPG は後から追加 | 決定 |
| フォント | **x/image/font/sfnt**（TTF/OTF）。日本語フォント3本をセルフホスト（既定は M PLUS Rounded 1c Bold）、持ち込みも可 | 決定 |
| 3MF の色分け | 1オブジェクト2パーツ＋`model_settings.config` でフィラメント番号を指定（案A） | 決定（実機確認済み） |
| 配信 | Vite＋`@cloudflare/vite-plugin`、Workers Static Assets | 推奨 |
| JS↔WASM | Web Worker 内で実行。数値は JSON、バイナリは Uint8Array/Float32Array | 推奨 |

## 1. 標準 Go vs TinyGo（実測）

同じコア（clipper2＋earcut＋sfnt）を両方でビルドし、Node 22 で 170×100mm のプレート（ロゴ＋縁取り＋日本語 13 文字）を 10 回生成した。

| | 生 | gzip | brotli | 初期化 | 生成（中央値） | メモリ |
| --- | --- | --- | --- | --- | --- | --- |
| 標準 Go 1.25 | 3.74 MB | 1.03 MB | 0.78 MB | 41 ms | 25 ms | 32 MB |
| TinyGo 0.40.1 (`-opt=2`) | 0.61 MB | 0.24 MB | 0.19 MB | 4 ms | 43 ms | 128 MB |

- 転送サイズは TinyGo が約 1/4。生成時間はどちらも数十 ms で、体感の差は出ない（TinyGo の GC がやや遅い程度）。
- **推奨は TinyGo**。コアは `syscall/js` に依存しない純粋な Go にしておき、ユニットテストとデバッグは標準 Go で回す。両方でビルドできる状態を CI で保つ。
- 注意点: TinyGo は Go の新バージョンへの追従が遅い（0.40 は Go 1.25 まで）。リフレクションを多用するライブラリは避ける。
- 不採用: `tdewolff/canvas` は SVG・フォント・ブーリアンが全部入りで魅力的だが、WASM が **12 MB** になり（TeX や X11 まで引き込む）、Go 1.26 必須で TinyGo でビルドできない。

## 2. ジオメトリ

- **go-clipper2**（`github.com/bolom009/go-clipper2`, Boost）: 和・差・積とオフセット。縁取り、土台への切り抜き、細すぎる線の検出（ノズル幅の半分だけ内側にオフセットして消える部分を警告）に使える。PolyTree は移植が未完成なので、外周と穴のひも付けは自前で行う（スパイク実装済み）。
- **earcut**（`github.com/rclancey/go-earcut`, ISC）: 穴付きポリゴンの三角形分割。
- 押し出しは「上面＋底面＋側面」を自前で生成。土台と盛り上げ部は別メッシュのまま出す（3MF でパーツを分けるため）。

## 3. ロゴ入力（決定: v1 は SVG のみ）

- **SVG**: v1 の本命。`path / rect / circle / ellipse / polygon / polyline / g の transform / viewBox / fill-rule` をサポートする小さなパーサーを Go で書く。
- **PNG などのラスタ**: potrace の Go 版（gotrace）は **GPL-2.0** で、このリポジトリの MIT と両立しない。対応するなら「しきい値で2値化 → marching squares → 単純化と平滑化」を Go で自前実装する（ロゴ程度なら十分）。
- **決定（2026-12-19）: v1 は SVG のみ。** PNG/JPG は後から足す。ブラウザの canvas で画像を RGBA に展開して Go に渡し、トレース結果を SVG と同じポリゴン形式にするので、押し出し以降のコードは変わらない。

## 4. フォント（決定）

- `golang.org/x/image/font/sfnt` で TTF/OTF（CFF も可）のアウトラインを取り出す。カーニングのみで、シェーピングや縦書きはしない（横書きの日本語・英数字なら問題ない）。WOFF2 は読めない。
- 日本語フォントは 1 本あたり数 MB あるので、OFL の太めのフォントを 2〜3 本 TTF でセルフホストし、選ばれたときだけ取得してキャッシュする。ユーザーの TTF/OTF の持ち込みも受け付ける。
- 3D プリントでは細いウェイトがつぶれやすいので、Bold 以上を基本にし、6mm 未満の日本語は警告する。
- **決定（2026-12-19）: 3本とも同梱し、既定は M PLUS Rounded 1c Bold。**
  - M PLUS Rounded 1c Bold（3.5 MB）、Zen Maru Gothic Bold（3.8 MB）、Noto Sans JP（配布版は可変フォントで 9.6 MB。Bold のインスタンスを切り出して使う）
  - いずれも SIL OFL 1.1。フォントと一緒に OFL.txt を置く。生成物（STL/3MF）には OFL はかからない。サブセット化するときは、Reserved Font Name のあるフォントは名前を変える。
  - 選ばれたときだけ取得してキャッシュするので、初回表示の重さには影響しない。

## 5. 3MF の色分け（決定: 案A）

`spike/wasm-core/core/threemf.go` で 3 種類を出力した。Mac の Bambu Studio で、開いたときに盛り上げ部が 2 番目のフィラメントになるものを採用する。

- A: 1オブジェクト2パーツ＋`Metadata/model_settings.config` でパーツごとに `extruder` を指定
- B: A に Bambu Studio のアプリ情報メタデータを追加
- C: 3MF 標準の `<basematerials>` で色を付けるだけ

**実機確認の結果（2026-12-19、Mac の Bambu Studio、A1 mini）**

- A: 開いた時点で土台がフィラメント1、盛り上げ部がフィラメント2になる。「Bambu Lab 製ではないため形状とカラーのみ読み込む」という通知が出るだけ。→ **採用**
- B: 色は A と同じく付くが、「古いバージョンの Bambu Studio で作成された」という誤解を招く通知が出る。→ 不採用
- C: 「色を簡略化 → フィラメントマッチング」のダイアログを経由すれば 2 色になる。手順が増えるので Bambu 向けには不採用。他のスライサー向けの選択肢として残す。
- 共通の課題: 「8 open edges」と表示された。穴の重複点や縮退三角形で面が閉じていない箇所があるので、本実装では点の重複除去と閉じたメッシュかどうかのテストを入れる。

## 6. 配信構成

- Vite＋Vue＋`@cloudflare/vite-plugin`。`not_found_handling: "single-page-application"`。
  - 追記（土台作成時）: `@cloudflare/vite-plugin` 2.x は `wrangler.jsonc` を読まなくなり、`cloudflare.config.ts`（`cf/config`）で設定する。デプロイも `cf deploy --prebuilt`。
- Static Assets へのリクエストは無料かつ無制限で、ファイルは 1 つ 25 MiB まで。WASM とフォントはそのまま置ける。
- 後で API（共有リンク・OGP）を足すときは `syumai/workers-go` の Worker を `main` に置き、`run_worker_first: ["/api/*"]` で API だけ Worker に通す。
- モノレポ構成案: `core/`（Go）、`web/`（Vue）、`worker/`（後で workers-go）。

## 7. JS↔WASM の受け渡し

- WASM は **Web Worker** の中で動かし、UI を止めない。
- 入口は `generate(paramsJSON, svgBytes)` のような 1 関数。パラメータは JSON、SVG/PNG/フォントは `Uint8Array`（`js.CopyBytesToGo`）。
- フォントは読み込み時に 1 回だけ Go 側に渡してキャッシュする（毎回 6 MB をコピーしない）。
- プレビュー用にはパーツごとの頂点配列（`Float32Array`）を返して three.js の `BufferGeometry` に直接渡す。STL / 3MF / G-code の断片はダウンロード時に生成する。結果は Transferable で Worker からメインスレッドに渡す。
