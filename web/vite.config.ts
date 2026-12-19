import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import { cloudflare } from "@cloudflare/vite-plugin";

export default defineConfig({
  plugins: [vue(), cloudflare()],
  worker: {
    // src/worker/core.worker.ts はクラシックな Worker（importScripts を使う）
    format: "iife",
  },
  build: {
    // three.js だけで minify 後に 500 kB ほどある
    chunkSizeWarningLimit: 800,
  },
});
