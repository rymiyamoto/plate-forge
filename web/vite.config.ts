import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import { cloudflare } from "@cloudflare/vite-plugin";

export default defineConfig({
  plugins: [vue(), cloudflare()],
  worker: {
    // Classic worker: see src/worker/core.worker.ts.
    format: "iife",
  },
  build: {
    // three.js alone is ~500 kB minified.
    chunkSizeWarningLimit: 800,
  },
});
