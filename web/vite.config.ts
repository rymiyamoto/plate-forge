import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import { cloudflare } from "@cloudflare/vite-plugin";

export default defineConfig({
  plugins: [vue(), cloudflare()],
  worker: {
    // core.worker.ts が importScripts を使うクラシックな Worker のため
    format: "iife",
  },
  build: {
    // three.js だけで minify 後に約 500 kB
    chunkSizeWarningLimit: 800,
  },
});
