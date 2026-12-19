import { defineConfig } from "cf/config";

// Cloudflare の Vite プラグイン v2 は Wrangler の設定ファイルを読まない。今は静的アセットの配信だけ
export default defineConfig({
  worker: {
    name: "plate-forge",
    compatibilityDate: "2026-12-19",
    assets: {
      notFoundHandling: "single-page-application",
    },
  },
});
