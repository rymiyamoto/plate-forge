import { defineConfig } from "cf/config";

// Cloudflare の Vite プラグイン v2 が読む設定（Wrangler の設定ファイルは読まない）。
// 今は Vite のビルド成果物を静的アセットとして配信するだけで、API の Worker はまだない。
// アセットにないパスには index.html を 200 で返す（SPA のフォールバック）
export default defineConfig({
  worker: {
    name: "plate-forge",
    compatibilityDate: "2026-12-19",
    assets: {
      notFoundHandling: "single-page-application",
    },
  },
});
