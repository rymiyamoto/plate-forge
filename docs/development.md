# 開発

道具の版の出どころと上げ方は[道具の版](tool-versions.md)にある。

- commit と push の前の検査は lefthook（`lefthook.yml`）が Makefile のターゲットを流す。commit の前は Go が変わったら `make fmt`、apps/web が変わったら `make web-fmt-check`・`make web-lint`。push の前は `make vet`・`make golangci`・`make test`・`make web-typecheck`・`make web-test` を毎回すべて流す（消すだけの push や別のブランチを名前で push すると lefthook の絞りが効かないので、絞らない）。どれも作業ツリー全体を見る（commit に入れていない変更も見る）。web の検査は `make web-install` 済みが前提。ミューテーション・e2e・WASM は CI だけで流す。飛ばすときは `git commit --no-verify`・`git push --no-verify`

- workflow の `uses:` を変えたら `gh actions-lock` でロックを作り直してコミットする（ロックとのずれは CI の verify-lockfile で落とす）
- `make lint` は golangci-lint 2.16.0（mise・CI とも）を使う（`.golangci.yml`）。mise で入るもの以外を使うときは `make lint GOLANGCI_LINT=/絶対/パス/golangci-lint` で渡す
- `.golangci.yml` は linter を全部有効にして、合わないものだけ理由付きで外している。golangci-lint を上げて増えた linter の指摘は、外す前にまずコードで直す
- web の依存の install スクリプトは承認制。`make web-install` が止まったら変更内容を見て、`npm ci --prefix ./apps/web --ignore-scripts` → `npm approve-scripts --prefix ./apps/web <pkg>`（古い版の項目は置き換わる）→ `make web-install` で承認し直す
- e2e（`apps/web/e2e/`）は `make build` の成果物を `vite preview` で開き、本物の Go/WASM のコアで画面を試す。サーバーは 127.0.0.1 の 4319 番で立てる（使われていたら止まる。`E2E_PORT=4400 make web-e2e` のように数字で変えられる）。ブラウザは Chromium だけ。Linux で OS のライブラリが足りないときは `cd apps/web && npx playwright install-deps chromium`（sudo を使う）。失敗したときの結果は `apps/web/playwright-report/`（`npx playwright show-report` で開く）と `apps/web/test-results/` に残り、CI では artifact の playwright-report に上がる
- Go のミューテーションテストは gomu で、`make mutation`（すべて）か `make mutation-diff MUTATION_BASE=<ref>`（差分のファイルと、テストか testdata を変えたパッケージ。`.gomuignore` を変えたら packages/core 全体）。`.gomuignore` で外したファイルと、先頭に `// Code generated ... DO NOT EDIT.` がある生成コードは門に掛からないので、差分版は外れるファイルが増えると落とす。レビューで認めたら PR に `mutation-ignore-reviewed` のラベルを付ける（手元では `MUTATION_ALLOW_IGNORE=true`）。ラベルを付けている間は、外れるファイルが増えても通す。後の push で外すファイルを増やすときはレビューで見る（気になるならラベルを外す）。しきい値は 85% で、1 回に流した合計とファイルごとの両方に掛ける（ファイルごとの確かめに jq を使う）。流す前に `go test` が通ることを確かめる。CI は PR で差分版、毎日 03:00 JST と手動で全体を流す
- `.vue` の lint と整形は web の下のすべての `.vue` が対象。vize は .gitignore にあるもの（node_modules・dist・.cloudflare・public/wasm）を飛ばす
- PR のタイトルは「type: 日本語の要約」（`feat(web)!: …` のように scope と `!` も書ける）。CI の Label pull request が、タイトルの type から `type: feat`・`fix`・`refactor`・`perf`・`test`・`docs`・`ci`・`chore`・`revert` のどれか 1 つを、変わったパスから `area: web`（apps/web）・`area: core`（packages/core）・`area: ci`（.github・Makefile・mise.toml・mise.lock）・`area: docs`（docs と `*.md`）を付ける。PR を開く・push する・タイトルや向け先を変えるたびにその時点の PR から付け直し、当てはまらなくなったものは外す。type が小文字でない・コロンの後に半角の空白かタブが無い（全角空白は区切りにしない）・知らない type のときは警告だけで、type のラベルは付かない。Dependabot の PR は、タイトルが github-actions なら `ci:`、npm なら `chore:` で始まるよう `.github/dependabot.yml` で決めている。フォークからの PR には付かない（領域は `.github/labeler.yml`、type は `.github/scripts/pr-type-label.sh`）
