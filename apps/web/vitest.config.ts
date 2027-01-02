import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vitest/config";

// vite.config.ts の Cloudflare のプラグインを読まないよう、テストは別の設定にする
export default defineConfig({
  plugins: [vue()],
  // 実行した日とコミットで結果が変わらないよう、決まった値にする
  define: { BUILD_STAMP: JSON.stringify("2026-12-27（e6c5879）") },
  test: {
    include: ["test/**/*.test.ts"],
    environment: "node",
    setupFiles: ["test/support/dom-setup.ts"],
  },
});
