# 公開の準備

[公開](deploy.md)の前に、1 回だけ行う準備。トークンが漏れて作り直すときは、先に[トークンが漏れたとき](token-leak.md)を読む。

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

## プレビューの準備

1 回だけ行う。4 の secret は、`Web preview` が main に入ってから入れる。プレビューの公開には main の設定とスクリプトを使うので、それまでは失敗するため。

1. [初回の準備](#初回の準備)の 1 と同じ手順で、Worker name を `plate-forge-preview` にしてサンプルの Worker を作る。独自ドメインは付けない
2. その Worker の「ドメイン」のタブ > Worker URL で、Preview をオンにする
3. [初回の準備](#初回の準備)の 4 と同じ手順で、トークンをもう 1 つ作る。「指定された Workers」では `plate-forge-preview` だけを選ぶ。本番のトークンは使い回さない
4. GitHub の Settings > Environments で `preview` を開き（なければ New environment で作る）、Environment secrets に `CLOUDFLARE_API_TOKEN`（3 のトークン）と `CLOUDFLARE_ACCOUNT_ID`（本番と同じ ID）を入れる。Deployment branches は制限しない（PR の job は main で動かないため）
