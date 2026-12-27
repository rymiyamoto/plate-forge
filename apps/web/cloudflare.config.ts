import { defineConfig } from "cf/config";

// Cloudflare の Vite プラグイン v2 は Wrangler の設定ファイルを読まない
export default defineConfig({
  worker: {
    name: "plate-forge",
    compatibilityDate: "2026-12-19",
    workersDev: true,
    // 公開する URL を 1 つにする
    previewUrls: false,
    assets: {
      notFoundHandling: "single-page-application",
    },
  },
});
