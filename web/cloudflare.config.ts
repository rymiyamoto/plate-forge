import { defineConfig } from "cf/config";

// 今は静的アセット（Vite のビルド成果物）を配信するだけ。
// 共有リンクや OGP の API を足すときは syumai/workers-go の Worker を
// worker.entrypoint に置き、assets.runWorkerFirst: ["/api/*"] で API だけ Worker に通す。
export default defineConfig({
  worker: {
    name: "plate-forge",
    compatibilityDate: "2026-12-01",
    assets: {
      notFoundHandling: "single-page-application",
    },
  },
});
