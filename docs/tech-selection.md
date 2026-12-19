# 技術選定メモ（2026-12-19）

大枠（Go→WASM のコア＋Vue＋three.js、Cloudflare Workers 配信）は決定済み。ここでは残りの論点を決める。
スパイクのコードは `spike/tech-selection` ブランチ（ed300d3）の `spike/wasm-core/`（ロゴのパス＋日本語テキスト → オフセット/ブーリアン → 押し出し → STL / 3MF）。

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

同じコア（clipper2＋earcut＋sfnt）を両方でビルドし、170×100mm のプレート（ロゴ＋縁取り＋テキスト「プレートForge 漢字テスト」14 文字、うち和文 9 文字）を 10 回生成した。

- 計測条件: スパイク時、TinyGo 0.40.1 / Go 1.25 / Node 22。使ったフォントは記録していない。
- 生成時間は 10 回の上側中央値（短い順に並べた 6 番目）。サイズとメモリの単位は MiB。

| | 生 | gzip | brotli | 初期化 | 生成（中央値） | メモリ |
| --- | --- | --- | --- | --- | --- | --- |
| 標準 Go 1.25 | 3.74 MiB | 1.03 MiB | 0.78 MiB | 41 ms | 25 ms | 32 MiB |
| TinyGo 0.40.1 (`-opt=2`) | 0.61 MiB | 0.24 MiB | 0.19 MiB | 4 ms | 43 ms | 128 MiB |

- 表はスパイク時の値。再計測時（TinyGo 0.42.0 / go1.27.5 / Node 26）はサイズが大きくなった（標準 Go 4.19 / 1.15 / 0.87 MiB、TinyGo 0.73 / 0.28 / 0.22 MiB、生 / gzip / brotli）。
- 再計測時の生成時間は TinyGo のほうが速かった（中央値 TinyGo 20〜29 ms、標準 Go 25〜34 ms。フォントは HackGen-Bold と UDEVGothic-Bold の 2 種で、幅は両方を含む）。
- 転送サイズ（gzip・brotli）は、スパイク時・再計測時のどちらでも TinyGo が標準 Go の約 1/4。生成時間はどちらも数十 ms で、体感の差は出ない。
- TinyGo のメモリ 128 MiB の一因は、スパイクの `cmd/wasm` が呼び出しごとにフォント全体を Go 側へコピーしていること。キャッシュの有無だけを変えた再計測（UDEVGothic-Bold、TinyGo 0.42.0 / go1.27.5 / Node 26）では、§7 のようにフォントをキャッシュすると TinyGo は 48 → 24 MiB に減り、標準 Go はほぼ変わらない（17.5 → 18.5 MiB）。128 と 48 の差は版かフォントの違いで、キャッシュでは説明できない。
- **推奨は TinyGo**。コアは `syscall/js` に依存しない純粋な Go にしておき、ユニットテストとデバッグは標準 Go で回す。両方でビルドできる状態を CI で保つ。
- 前提: TinyGo は版ごとに使える Go の範囲（下限と上限）が決まっている（スパイク時の 0.40.1 は Go 1.25 まで、0.42.0 は Go 1.25〜1.27、0.45.0 は Go 1.26〜1.27）。CI と手元の Go をその範囲に固定する。Go を上げると TinyGo のビルドだけ落ちる。
  - Go の版を固定するには `GOTOOLCHAIN=local`（またはそれに相当する設定）が要る。既定の `auto` だと、`go.mod` の `go` / `toolchain` 行が上がったときに標準 Go のビルドは失敗せずに新しい toolchain を自動で取りに行く（stderr に downloading と出るだけ）。`go.mod` の `go` / `toolchain` 行も TinyGo の範囲内に保つ。
  - CI で使う TinyGo と Go の版は core / web の PR で決める。
- リフレクションを多用するライブラリは避ける。
- 不採用: `tdewolff/canvas` は SVG・フォント・ブーリアンが全部入りで魅力的だが、WASM が大きい（スパイク時の計測で 10 MiB 超。再現はできていない。再計測時は標準 Go の最小のプログラムで 7.76 MiB）。Go 1.26 必須でスパイク時の TinyGo 0.40.1 では通らなかった。再計測時（TinyGo 0.42.0 / go1.27.5）は最小のプログラムのビルドが 500 秒で終わらず、通るかは未確認。

## 2. ジオメトリ

- **go-clipper2**（`github.com/bolom009/go-clipper2`, Boost）: 和・差・積とオフセット。縁取り、土台への切り抜き、細すぎる線の検出（ノズル幅の半分だけ内側にオフセットして消える部分を警告）に使える。PolyTree は移植が未完成なので、外周と穴のひも付けは自前で行う（スパイク実装済み）。
- **earcut**（`github.com/rclancey/go-earcut`, ISC）: 穴付きポリゴンの三角形分割。
- 押し出しは「上面＋底面＋側面」を自前で生成。土台と盛り上げ部は別メッシュのまま出す（3MF でパーツを分けるため）。

## 3. ロゴ入力（決定: v1 は SVG のみ）

- **SVG**: v1 の本命。`path / rect / circle / ellipse / polygon / polyline / g の transform / viewBox / fill-rule` をサポートする小さなパーサーを Go で書く。
- **PNG などのラスタ**: potrace の Go 版（gotrace）は **GPL-2.0** で、このリポジトリの MIT と両立しない。対応するなら「しきい値で2値化 → marching squares → 単純化と平滑化」を Go で自前実装する（ロゴ程度なら十分）。
- **決定（2026-12-19）: v1 は SVG のみ。** PNG/JPG は後から足す。ブラウザの canvas で画像を RGBA に展開して Go に渡し、トレース結果を SVG と同じポリゴン形式にするので、押し出し以降のコードは変わらない。

## 4. フォント（決定）

- `golang.org/x/image/font/sfnt` で TTF/OTF（CFF も可）のアウトラインを取り出す。カーニングのみで、シェーピングや縦書きはしない（横書きの日本語・英数字なら問題ない）。WOFF / WOFF2 は読めない。
- 日本語フォントは 1 本あたり数 MiB あるので、OFL の太めのフォントを 2〜3 本 TTF でセルフホストし、選ばれたときだけ取得してキャッシュする。ユーザーの TTF/OTF の持ち込みも受け付ける。
- 3D プリントでは細いウェイトがつぶれやすいので、Bold 以上を基本にし、6mm 未満の日本語は警告する。
- **決定（2026-12-19）: 3本とも同梱し、既定は M PLUS Rounded 1c Bold。**
  - M PLUS Rounded 1c Bold（3.4 MiB）、Zen Maru Gothic Bold（3.6 MiB）、Noto Sans JP（配布版は可変フォントで 9.1 MiB。Bold のインスタンスを切り出して使う）
  - いずれも SIL OFL 1.1。フォントと一緒に OFL.txt を置く。M PLUS Rounded 1c は google/fonts の該当ディレクトリに OFL.txt が無いので、ライセンス文は上流から取る。生成物（STL/3MF）には OFL はかからない。サブセット化するときは、Reserved Font Name のあるフォントは名前を変える。
  - 選ばれたときだけ取得してキャッシュするので、他のフォントは初回表示の重さに影響しない。既定フォントは、初期状態に文字があると初回に読み込む（約 3.4 MiB）。初期状態に文字を入れないか、文字を入れたときに読み込む。

## 5. 3MF の色分け（決定: 案A）

スパイク（`spike/tech-selection` ブランチ、ed300d3）の `spike/wasm-core/core/threemf.go` で 3 種類を出力した。Mac の Bambu Studio で、開いたときに盛り上げ部が 2 番目のフィラメントになるものを採用する。

- A: 1オブジェクト2パーツ＋`Metadata/model_settings.config` でパーツごとに `extruder` を指定
- B: A に Bambu Studio のアプリ情報メタデータを追加
- C: 3MF 標準の `<basematerials>` で色を付けるだけ

**実機確認の結果（2026-12-19、Mac の Bambu Studio、A1 mini）**

- A: 開いた時点で土台がフィラメント1、盛り上げ部がフィラメント2になる。「Bambu Lab 製ではないため形状とカラーのみ読み込む」という通知が出るだけ。→ **採用**
- B: 色は A と同じく付くが、「古いバージョンの Bambu Studio で作成された」という誤解を招く通知が出る。→ 不採用
- C: 「色を簡略化 → フィラメントマッチング」のダイアログを経由すれば 2 色になる。手順が増えるので Bambu 向けには不採用。他のスライサー向けの選択肢として残す。
- 共通の課題: 「8 open edges」と表示された。スパイク後に UDEVGothic-Bold で再現した 8 本は T 字接合だった（実機で出た 8 本と同じ原因かは未確認）。同じ直線上に辺を持つ 2 つの小さな穴があり、earcut の三角形分割がその 2 つの穴の頂点を通る 1 本の長い辺を作る。底面は上面と同じ分割を逆向きで使うので、8 本のうち 4 本が上面、4 本が底面。HackGen-Bold では 0 本で、フォント依存。本実装では、辺上にある頂点でその辺を分割し、閉じたメッシュかどうかのテストを入れる。STL も同じメッシュなので同じ課題がある。

## 6. 配信構成

- Vite＋Vue＋`@cloudflare/vite-plugin`。SPA なので Static Assets の SPA のフォールバック（未定義のパスには index.html を返す）を有効にする。
- Static Assets へのリクエストは無料かつ無制限で、ファイルは 1 つ 25 MiB まで。WASM とフォントはそのまま置ける。
- 後で API（共有リンク・OGP）を足すときは `syumai/workers-go` の Worker を使い、API（`/api/*`）を Worker に通し、残りは静的アセットのままにする（共有リンクのパスの扱いは §8 の未決）。
  - `/api/*` へのリクエストは Worker が動くので Workers のリクエストとして数えられる（Paid は課金、Free は日ごとの上限を超えると 429）。Worker を足したときにどのリクエストが Worker に渡るかは §8（未決）。
- モノレポ構成案: `core/`（Go）、`web/`（Vue）、`worker/`（後で workers-go）。

## 7. JS↔WASM の受け渡し

- WASM は **Web Worker** の中で動かし、UI を止めない。
- 入口は `generate(paramsJSON, svgBytes)` のような 1 関数。パラメータは JSON、SVG/PNG/フォントは `Uint8Array`（`js.CopyBytesToGo`）。
- フォントは読み込み時に 1 回だけ Go 側に渡してキャッシュする（生成のたびにフォント全体をコピーしない）。
- プレビュー用にはパーツごとの頂点配列（`Float32Array`）を返して three.js の `BufferGeometry` に直接渡す。STL / 3MF / G-code の断片はダウンロード時に生成する。結果は Transferable で Worker からメインスレッドに渡す。

## 8. 実装時の注意

- Go 側の panic は recover してエラーとして返す。それでも Go が終了したら Worker を作り直し、フォントを渡し直す。
- Worker から返す `Float32Array` は WASM のメモリのビューを transfer しない（コピーしてから渡す）。
- ブラウザ（特にモバイル）の Worker でもメモリを計測する（WASM のメモリは縮まない）。
- SPA のフォールバックがあると、存在しないアセット（デプロイで消えた古い版のフォントや WASM）へのリクエストに期待と違う応答が返りうる。Worker の有無にかかわらず、フォントと WASM は Content-Type かマジックバイトで確かめる。
  - Worker がないあいだは、200 で index.html が返る。
- （未決）API 用の Worker を足したとき、アセットにないリクエストや共有リンク（OGP）のパスが Worker に渡るか SPA のフォールバックになるかは、公式ドキュメントの図と本文で説明が食い違う（`run_worker_first` を配列で指定したときのナビゲーション判定。https://developers.cloudflare.com/workers/static-assets/routing/single-page-application/ の「Advanced routing control」の本文と、ルーティングの判定の図）。Worker を足す PR で実際のデプロイで確かめて決める。共有リンクは、人が開いたときはアプリが起動し、クローラーにはページごとのメタタグ付きの HTML が返るようにする。確かめるときは、ブラウザで開く場合、ページからの fetch でアセットにないフォントや WASM を取る場合（`Sec-Fetch-Mode: cors`）、`Sec-Fetch-Mode` を付けない取得（クローラー相当）の 3 つで見る。
- フォントの取得失敗（オフライン・途中で切れる・404・SPA のフォールバックの index.html が返る）を UI に出す。フォントのファイル名に版を入れ、古いキャッシュが残らないようにする。
- 持ち込みフォント: 可変フォントは fvar の既定インスタンスのウェイトになる（Bold とは限らない）。TTC は別の読み方が要る。WOFF / WOFF2 は読めない。
- （未決）持ち込みフォントに字形のない文字があったときに警告するか。
- SVG の非対応要素（`<style>` の class、stroke だけの線、`<use>`、`clipPath`、`<text>`）は黙って落とさず警告する。
- 実機確認は A1 mini（Mac の Bambu Studio）だけ。単色機での 2 パーツ 3MF の扱いと、他のスライサーは未確認。
- 色替えを層の高さで入れるときは、（土台の厚み − 初層の高さ）が積層ピッチで割り切れる必要がある（例: 初層 0.2 mm・ピッチ 0.2 mm・土台 2.6 mm なら 2 層目以降が 12 層）。
- ベッドサイズ（A1 mini は 180×180 mm）を超えるときは警告する。
