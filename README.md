# plate-forge

## 開発

- workflow の `uses:` を変えたら `gh actions-lock` でロックを作り直してコミットする（ロックとのずれは CI の verify-lockfile で落とす）
- `make lint` は golangci-lint v2.16.0 を使う（`.golangci.yml`）。公式のリリースを入れて PATH に置くか、`make lint GOLANGCI_LINT=/絶対/パス/golangci-lint` で渡す
