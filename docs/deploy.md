# 公開

Cloudflare Workers の静的アセットとして <https://plate-forge.pandam.dev/> で公開する。
main にマージすると、GitHub Actions の `Web deploy` が、テストが通ったあとに自動で公開する。

## 初回の準備

上から順に 1 回だけ行う。`production` を作る前に `Web deploy` が動くと、GitHub がブランチ制限のない `production` を作ってしまう。準備が終わるまで、手動で実行せず、main へのマージもしない。

1. 空の Worker を作る。4 で作るトークンでは、Worker を新規作成できないため
   1. [Cloudflare のダッシュボード](https://dash.cloudflare.com/)の Workers & Pages で、Create application を選ぶ
   2. Start with Hello World! の Get started を選び、「Deploy Hello World」の画面で Worker name を `plate-forge` にして「デプロイ」を押す。「Cloudflare Accessで保護」はオフのままにする
2. 独自ドメインを付ける。作った Worker の「ドメイン」のタブ >「ドメインを追加」で、サブドメインの欄に `plate-forge` を入れ（後ろに `.pandam.dev` が付く）、有効化対象を「本番」にして追加する
   - DNS レコードと証明書は Cloudflare が作る。同じ名前の CNAME レコードがあると付けられない
   - 最初の公開までは、サンプルの画面がこの URL と `workers.dev` の URL で誰にでも見える
3. アカウント ID を控える。Workers & Pages の Account Details にある Account ID のコピーボタンを押す
4. この Worker だけを変更できるトークンを作る
   1. [アカウント API トークンの画面](https://dash.cloudflare.com/?to=/:account/settings/api-tokens)を開き、トークンの作成に進む。Cloudflare のアカウントが複数あると、先にアカウントを選ぶ画面が出る
   2. 権限ポリシーで「最初から作成」を選ぶ。「Edit Cloudflare Workers」のテンプレートは、ほかの Worker も変更できるので使わない
   3. 範囲を「指定された Workers」にして `plate-forge` を選び、Developer Platform の Individual Workers で「Editor」だけにチェックを入れる
   4. 「トークンの有効期限」で期限を選ぶ。期限が来たら作り直し、5 の secret を入れ替える
   5. クライアント IP アドレス フィルタリングは空のままにする（GitHub Actions の IP は固定されないため）
   6. 「トークンを確認」、「トークンを作成」の順に押し、値をコピーする。値は一度しか出ない
5. GitHub の Settings > Environments で、New environment から `production` を作る
   1. Deployment branches で Selected branches and tags を選び、Add deployment branch or tag rule で、Branch の `main` だけを追加する
   2. Environment secrets の Add environment secret で、`CLOUDFLARE_API_TOKEN`（4 のトークン）と `CLOUDFLARE_ACCOUNT_ID`（3 の ID）を入れる。リポジトリの secret には入れない（PR の CI からも読めるようになるため）
6. Worker の Settings > Builds で、Git リポジトリを連携しない。連携すると、Cloudflare 側からも公開される。連携済みなら Disconnect を選ぶ

ドメインを変えるときもダッシュボードで変え、`cloudflare.config.ts` には書かない。書くと、トークンに `pandam.dev` のゾーンの権限（Workers Routes）も必要になるため。

## 公開する

main へのマージで、公開する内容が変わる可能性があるときだけ自動で実行される（対象のパスは `web-deploy.yml` の `paths`）。

1. 自分より新しい run が先に終わっていないかを確認する。終わっていたら、古い内容に戻さないように止まる
2. マージしたコミット（手動で実行したときは、その時点の main の最新）で `Web test`・`Web e2e`・`Go test` を実行する
3. すべて通ったら、同じコミットを公開する。1 つでも失敗するか取り消されると公開せず、前のバージョンが公開されたままになる

テストを待つので、公開まで 5 分ほどかかる。lint とミューテーションテストは待たない。
テストが落ちたら、修正の PR をマージする。直したファイルが `paths` に当たらず `Web deploy` が動かないときや、原因がコードでないときは、手動で新しく実行する。
マージが続くと、実行中の run は最後まで動き、待っている古い run は取り消されて、次の run が動く。
「新しい run が先に終わっている」で止まったら、待っている run がなければ、手動で新しく実行する。

初回、失敗したとき、`force` を付けるときは、手動で実行する。

- 画面: Actions > Web deploy > Run workflow で、ブランチを main のままにして Run workflow を押す。main 以外を選ぶと、何もせずに終わる
- コマンド: `gh workflow run web-deploy.yml`

手動で実行しても、公開はテストが通ってからになる。
やり直すときも、Run workflow で新しく実行する。Re-run は、前の `force`・コミット・workflow の定義を引き継ぐので、公開の前に止まる。
`Deploy` が失敗しても、公開は済んでいることがある（最後の `workers.dev` の設定だけ失敗したときなど）。Worker の Deployments で確認する。

次のときは、上書きの前に `Deploy` が止まる。ログを見て、上書きしてよければ、`force` を付けて新しく実行する（`gh workflow run web-deploy.yml -f force=true`）。普段は付けない。

- 最後のデプロイがダッシュボードからで、設定がリポジトリと食い違う（初回は止まる。比べる相手はサンプルの Worker なので、表示される差分はすべて上書きしてよい）
- 最後の更新が script API から
- トラフィックを複数のバージョンに分けている

最後のデプロイが `Web deploy` なら、ダッシュボードで変えた設定は、止まらずに上書きされることがある。Worker の設定は、ドメイン以外はリポジトリで変える。

手元の `make deploy-check` は、認証なしで、何も送信せずに設定とビルドを確認する。PR の CI でも同じものを実行する。
`make deploy` は手元のコードをそのまま公開するので、普段は使わない。

## PR のプレビュー

画面が変わる可能性のある PR では、`Web preview` がプレビューを公開し、URL を PR のコメントに書く。push のたびに、同じ URL の内容とコメントを更新する。
URL は `https://pr-<番号>-plate-forge-preview.<サブドメイン>.workers.dev` で、誰でも開ける。

- 本番とは別の Worker `plate-forge-preview` に、[Previews](https://developers.cloudflare.com/workers/previews/) として公開する。Worker の名前は `cloudflare.config.ts` で切り替える
- トークンを使う job では、PR のコードも依存も実行しない。cf と設定は main のものを使い、PR からはビルドしたファイルだけを受け取る。cf のバージョンや `cloudflare.config.ts` の変更は、マージするまでプレビューに反映されない
- fork と Dependabot の PR では公開しない（secret が渡らないため）
- `All checks passed` は結果を見ないので、失敗してもマージできる。secret がなければ、案内だけ表示して成功で終わる
- 公開と削除は PR ごとに順番に実行し、どちらも、その時点の PR の状態に合うときだけ反映する。古い run を Re-run しても、新しい内容が古い内容に戻ることはなく、開いている PR のプレビューも消えない
- PR を閉じると、`Web preview cleanup` がすぐにプレビューを消し、コメントも削除済みに変える
- main と衝突したまま閉じた PR では GitHub が workflow を動かさないので、1 日 1 回の定期実行で消す。すぐ消すなら、Actions > Web preview cleanup > Run workflow で実行する
- リポジトリに 60 日動きがないと、GitHub が `Web preview cleanup` 全体を止める（PR を閉じたときの削除と Run workflow も止まる）。Actions の画面で有効に戻す
- プレビューが 100 個（無料プラン）を超えると、最後の公開が古いものから Cloudflare に消される

### プレビューの準備

1 回だけ行う。4 の secret は、`Web preview` が main に入ってから入れる。公開には main の設定とスクリプトを使うので、それまでは失敗するため。

1. [初回の準備](#初回の準備)の 1 と同じ手順で、Worker name を `plate-forge-preview` にしてサンプルの Worker を作る。独自ドメインは付けない
2. その Worker の「ドメイン」のタブ > Worker URL で、Preview をオンにする
3. [初回の準備](#初回の準備)の 4 と同じ手順で、トークンをもう 1 つ作る。「指定された Workers」では `plate-forge-preview` だけを選ぶ。本番のトークンは使い回さない
4. GitHub の Settings > Environments で `preview` を開き（なければ New environment で作る）、Environment secrets に `CLOUDFLARE_API_TOKEN`（3 のトークン）と `CLOUDFLARE_ACCOUNT_ID`（本番と同じ ID）を入れる。Deployment branches は制限しない（PR の job は main で動かないため）

## 公開後の確認

```sh
url=https://plate-forge.pandam.dev
curl -sSI "$url/"
curl -sSI "$url/wasm/core.wasm"
curl -sSI "$url/fonts/NotoSansJP-Bold-2.004.otf"
```

- すべてに `content-security-policy`・`x-content-type-options: nosniff`・`referrer-policy` が付く（中身は `apps/web/public/_headers`）
- `core.wasm` の `content-type` が `application/wasm`
- フォントの `cache-control` が `public, max-age=31536000, immutable`
- ヘルプの一番下の「更新」のコミットが、公開したコミットと同じ
- ブラウザでロゴを入れ、STL を保存できる
- iPhone の実機で、画面が崩れず、ファイルを保存できる
- Worker の「ドメイン」のタブの Worker URL で、`workers.dev` の本番とプレビューがどちらもオフになっている

## 前のバージョンに戻す

Rollback だけでは、次のマージでまた main の内容が公開される。main も戻す。

1. 急ぐときは、先に Rollback で戻す。その前に、`Web deploy` の run を止める（あとから上書きされるため）。待機中とテスト中のものは取り消し、公開の job（`Web deploy`）まで進んだものは終わるのを待つ。Workers & Pages で `plate-forge` を選び、Deployments で、戻したいバージョンの右の三点メニューから Rollback を選ぶ
2. 原因になった変更を revert する PR を出してマージする。マージすると、テストが通ったあとに、戻した内容が自動で公開される。それまでは、ほかの PR をマージしない
3. `Deploy` が上書きの前に止まったら、[公開する](#公開する)のとおり `force` を付けて実行する

## トークンが漏れたとき

先に、漏れたのがどちらかを確認する。secret の名前は同じ `CLOUDFLARE_API_TOKEN` で、environment だけが違う。

- 本番（`production`、`plate-forge` を変更できる）: 下の手順
- プレビュー（`preview`、`plate-forge-preview` だけを変更できる）: [プレビューのトークン](#プレビューのトークン)
- どちらか分からないとき、または原因が main の依存（cf など）のとき: 両方。どちらの公開も main の依存にトークンを渡すため。先に両方のトークンを失効させる

1. ダッシュボードのアカウント API トークンの画面で、そのトークンを削除し、失効させる
2. `production` の `CLOUDFLARE_API_TOKEN` を消す（`gh secret delete CLOUDFLARE_API_TOKEN --env production`）。入れ直すまで、公開の job は依存を入れる前に止まる（テストの job は動くが、このトークンは渡らない）
3. Worker の Deployments を、漏れた頃までさかのぼって確認する（あとのマージで上書きされ、最新には出ないことがある）。公開中のバージョンが、覚えのない公開か、疑わしい依存でビルドした公開なら、該当する最初の公開より前のバージョンに Rollback する（このトークンは不要）
4. 漏れた原因を調べて取り除く。依存が原因なら、main から取り除くまで新しいトークンを入れない（次の公開でまた漏れるため）。公開中のバージョンがその依存でビルドしたものなら、3 のとおりに戻す
5. [初回の準備](#初回の準備)の 4 のとおりに作り直し、`production` に入れる
   - コマンドなら `gh secret set CLOUDFLARE_API_TOKEN --env production`。値は、入力を求められてから貼り付ける（引数に書くと、シェルの履歴に残る）
6. Rollback したか、入れ直す前のマージで `Web deploy` が失敗していたら、Run workflow で新しく実行し、main の内容にする。上書きの前に止まったら `force` を付けて、もう一度新しく実行する

### プレビューのトークン

漏れたのがこのトークンだけと分かっているときは、本番の secret・公開・バージョンはそのままにする。

1. ダッシュボードのアカウント API トークンの画面で、`plate-forge-preview` のトークンを削除し、失効させる
2. `gh secret delete CLOUDFLARE_API_TOKEN --env preview` で消す。`--env production` にすると、本番の公開が止まる。入れ直すまで、プレビューの公開と削除は何もせずに成功で終わる
3. ダッシュボードの `plate-forge-preview` を元に戻す
   - Deployments に、最初に作ったサンプルのほかに覚えのないバージョンがあれば、サンプルのバージョンに Rollback する（Worker の本体の URL で公開されているため）
   - 「ドメイン」のタブに覚えのない変更があれば、[プレビューの準備](#プレビューの準備)のとおりに戻す
   - プレビューは区別せずにすべて消す。開いている PR のものも上書きされている可能性があるため
4. 漏れた原因を調べて取り除く。依存が原因なら、本番のトークンも漏れているので、[本番の手順](#トークンが漏れたとき)も行う。main から取り除くまで、新しいトークンは入れない
5. [プレビューの準備](#プレビューの準備)の 3 のとおりに作り直し、`gh secret set CLOUDFLARE_API_TOKEN --env preview` で入れる。値は、入力を求められてから貼り付ける
6. プレビューが必要な PR は、main を取り込んで push する。依存が原因でなければ、`Web preview` の Re-run all jobs でもよい（Re-run は最初の実行と同じコミットをビルドするので、取り除く前の依存に戻る。最初の実行から 30 日まで）
