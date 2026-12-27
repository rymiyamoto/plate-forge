# 公開

Cloudflare Workers の静的アセットとして <https://plate-forge.pandam.dev/> に出す。
マージしただけでは公開されない。GitHub Actions の `Web deploy` を手で流したときだけ、main の内容が出る。

## 初回の準備

順に 1 回だけする。`production` を作る前に `Web deploy` を流さない（GitHub が、ブランチの制限の無い `production` を作ってしまう）。

1. 空の Worker を作る。下のトークンでは、Worker を新しく作れないため
   1. [Cloudflare のダッシュボード](https://dash.cloudflare.com/)の Workers & Pages で、Create application を選ぶ
   2. Start with Hello World! の Get started を選び、名前を `plate-forge` にして Deploy を選ぶ
2. 独自ドメインを付ける。作った Worker の Settings > Domains & Routes > Add > Custom Domain で、`plate-forge.pandam.dev` を入れて Add Custom Domain を選ぶ
   - DNS のレコードと証明書は Cloudflare が作る。同じ名前の CNAME のレコードがあると付けられない
   - 最初の公開までは、見本の画面がこの URL と `workers.dev` の URL で誰にでも見える
3. アカウント ID を控える。Workers & Pages の Account Details にある Account ID の、コピーのボタンを押す
4. この Worker だけを変えられるトークンを作る
   1. Manage account > Account API tokens で、Create token を選ぶ（[直接開く](https://dash.cloudflare.com/?to=/:account/settings/api-tokens)）
   2. Permission policies で Start from scratch を選び、スコープを Specified Workers、Worker を `plate-forge`、権限を Editor にする。ほかの権限は足さない
   3. Token expiration で期限を選ぶ。期限が来たら、作り直して 5 の secret を入れ替える
   4. Review token、Create token の順に選び、値をコピーする。値は一度しか出ない
5. GitHub の Settings > Environments で、New environment から `production` を作る
   1. Deployment branches で Selected branches and tags を選び、Add deployment branch or tag rule で、Branch の `main` だけを足す
   2. Environment secrets の Add environment secret で、`CLOUDFLARE_API_TOKEN`（4 のトークン）と `CLOUDFLARE_ACCOUNT_ID`（3 の ID）を入れる。リポジトリの secret には入れない（PR の CI からも読めるようになるため）
6. Worker の Settings > Builds で、Git のリポジトリをつながない。つなぐと、Cloudflare の側からも公開される。つながっていたら Disconnect を選ぶ

ドメインを変えるときもダッシュボードで変え、`cloudflare.config.ts` には書かない。書くと、トークンに `pandam.dev` のゾーンの権限（Workers Routes）も要るため。

## 公開する

main の CI が通っていることを見てから流す。

- 画面: Actions > Web deploy > Run workflow で、ブランチを main のままにして Run workflow を押す。main 以外を選ぶと、何もせずに終わる
- コマンド: `gh workflow run web-deploy.yml`

やり直すときも、Run workflow で新しく流す。Re-run は、前と同じコミットを公開してしまうので使えない。
`Deploy` が失敗しても、公開は済んでいることがある（最後の `workers.dev` の設定だけ失敗したときなど）。Worker の Deployments で確かめる。

次のときは、上書きの前に `Deploy` が止まる。ログを見て、上書きしてよければ、`force` を入れて新しく流す（`gh workflow run web-deploy.yml -f force=true`）。ふだんは付けない。

- 最後のデプロイがダッシュボードからで、設定がリポジトリと食い違う（初回に起きうる。`workers.dev` を有効から無効にする差は、上書きしてよい）
- 最後の更新が script API から
- トラフィックを複数の版に分けている

最後が `Web deploy` なら、ダッシュボードで変えた設定は、止まらずに上書きされうる。Worker の設定は、ドメインのほかはリポジトリで変える。

手元の `make deploy-check` は、認証なしで、何も送らずに設定とビルドを確かめる。PR の CI も同じものを流す。
`make deploy` は手元のコードをそのまま公開するので、ふだんは使わない。

## 公開したあとに見ること

```sh
url=https://plate-forge.pandam.dev
curl -sSI "$url/"
curl -sSI "$url/wasm/core.wasm"
curl -sSI "$url/fonts/NotoSansJP-Bold-2.004.otf"
```

- どれにも `content-security-policy`・`x-content-type-options: nosniff`・`referrer-policy` が付く（中身は `apps/web/public/_headers`）
- `core.wasm` の `content-type` が `application/wasm`
- フォントの `cache-control` が `public, max-age=31536000, immutable`
- ブラウザでロゴを入れ、STL を保存できる
- iPhone の実機で、画面が崩れず、ファイルを保存できる
- Worker の Settings > Domains & Routes で、`workers.dev` が無効になっている

## 前の版に戻す

Workers & Pages で `plate-forge` を選び、Deployments で、戻したい版の右の三点のメニューから Rollback を選ぶ。
そのままだと次の公開でまた main の内容が出るので、main も直す。

## トークンが漏れたとき

1. ダッシュボードの Account API tokens で、そのトークンの三点のメニューから Delete を選び、失効させる
2. [初回の準備](#初回の準備)の 4 のとおりに作り直し、`production` の `CLOUDFLARE_API_TOKEN` を入れ替える
   - コマンドなら `gh secret set CLOUDFLARE_API_TOKEN --env production`。値は、聞かれてから貼る（引数に書くと、シェルの履歴に残る）
3. Worker の Deployments に、覚えのない公開が無いかを見る。あれば `Web deploy` を Run workflow で新しく流し、main の内容に戻す。止まったら `force` を入れて、もう一度新しく流す
