import { cloudflare } from "@cloudflare/vite-plugin";
import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [vue(), cloudflare()],
  worker: {
    // core.worker.ts が importScripts を使うクラシックな Worker のため
    format: "iife",
  },
  build: {
    // minify 後に three.js が約 500 kB、Element Plus が約 250 kB
    chunkSizeWarningLimit: 1000,
  },
});
