# 公開

Cloudflare Workers の静的アセットとして <https://plate-forge.pandam.dev/> で公開する。
main にマージすると、GitHub Actions の `Web deploy` が、テストと `Pins verify`（mise.toml・mise.lock と actions.lock の検査）が通ったあとに自動で公開する。
準備は[公開の準備](setup.md)、トークンが漏れたときは[トークンが漏れたとき](token-leak.md)にある。

## 公開する

main へのマージで、公開する内容が変わる可能性があるときだけ自動で実行される（対象のパスは `web-deploy.yml` の `paths`）。

1. 自分より新しい run が先に終わっていないかを確認する。終わっていたら、古い内容に戻さないように止まる
2. マージしたコミット（手動で実行したときは、その時点の main の最新）で `Web test`・`Web e2e`・`Go test` ・`Pins verify` を実行する
3. すべて通ったら、同じコミットを公開する。1 つでも失敗するか取り消されると公開せず、前のバージョンが公開されたままになる

テストと `Pins verify` を待つので、公開まで 5 分ほどかかる。lint とミューテーションテストは待たない。
テストか `Pins verify` が失敗したら、修正の PR をマージする。直したファイルが `paths` に当たらず `Web deploy` が動かないときや、原因がコードでないときは、手動で新しく実行する。
マージが続くと、実行中の run は最後まで動き、待っている古い run は取り消されて、次の run が動く。
「新しい run が先に終わっている」で止まったら、待っている run がなければ、手動で新しく実行する。

初回、失敗したとき、`force` を付けるときは、手動で実行する。

- 画面: Actions > Web deploy > Run workflow で、ブランチを main のままにして Run workflow を押す。main 以外を選ぶと、何もせずに終わる
- コマンド: `gh workflow run web-deploy.yml`

手動で実行しても、公開はテストと `Pins verify` が通ってからになる。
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
2. 原因になった変更を revert する PR を出してマージする。マージすると、テストと `Pins verify` が通ったあとに、戻した内容が自動で公開される。それまでは、ほかの PR をマージしない
3. `Deploy` が上書きの前に止まったら、[公開する](#公開する)のとおり `force` を付けて実行する
