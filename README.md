# plate-forge

## 開発

- workflow の `uses:` を変えたら `gh actions-lock` でロックを作り直してコミットする（ロックとのずれは CI の verify-lockfile で落とす）
- TinyGo を上げるときは wasm.yml の版と sha256 を直す（gh actions-lock も Dependabot も見ない）
