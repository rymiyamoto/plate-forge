import { defineConfig } from "cf/config";

// Cloudflare の Vite プラグイン v2 は Wrangler の設定ファイルを読まない
export default defineConfig(({ isPreview }) => ({
  worker: {
    // PR のプレビューは、本番を変えられないトークンで出すので、別の Worker に置く。
    // isPreview は cf previews deploy で公開するときだけ true になる
    name: isPreview ? "plate-forge-preview" : "plate-forge",
    compatibilityDate: "2026-12-19",
    // 公開する URL は、ダッシュボードで付けた独自ドメインの 1 つだけにする。
    // domains に書くと、公開のトークンにゾーンの Workers Routes の権限も要るので書かない
    workersDev: false,
    previewUrls: false,
    assets: {
      notFoundHandling: "single-page-application",
    },
  },
}));
