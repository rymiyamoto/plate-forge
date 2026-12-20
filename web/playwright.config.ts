import { defineConfig, devices } from "@playwright/test";

// Vite の既定（5173・4173）で動かしている手元のサーバーとぶつけない
const port = 4319;
const inCI = Boolean(process.env["CI"]);

export default defineConfig({
  testDir: "e2e",
  // コアの WASM の読み込みと Worker の起動を含む
  timeout: 30_000,
  expect: { timeout: 10_000 },
  fullyParallel: true,
  // 手元でも only を残したまま通さない
  forbidOnly: true,
  // やり直すのは CI で失敗時のトレースを取るため（trace: on-first-retry）。やり直して通っても flaky として落とす
  retries: inCI ? 1 : 0,
  failOnFlakyTests: inCI,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: `http://localhost:${port}`,
    trace: "on-first-retry",
    screenshot: "only-on-failure",
  },
  // 使うのは WebGL・Worker・WASM の標準の機能だけで、ブラウザごとの差を見る段階ではない。
  // CI の時間とブラウザの取得を 1 つに抑える
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    // 配信用のビルド（.cloudflare/output）を Workers のランタイムで開く。ビルドは make web-e2e がする
    command: `npm run preview -- --port ${port} --strictPort`,
    url: `http://localhost:${port}/`,
    // 別のサーバーの古いビルドを試さないよう、自分で立てたものだけを使う
    reuseExistingServer: false,
  },
});
