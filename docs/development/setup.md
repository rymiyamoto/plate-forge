# 開発

## 準備

Linux か macOS（x64・arm64）と、次の 2 つが必要。ほかのツールは mise が入れる。

- [mise](https://mise.jdx.dev/) 2026.11.15 以上
- GNU Make

```sh
mise trust          # 初回だけ。mise.toml を読んでから実行する
mise install        # mise.toml のツールを、mise.lock の sha256 と照合して入れる
lefthook install    # 初回だけ。commit・push の前の検査を入れる
make web-install    # web の依存を入れる
```

- シェルで mise を有効にする（`mise activate`）か、`mise exec -- make dev`・`mise exec -- git commit` のように付けて実行する。どちらもしないと、PATH にある別のバージョンのツールが使われる
- mise.toml・mise.lock が変わったら `mise install` を再実行する
- workflow の `uses:` を変えるときは、gh と拡張（`gh extension install github/gh-actions-lock`）も必要

mise の設定ファイルからはコマンドを実行できる。`mise trust` の許可はディレクトリ単位で残り、あとで内容が変わっても確認されない。
ほかの人の変更を取り込むときは、mise.toml・mise.lock と、追加された mise の設定ファイルの内容を確認する。
`~/.config/mise/config.toml` の `[settings]` に `paranoid = true` を書くと、変わるたびに確認される。

## make のターゲット

リポジトリのルートで実行する（別の場所からは `make -C <repo>`）。

```sh
# 画面
make dev              # 依存が古ければ入れ直し、開発サーバーを http://localhost:5173/ で起動する
make build            # 配信用のビルド（apps/web/.cloudflare/output）
make web-preview      # 配信用のビルドを Workers のランタイムで開く

# 公開（docs/deploy/）
make deploy-check     # ビルドし、何も送信せずに公開の設定を確認する（認証は不要）
make deploy           # ビルドして公開する。普段は main にマージすると Web deploy が公開する

# 検査
make lint             # Go の整形チェック・vet・golangci-lint（fmt・vet・golangci）
make go-build test    # Go のビルドとテスト
make govulncheck      # Go の既知の脆弱性（ネット接続が必要。CI では毎週も実行する）
make web-fmt-check web-lint web-typecheck web-test
make web-fmt          # web を整形する
make ci-lint          # workflow とシェル（actionlint・shellcheck・sh-fmt-check・zizmor）
make sh-fmt           # シェルを整形する
make lychee           # .md のリンク切れ（リポジトリ内のファイルと見出しだけ）
make renovate-check   # renovate.json の検査（ネット接続が必要）
GITHUB_AUTH_TOKEN="$(gh auth token)" make scorecard   # 本家の main と GitHub の設定の点検（OpenSSF Scorecard）

# WASM
make wasm smoke wasm-size            # TinyGo でビルドし、呼び出し口と大きさを確認する
make wasm-std smoke-std              # 標準の Go でビルドし、呼び出し口を確認する
make wasm-std wasm-gc check-gc       # 使用中のメモリが GC に回収されて形が壊れないかを確認する

# 時間のかかるもの
make web-e2e-install web-e2e         # e2e（web-e2e-install は初回と Playwright を上げたとき）
make mutation                        # Go のミューテーションテスト
make mutation-diff MUTATION_BASE=main
make web-mutation                    # web のミューテーションテスト
make web-mutation-diff MUTATION_BASE=main
                                     # どれも MUTATION_SHARD=1/6 のように付けると、分割した 1 シャード分だけを実行する

# 後片付け
make clean web-clean                 # WASM の成果物と、web の成果物・テストの結果を消す
make worktree-clean-check            # 片付けられる worktree と、残す理由を表示する（何も消さない）
make worktree-clean                  # マージ済みの worktree とブランチを消す
```

- 開発サーバーは IPv6 の `::1` だけで待ち受けるので、`127.0.0.1` では開けない
- 画面用の WASM だけを消すときは `make clean WASM_DIR=apps/web/public/wasm`。`WASM_DIR` は環境変数では渡せない

## commit と push の前の検査

`lefthook.yml` が Makefile のターゲットを実行する。

- commit の前: 変更した側（Go か web）の整形チェックと、web の lint。`.github` かシェルを変えたら `make ci-lint`、`.md` を変えたら `make lychee`
- push の前: Go の vet・lint・テストと、`make ci-lint`・`make lychee`、web の型検査・テストを毎回すべて実行する
- コミットの 1 行目と push 先のブランチ名が[決まり](conventions.md#pr-の形)に合うかも、commit と push のたびにチェックする
- commit に入れていない変更も含めて、作業ツリー全体を対象にする
- ミューテーション・e2e・WASM は CI だけで実行する

## マージ済みの worktree の片付け

push のたびに、lefthook の pre-push がほかの検査と並べて、マージ済みの worktree とそのブランチを消す。
CI では動かない。片付けに失敗しても、30 秒で終わらなくても、push は止めない。
post-checkout で動かさないのは、他人のブランチを取り出しただけで、そのブランチの `lefthook.yml` のコマンドが動いてしまうため。
すぐに消したいときや結果を見たいときは `make worktree-clean` を実行する。gh のログインが必要。

消すのは、次をすべて満たす worktree だけ。最初の checkout と、実行している worktree は消さない。

- ブランチを指していて、そのブランチのマージ済みの PR の最後のコミットが HEAD と同じ。同じブランチ名で開いている PR が無い
- 変更も、追跡していないファイルも無い。git が無視するファイルは、`node_modules` やビルドの成果物など作り直せるものだけ（一覧は `tools/cmd/worktrees/inspect.go`）。`.dev.vars` や `.env` があれば残す
- lock されておらず、rebase や merge の途中でもない
- 最後に git を使ってから 24 時間以上たっている。数えるのは add・commit・switch・fetch など git dir に書く操作で、`git status` や `git log` など見るだけの操作は数えないことがある
- 中（下のディレクトリも含む）をカレントディレクトリにしているプロセスが無い。`lsof` で調べ、使えなければ何も消さない。見えるのは自分の利用者のプロセスだけで、root などほかの利用者のものは見落とす

消したくない worktree は `git worktree lock <パス>` で残す。エディターで開いているだけのものは、24 時間以上 git を使わないと消えることがある。

消したものは、パス・ブランチ・コミット・PR の番号が `$(git rev-parse --git-common-dir)/worktree-clean.log` に残る。片付けの途中の失敗もここに書く。自動で動いたときに、go が動かない・ツールのビルドに失敗したなどで始められなかったことは、どこにも残らない。
`git worktree add -b <ブランチ> <パス> <コミット>` で戻せる。コミットが手元に無ければ、先に `git fetch origin pull/<番号>/head` を実行する。無視していたファイルと、reflog だけに残っていたコミットは戻らない。

## PR の CI

`PR check`（`.github/workflows/pr-check.yml`）が、変更したファイルに関係する検査だけを呼び出す。最後の `All checks passed` は、呼び出した検査が 1 つでも通らなければ失敗する。
失敗した job を再実行すると、`All checks passed` も自動でやり直される。

PR の向け先（base）を替えても `PR check` は実行し直されず、前の向け先との差分で選んだ検査の結果が残る。再実行も最初と同じマージコミットを使うので、替えたら新しい向け先を取り込んで push する。

次のものは `PR check` に含まない。

- `Pins verify`: ツールと action のバージョンの固定を確認する。どの PR でも動く
- `PR lint`: タイトル・ブランチ名・コミットの 1 行目を見る。fork・Dependabot・Renovate からの PR では飛ばす。タイトルを直すと自動で再実行される
- `PR label`: ラベルを付けるだけで検査ではないので、失敗してもマージを止めない
- `Web preview`・`Web preview cleanup`: 失敗してもマージを止めない（[PR のプレビュー](../deploy/deploy.md#pr-のプレビュー)）
- CodeQL: GitHub の既定の設定で動く

### 検査を足す

1. `<名前>.yml` の `on:` に `workflow_call:` を書き、`pull_request:` は書かない。`concurrency` は既存の workflow をまねて、group を `<名前>-` で始めて `github.ref` を入れ、PR では `cancel-in-progress` を有効にする
2. `pr-check.yml` に足す。場所は、`changes` の `outputs` と `PATHS`（検査を実行するパス）、検査を呼び出す job、`result` の `needs` の 4 つ
3. main への push でも `paths` で絞って実行するなら、`push` の `paths` を `PATHS` とそろえる

足し忘れや、`push` の `paths` との食い違いがあると、`Verify mise pins` が失敗する。main への push で動かない検査は比べる相手がないので、主なパス（`tools/cmd/check-mise-versions/prcheck.go` の `mainPaths`）が抜けたときだけ失敗する。

## npm の install スクリプト

承認していないスクリプトがあると `make web-install` が止まる。変更の内容を確認してから承認する。

```sh
npm ci --prefix ./apps/web --ignore-scripts
npm approve-scripts --prefix ./apps/web <pkg>
make web-install
```

## e2e

`make web-e2e` は配信用のビルドを作り直し、本物のコアを使って画面をテストする（`apps/web/e2e`、Playwright）。

| project | 使うもの | 対象 |
| --- | --- | --- |
| `chromium` | Chromium | すべて。指の操作は、スマホサイズの画面でテストする |
| `iphone` | WebKit（iPhone の画面サイズとタッチ操作） | 主な流れ（`phone.spec.ts`）と、数字を選ぶシート（`touch.spec.ts`） |

- 片方だけを実行するときは `E2E_PROJECT=iphone make web-e2e`。CI は 2 つの job に分けて並列に実行する
- 指で回す・広げる・はじく操作は、実際の指の動きを再現できる Chromium だけでテストする（`finger.spec.ts`）
- 本物の iPhone ではないので、画面下から出るキーボードや、Safari の伸び縮みするツールバーは確認できない
- 127.0.0.1 の 4319 番ポートを使う。ほかと重なるときは `E2E_PORT=4400 make web-e2e`
- Linux で OS のライブラリが足りなければ `cd apps/web && npx playwright install-deps chromium webkit`（sudo を使う）
- 失敗したときの結果は `apps/web/playwright-report/` と `apps/web/test-results/` に残る。CI では artifact の `playwright-report-<project>` に保存される

## ミューテーションテスト

Go は gomu（`tools/cmd/mutation`）、web は Stryker（`apps/web/scripts/web-mutation.ts`）で実行する。しきい値と、ファイルを対象から外すときの決まりは[決まり](conventions.md#テスト)にある。

- CI では、PR のときは差分だけ、毎日の定期実行（Go は 03:00、web は 03:30 JST）では全体を対象にする。どちらも複数シャードに分け、最後の summary が、対象に漏れや重複がないかをチェックする
- 差分版はコミット済みの変更だけを対象にする
- Go の差分版は変更した Go のコードだけを対象にするので、テストだけを弱めた変更は見逃す。web の差分版は、モジュールの読み込み時に動くコードの変異をスコアに数えない。どちらも毎日の全体実行で見つける
- `mutation-ignore-reviewed` のラベルは、付けても外しても自動では再実行されない。付けたら、失敗した `Go mutation` の job を再実行する。外したときは、次の push か再実行まで確認し直されない
- PR では前回の結果を使い回す。push で取り消された回の結果は残らない
- gomu は一時ディレクトリに入れて動かすので、`TMPDIR` が noexec なら別の場所を指定する
