import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vitest/config";

// vite.config.ts の Cloudflare のプラグインを読まないよう、テストは別の設定にする
export default defineConfig({
  plugins: [vue()],
  test: {
    include: ["test/**/*.test.ts"],
    environment: "node",
    setupFiles: ["test/dom-setup.ts"],
  },
});
