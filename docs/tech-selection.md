# 技術選定メモ（2026-12-19）

大枠（Go→WASM のコア＋Vue＋three.js、Cloudflare Workers 配信）は決定済み。ここでは残りの論点を決める。
スパイクのコードは `spike/tech-selection` ブランチ（ed300d3）の `spike/wasm-core/`（ロゴのパス＋日本語テキスト → オフセット/ブーリアン → 押し出し → STL / 3MF）。

## まとめ

| 論点 | 推奨 | 状態 |
| --- | --- | --- |
| WASM ビルド | **TinyGo**（ネイティブのテストは標準 Go） | 推奨 |
| オフセット・ブーリアン | 和と切り取りは自前。オフセットは未決（go-clipper2 v1.3.0 は領域が欠ける。§2） | 変更（2026-12-23） |
| 三角形分割 | **mapbox/earcut を Go に書き直して取り込む**（ISC） | 変更（2026-12-23） |
| ベジェの折れ線化・SVG パス | 自前（小さい） | 推奨 |
| ロゴ入力 | **SVG・PNG・JPG**。JPG は画面で PNG に直して渡す | 決定 |
| フォント | **x/image/font/sfnt**（TTF/OTF）。日本語フォント3本をセルフホスト（既定は M PLUS Rounded 1c Bold）、持ち込みも可 | 決定 |
| 3MF の色分け | 1オブジェクト2パーツ＋`model_settings.config` でフィラメント番号を指定（案A） | 決定（実機確認済み） |
| 配信 | Vite＋`@cloudflare/vite-plugin`、Workers Static Assets | 推奨 |
| JS↔WASM | Web Worker 内で実行。数値は JSON、バイナリは Uint8Array/Float32Array | 推奨 |

## 1. 標準 Go vs TinyGo（実測）

同じコア（clipper2＋earcut＋sfnt）を両方でビルドし、170×100mm のプレート（ロゴ＋縁取り＋テキスト「プレートForge 漢字テスト」空白を除いて 14 文字、うち和文 9 文字）を 10 回生成した。

- 計測条件: スパイク時、TinyGo 0.40.1 / Go 1.25 系 / Node 22。使ったフォントは記録していない。
- 生成時間は 10 回の上側中央値（短い順に並べた 6 番目）。

| | 生 | gzip | brotli | 初期化 | 生成（中央値） | メモリ |
| --- | --- | --- | --- | --- | --- | --- |
| 標準 Go 1.25 系 | 3.74 MiB | 1.03 MiB | 0.78 MiB | 41 ms | 25 ms | 32 MiB |
| TinyGo 0.40.1 (`-opt=2`) | 0.61 MiB | 0.24 MiB | 0.19 MiB | 4 ms | 43 ms | 128 MiB |

- 表はスパイク時の値。再計測時（TinyGo 0.42.0 / go1.27.5 / Node 26、コードはスパイクの ed300d3 のまま）はサイズが大きくなった（標準 Go 4.19 / 1.15 / 0.87 MiB、TinyGo 0.73 / 0.28 / 0.22 MiB、生 / gzip / brotli）。
- 再計測時の生成時間は TinyGo のほうが速かった（中央値 TinyGo 20〜29 ms、標準 Go 25〜34 ms。フォントは HackGen-Bold と UDEVGothic-Bold の 2 種で、幅は両方を含む）。
- 転送サイズ（gzip・brotli）は、スパイク時・再計測時のどちらでも TinyGo が標準 Go の約 1/4。生成時間はどちらも数十 ms で、体感の差は出ない。
- TinyGo のメモリ 128 MiB の一因は、スパイクの `cmd/wasm` が呼び出しごとにフォント全体を Go 側へコピーしていること。キャッシュの有無だけを変えた再計測（TinyGo 0.42.0 / go1.27.5 / Node 26。`cmd/wasm` を §7 のようにフォントをキャッシュする版に変えたもので、コミットしていない）では、フォントが大きいほどキャッシュの効果が大きい。128 と 48 の差は版かフォントの違いで、キャッシュでは説明できない。
  - UDEVGothic-Bold（3.7 MiB）: TinyGo 48 → 24 MiB、標準 Go 17.5 → 18.5 MiB（キャッシュなし → あり）
  - HackGen-Bold（10.7 MiB）: TinyGo 192 → 48 MiB、標準 Go 46 → 33.5 MiB
- **推奨は TinyGo**。コアは `syscall/js` に依存しない純粋な Go にしておき、ユニットテストとデバッグは標準 Go で回す。両方でビルドできる状態を CI で保つ。
- 前提: TinyGo は版ごとに使える Go の範囲（下限と上限）が決まっている（スパイク時の 0.40.1 は Go 1.25 系まで、0.42.0 は Go 1.25 系〜1.27 系、0.45.0 は Go 1.26 系〜1.27 系）。CI と手元の Go をその範囲に固定する。Go を上げると TinyGo のビルドだけ落ちる。
  - Go の版を固定するには `GOTOOLCHAIN=local`（またはそれに相当する設定）が要る。既定の `auto` だと、`go.mod` の `go` / `toolchain` 行が上がったときに標準 Go のビルドは失敗せずに新しい toolchain を自動で取りに行く（stderr に downloading と出るだけ）。`go.mod` の `go` / `toolchain` 行も TinyGo の範囲内に保つ。
  - 0.34.0 以降の TinyGo は、その TinyGo をビルドした Go より新しい GOROOT も受け付けない（配布元のビルドによっては範囲が狭くなる）。
  - CI で使う TinyGo と Go の版は core / web の PR で決める。
- リフレクションを多用するライブラリは避ける。
- 不採用: `tdewolff/canvas` は SVG・フォント・ブーリアンが全部入りで魅力的だが、WASM が大きい（スパイク時の計測で 10 MiB 超。再現はできていない。再計測時は標準 Go の最小のプログラムで 7.76 MiB）。Go 1.26 系以上が必須で、スパイク時の TinyGo 0.40.1 では通らなかった。再計測時（TinyGo 0.42.0 / go1.27.5）は最小のプログラムのビルドが 500 秒で終わらず、通るかは未確認。

## 2. ジオメトリ

- **go-clipper2**（`github.com/bolom009/go-clipper2`, Boost）: 和・差・積とオフセット。縁取り、土台への切り抜き、細すぎる線の検出（ノズル幅の半分だけ内側にオフセットして消える部分を警告）に使える。PolyTree は移植が未完成（README では実装済みだが、v1.3.0 の `PolyPathBase.AddChild` が渡された輪郭を捨て、ノードが座標を持たない）なので、外周と穴のひも付けは自前で行う（`spike/tech-selection` で実装済み）。
  - （2026-12-23 追記）**和と切り取りには使わず、`domain/outline` に自前で書いた。** v1.3.0 は移植の誤りで領域が欠ける。`UnionPaths64` に三角形 (190000,174000)・(3000,58000)・(48000,108000) を 1 つ渡しただけで空が返る。`PerpendicDistFromLineSqr64` の int64 の掛け算が、辺の長さが数万を超えるとあふれるのが一因で、0.001 mm の格子では数十 mm にあたる。`areaOP` も最初の辺だけで計算を終える。大きさや自己交差の有無によらず起き、頂点を乱数で選んだ三角形（面積 0 を除く 10 万個ずつ）を 1 つだけ渡して空が返った割合は、座標が 0〜20 の整数で 7.4%、0〜1000 で 0.1%、0〜200000 で 17.5% だった。縁取りなどのオフセットで使う前に、直した版が出ているかを確かめる。
- **earcut**（ISC）: 穴付きポリゴンの三角形分割。
  - （2026-12-23 追記）**`github.com/rclancey/go-earcut` は使わず、本家 [mapbox/earcut](https://github.com/mapbox/earcut) v3.3.0 を Go に書き直して `domain/mesh/internal/earcut` に取り込んだ。** go-earcut は 2018 年で止まっていて、近くの点だけを調べるための z 順の計算（`zOrder`）が掛け算の前に整数へ切り捨てるので絞り込みが効かず、2 万点の渦巻きの押し出しが TinyGo で 20 秒を超える（直した版は約 0.4 秒）。変えたところは `earcut.go` の先頭に書いてある。
  - 著作権表示は同じ場所の `LICENSE` にある。WASM にも入るので、WASM を配る画面にも ISC の表示（著作権と許諾の全文）が要る。
- 輪郭はプレートに置くときに 0.001 mm の格子に丸める。それより細かい部分はつぶれて落ちるが、印刷できる細かさよりずっと小さいので警告しない。
- 押し出しは「上面＋底面＋側面」を自前で生成。土台と盛り上げ部は別メッシュのまま出す（3MF でパーツを分けるため）。

## 3. ロゴ入力（決定: SVG・PNG・JPG）

- **SVG**: v1 の本命。`path / rect / circle / ellipse / polygon / polyline / g の transform / viewBox / fill-rule` をサポートする小さなパーサーを Go で書く。
- **PNG などのラスタ**: potrace の Go 版（gotrace）は **GPL-2.0** で、このリポジトリの MIT と両立しない。「しきい値で2値化 → marching squares → 単純化と平滑化」を Go で自前実装する（ロゴ程度なら十分）。
- **決定（2026-12-19）: v1 は SVG のみ。** PNG/JPG は後から足す（下の 2026-12-24 の追記で足した）。ブラウザの canvas で画像を RGBA に展開して Go に渡し、トレース結果を SVG と同じポリゴン形式にするので、押し出し以降のコードは変わらない。
  - （2026-12-24 追記）**SVG に埋め込んだ PNG は、canvas ではなく Go で読む。** 画面のツールが白黒の絵を画像のまま書き出すことがあるため。canvas で展開するには、画面側でも SVG を読んで画像を探し、画素をコアに渡す口を足すことになる。標準の `image/png` は、入れるだけで `core.wasm` が約 85 KB 増えて 581 KB になり、当時の大きさの上限（580 KB）を超えたので、展開（inflate）も含めて `adapter/png` に自前で書いた。展開は `compress/zlib` と、受け付けるかどうかと中身の両方が一致することを乱数の入力で確かめる。
  - （2026-12-24 追記）**PNG・JPG のファイルも足した。canvas で展開した RGBA ではなく、PNG のバイト列のまま Go に渡す。** SVG に埋め込んだ PNG のための読み取りがすでにあり、WASM の口を増やさずに済む。4096×4096 画素の RGBA なら 64 MB を写すのも避けられる。canvas の読み出しに雑音を足すブラウザでも、PNG はそのまま渡せば影響を受けない。JPG の読み取りは Go に足さず、ブラウザに読ませて PNG に書き出す（2048×2048 画素相当より大きい PNG も、同じ道で縮める）。

## 4. フォント（決定）

- `golang.org/x/image/font/sfnt` で TTF/OTF（CFF も可）のアウトラインを取り出す。カーニングのみで、シェーピングや縦書きはしない（横書きの日本語・英数字なら問題ない）。WOFF / WOFF2 は読めない。
- 日本語フォントは 1 本あたり数 MiB あるので、OFL の太めのフォントを 3 本（TTF か OTF）セルフホストし、選ばれたときだけ取得してキャッシュする。ユーザーの TTF/OTF の持ち込みも受け付ける（未実装）。
- 3D プリントでは細いウェイトがつぶれやすいので、Bold 以上を基本にし、6mm 未満の日本語は警告する。
- **決定（2026-12-19）: 3本とも同梱し、既定は M PLUS Rounded 1c Bold。**
  - M PLUS Rounded 1c Bold（3.4 MiB）、Zen Maru Gothic Bold（3.6 MiB）、Noto Sans JP Bold（4.4 MiB。google/fonts にあるのは 9.1 MiB の可変フォントだけなので、切り出さずに、notofonts/noto-cjk が配る静的な Bold の OTF を使う。CID-keyed の CFF だが、sfnt で読めることを本物の WASM で確かめた）
  - いずれも SIL OFL 1.1。フォントと一緒に OFL.txt を置く。M PLUS Rounded 1c は google/fonts の該当ディレクトリに OFL.txt が無いので、フォントの name テーブル（ID 0）の著作権表示と OFL 1.1 の標準の本文を使う。生成物（STL/3MF）には OFL はかからない。
  - どれも中身を変えずに配る（出どころと SHA-256 は[同梱しているフォント](fonts.md)）。サブセット化するなら改変にあたる。Noto Sans JP の Reserved Font Name は「Source」で名前に含まれないので改名は不要。Zen Maru Gothic と M PLUS Rounded 1c には Reserved Font Name がない。
  - 選ばれたときだけ取得してキャッシュするので、他のフォントは初回表示の重さに影響しない。既定フォントも、文字を入れるまで読み込まない（§8）。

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
- （2026-12-24 追記）**3MF の zip は、標準の `archive/zip` を使わず、無圧縮のものを自前で書いた**（`adapter/threemf`）。`archive/zip` で圧縮すると `core.wasm` が 600 KB から 777 KB になる（Mac の TinyGo 0.42.0）。無圧縮なので、穴が 2 つのロゴ（三角形 1,668 枚）の 3MF は 97 KB で、STL の 83 KB より少し大きい。

## 6. 配信構成

- Vite＋Vue＋`@cloudflare/vite-plugin`。SPA なので Static Assets の SPA のフォールバック（未定義のパスには index.html を返す）を有効にする。
- Static Assets へのリクエストは無料かつ無制限で、ファイルは 1 つ 25 MiB まで。WASM とフォントはそのまま置ける。
- 後で API（共有リンク・OGP）を足すときは API 用の Worker（`syumai/workers-go`）を使い、API（`/api/*`）を API 用の Worker に通し、残りは静的アセットのままにする（共有リンクのパスの扱いは §8 の未決）。
  - `/api/*` へのリクエストは API 用の Worker が動くので Workers のリクエストとして数えられる（Paid は課金、Free は日ごとの上限あり。超えたときの挙動は §8 の未決）。
- モノレポ構成案: `core/`（Go）、`web/`（Vue）、`worker/`（後で workers-go）。のちに `apps/web`・`packages/core` に移し、workers-go の API は `apps/api` に置くことにした（README の「構成」）。

## 7. JS↔WASM の受け渡し

- WASM は **Web Worker** の中で動かし、UI を止めない。
- 入口は `generate(paramsJSON, logoBytes)` のような 1 関数。パラメータは JSON、ロゴ（SVG か PNG）とフォントはバイト列。JPG と大きい PNG は、画面で PNG に直してから渡す（§3）。どれも `Uint8Array`（`js.CopyBytesToGo`）で渡す。
- フォントは読み込み時に 1 回だけ Go 側に渡してキャッシュする（生成のたびにフォント全体をコピーしない）。
- プレビュー用にはパーツごとの頂点配列（`Float32Array`）を返して three.js の `BufferGeometry` に直接渡す。STL / 3MF はダウンロード時に生成し、色替えの G-code の行は生成の結果に付けて返す。結果は Transferable で Web Worker からメインスレッドに渡す。

## 8. 実装時の注意

- TinyGo 0.42 以前の wasm では recover が効かない（0.42.0 で確認）。0.43.0 で WebAssembly でも panic の recover に対応した（リリースノート）。CI の TinyGo は 0.42.0 に固定している（§1 の再計測と、下の recover・スタック溢れの挙動を確かめた版）。上げるときはこれらを確かめ直す。方針は版によらず次のとおり。
  - 入力の検証で panic を起こさない。正しさを recover に頼らない（TinyGo では効かず、標準 Go のテストでは検出できない）。
  - 入口の `wasmapi.Recover` は、標準 Go のビルドで panic を error に変え、Go のランタイムを止めないためだけに置いている。
  - panic の検知: TinyGo では、呼び出しが例外（RuntimeError）を投げ、`go.exited` は false のまま。panic のあとも同じインスタンスが呼び出しに答え続ける（状態が壊れている可能性がある）ので作り直す。スタック溢れのあとの挙動は一定しない（以後答え続ける／一部の呼び出しだけ失敗する／すべて失敗する／溢れた呼び出し自体が戻らない）。どれでも作り直し、戻らない場合はタイムアウトで検知する。
  - 標準 Go では、入口の `wasmapi.Recover` が panic を `{error: "generate: internal error: …"}` として返し、`go.exited` は false のまま。recover の外で panic したときは、呼び出しが例外を投げずに戻り値 undefined で戻り、`go.exited` が true になる（以後の呼び出しは「Go program has already exited」）。戻り値を読む前に `go.exited` を見る。例外での検知は TinyGo の挙動に頼っているので、標準 Go のビルドでは `generate: internal error:` の接頭辞と `go.exited` も見る。
- 生成の呼び出しは Web Worker 内で try/catch し、入力エラーと panic（例外）を別の種類（例 `{kind: "panic"}`）にして postMessage で返す。入力エラーは戻り値で返すので、それ以外の例外（RuntimeError、RangeError など）はすべて panic として扱う。`error` が `generate: internal error:` で始まるときと `go.exited` が true のときも panic として扱う。生成ごとにタイムアウトを設ける（無限ループや極端に遅い入力）。
  - タイムアウトは Web Worker が処理を始めた時点から数える。Web Worker は生成を始める直前に `{kind: "started"}` を postMessage し、メインスレッドはそれを受けてからタイマーを張る（Web Worker の中のタイマーは同期の WASM 呼び出しの間は発火しない）。
  - まだ始まっていない生成の要求は 1 件だけ持ち、新しい要求で上書きする。書き出しの要求は別に 1 件持ち、上書きせず、未着手の生成より先に送る。新しい要求が来ても、実行中の要求は terminate しない（タイムアウトのときだけ止める）。
  - メインスレッドは、生成中の panic・タイムアウト・Web Worker のエラーと、要求や応答の受け渡しの失敗のとき、Web Worker を terminate して作り直し、フォントを渡し直す。要求を終えたあとに WASM のメモリが上限を超えていたときも作り直す（[構成と依存の向き](architecture.md)の「画面」）。入力エラーそのものでは作り直さない。
  - 作り直したあと、同じ入力を自動で送り直さない（同じ panic やタイムアウトを繰り返す）。未着手の新しい要求があれば、それは送る（落ちた入力と同じ内容なら送らない）。
- TinyGo では `js.FuncOf` の中の再帰が溢れやすい。既定のスタックは 64 KiB（`targets/wasm.json` の `default-stack-size`）で、深さはおよそ 64 KiB ÷ 1 段の使用量（0.42.0 で 16 B/段なら約 4000 段、260 B/段なら約 250 段）。標準 Go では数千段でも通る。TinyGo のスタックより先にエンジンのスタックが尽きると RangeError になる（深さはブラウザごとに違う）。再帰を避けるか `-stack-size` を指定し（`-stack-size` はエンジンのスタックの RangeError には効かない）、TinyGo のビルド物でも深い入力を試す。
- TinyGo 0.42.0 の wasm では、使用中のメモリを GC が回収し、エラーにならずに形が壊れることがある（[tinygo-org/tinygo#7260](https://github.com/tinygo-org/tinygo/issues/7260)、未解決）。GC に見せる参照の置き場所はリンクの前に決まるが、リンク時（ThinLTO）のインライン化で変数が WASM のローカルにしか残らなくなり、`append` の途中の GC で古い配列が回収される。円が 300 個ほどの SVG でまれに起きた。
  - `make wasm` は、リンク時のインライン化を `-mllvm -opt-disable=inline` で止める。リンカーのキャッシュの鍵に `-mllvm` は入らず、手元では前のビルドの中身が使われるので、鍵を変える `--lto-CGO3` も渡す（フラグを変えるときは、キャッシュを空にしたビルドとも比べる）。
  - 最初に壊れたのは、外の変数を `append` で書き換えるクロージャだった。点の多い処理ではこの形を避け、引数と戻り値で受け渡す。
  - TinyGo を上げるときは、`make wasm-std wasm-gc check-gc` が通ることに加えて、`tools/cmd/wasmtool/build.go` の `linkFlags` を外して TinyGo のキャッシュを空にすると見張りが落ちることを確かめる（[開発](development.md)）。外しても落ちなければ、#7260 が直ったか、インライン化の判断が変わって見張りが壊れる形でなくなったかのどちらかなので、#7260 を見て、直っていればフラグと見張りを外し、直っていなければ見張りを壊れる形に作り直す。
- TinyGo と標準 Go の wasm_exec.js は互換がない（取り違えると読み込みで落ちる）。CI では TinyGo のビルド物を同じ版の wasm_exec.js で Node 上で動かして確かめる。
- Web Worker から返す `Float32Array` は WASM のメモリのビューを transfer しない（コピーしてから渡す）。
- ブラウザ（特にモバイル）の Web Worker でもメモリを計測する（WASM のメモリは縮まない）。
- SPA のフォールバックがあると、存在しないアセット（デプロイで消えた古い版のフォントや WASM）へのリクエストに期待と違う応答が返りうる。API 用の Worker の有無にかかわらず、フォントと WASM は Content-Type かマジックバイトで確かめる。
  - API 用の Worker がないあいだは、200 で index.html が返る。
- （未決）API 用の Worker を足したとき、アセットにないリクエストや共有リンク（OGP）のパスが API 用の Worker に渡るか SPA のフォールバックになるかは、公式ドキュメントの図と本文で説明が食い違う（`run_worker_first` を配列で指定したときのナビゲーション判定。https://developers.cloudflare.com/workers/static-assets/routing/single-page-application/ の「Advanced routing control」の本文と、ルーティングの判定の図）。API 用の Worker を足す PR で実際のデプロイで確かめて決める。Free の日ごとの上限を超えたときの挙動（429・Error 1027、fail-open なら API 用の Worker を飛ばす）も合わせて確かめる。共有リンクは、人が開いたときはアプリが起動し、クローラーにはページごとのメタタグ付きの HTML が返るようにする。確かめるときは、ブラウザで開く場合、ページからの fetch でアセットにないフォントや WASM を取る場合（`Sec-Fetch-Mode: cors`）、`Sec-Fetch-Mode` を付けない取得（クローラー相当）の 3 つで見る。
- フォントと WASM の取得失敗（オフライン・途中で切れる・404・SPA のフォールバックの index.html が返る）と Web Worker の初期化の失敗を UI に出す。初期化の失敗は Web Worker 側から postMessage で返すか、タイムアウトを設ける。フォントのファイル名に版を入れ、古いキャッシュが残らないようにする。
- 持ち込みフォント: 可変フォントは fvar の既定インスタンスのウェイトになる（Bold とは限らない）。TTC は別の読み方が要る。WOFF / WOFF2 は読めない。sfnt が読み込みで弾く TTF/OTF もある（unsupported cmap encodings、invalid kern table、invalid head table を macOS の同梱フォントで確認）。読み込みの失敗を UI に出す。
- 持ち込みフォントに限らず、字形のない文字（絵文字・外字など）は sfnt で .notdef（豆腐の箱。空のフォントもある）になる。`GlyphIndex` が 0 を返すことで見分け、押し出さずに省いて警告する（`text_missing_glyphs`）。
- 初めの文字は空にし、フォントは、空白でも目に見えない文字でもない文字が入ったときに読み込む（決定 2026-12-25）。
- SVG の非対応要素（`<style>` の class、stroke だけの線、画像を指すもの以外の `<use>`、`clipPath`、`<text>`、埋め込んだ PNG でない `<image>`）は黙って落とさず警告する。viewBox で切り取ったあとに面積が残らなければ、エラーにせず土台だけを返して警告する（viewBox の外に置いた図形は、fill-rule の適用後は面積があっても切り取ると 0 になる）。一部だけはみ出した図形は viewBox で切り取り、警告しない（SVG の見た目どおりなので）。
- 画像も、2 色以上か濃淡があって 1 色につぶれるときと、濃い所が細かすぎて土台だけになるときは、黙って落とさず警告する。
- SVG の白い塗りは盛り上げず、土台の色として扱う。全面に白い背景を敷いた SVG が 1 枚の四角に盛り上がるのを避けるため。白だけのロゴは、これまでどおり全部を盛り上げる。白でない塗りが viewBox の外にしかないときも、見えるのは白だけなので白を盛り上げる。
  - 不透明度（`fill-opacity`・自身と親の `opacity`・色のアルファの積）が 0.5 未満の白は、つややハイライトとみなして下を切り抜かない。
  - 白かどうかは 16 進・色の名前・`rgb()`・`hsl()`・`color()` の sRGB と display-p3 で見る。`lab()`・`oklch()`・`hwb()` などで書いた白は、白と判定せずに盛り上げる。
- 実機確認は A1 mini（Mac の Bambu Studio）だけ。単色機での 2 パーツ 3MF の扱いと、他のスライサーは未確認。
- 色替えを層の高さで入れるときは、（土台の厚み − 初層の高さ）が積層ピッチで割り切れる必要がある（例: 初層 0.2 mm・ピッチ 0.2 mm・土台 2.6 mm なら 2 層目以降が 12 層）。判定の前に、積層ピッチ > 0 と土台 ≥ 初層を確かめる（ピッチ 0 は 0 除算で panic し、土台が初層より薄いと負の余りで、誤った警告にも誤った通過にもなる。初層 0.2 mm・ピッチ 0.2 mm で土台 0 は割り切れると判定される）。浮動小数点の剰余では誤判定する（2.6−0.2 を 0.2 で割った余りが 0 にならない）ので、それぞれを四捨五入（`math.Round(v*1000)`）で µm の整数にしてから引き算・剰余を取る（切り捨てでは 2.01 が 2009 になる）。
- ベッドサイズ（A1 mini は 180×180 mm）を超えるときは警告する。
- 多色ではプライムタワーの置き場所も要るが、3MF の配置では空けず、画面で自動レイアウトを案内する。Mac の Bambu Studio（A1 mini）で 170×100 mm の 3MF を開くと、書いた位置によらず中央に置かれ、「プライムタワーが近すぎる」と出る。A キー（自動レイアウト）を押すとプレートが 90 度回って離れ、通知が消えた（2026-12-24 確認）。ほかの大きさは未確認。
