import { cloudflare } from "@cloudflare/vite-plugin";
import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vite";

import { buildStamp } from "./scripts/build-stamp.ts";
import { gitIn } from "./scripts/sys.ts";

// oxlint-disable-next-line node/no-process-env -- git を探す PATH などを引き継ぐ
const git = gitIn(import.meta.dirname, process.env);

export default defineConfig({
  plugins: [vue(), cloudflare()],
  define: { BUILD_STAMP: JSON.stringify(buildStamp(git, new Date())) },
  worker: {
    // core.worker.ts が importScripts を使うクラシックな Worker のため
    format: "iife",
  },
  build: {
    // minify 後に three.js が約 500 kB、Element Plus が約 250 kB
    chunkSizeWarningLimit: 1000,
  },
});
