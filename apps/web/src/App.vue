<script setup lang="ts">
import { reactive, watch } from "vue";
import PlatePreview from "./components/PlatePreview.vue";
import { warningMessages } from "./components/warningMessages";
import { useCore } from "./composables/useCore";
import { defaultParams } from "./model/plate";
import type { PlateParams } from "./model/plate";

const params = reactive<PlateParams>({ ...defaultParams });
const {
  version,
  result,
  error,
  fatal,
  stale,
  busy,
  retryable,
  retrying,
  loadedBytes,
  generate,
  retry,
} = useCore();

watch(params, (p) => generate(p), { immediate: true });

// 範囲の検査はコアに任せる（min や max では入力を止められない）
const fields: { key: keyof PlateParams; label: string; step: number }[] = [
  { key: "widthMm", label: "横 (mm)", step: 1 },
  { key: "heightMm", label: "縦 (mm)", step: 1 },
  { key: "baseMm", label: "土台の厚さ (mm)", step: 0.1 },
  { key: "raiseMm", label: "盛り上げ (mm)", step: 0.1 },
];
</script>

<template>
  <div class="layout">
    <aside class="panel">
      <h1>plate-forge</h1>
      <label v-for="f in fields" :key="f.key">
        {{ f.label }}
        <input v-model.number="params[f.key]" type="number" :step="f.step" :name="f.key" />
      </label>
      <div v-if="fatal" class="error" role="alert">
        <p>{{ fatal }}</p>
        <button type="button" @click="retry">再試行</button>
      </div>
      <div v-if="error" class="error" role="alert">
        <p>{{ error }}</p>
        <button v-if="retryable && !fatal" type="button" @click="retry">再試行</button>
      </div>
      <ul v-if="!stale && result?.warnings.length" class="warnings">
        <li v-for="w in result.warnings" :key="w">{{ warningMessages[w] ?? w }}</li>
      </ul>
      <p class="meta">
        core {{ version ?? "読み込み中…" }}<span
          v-if="version === undefined && loadedBytes !== undefined"
        >（{{ Math.round(loadedBytes / 1024) }} KiB）</span><span v-if="retrying"
        >・再試行しています…</span><span v-else-if="busy">・生成中…</span>
      </p>
    </aside>
    <main class="view">
      <PlatePreview :parts="result?.parts ?? []" :stale="stale" />
    </main>
  </div>
</template>

<style scoped>
.layout {
  display: grid;
  grid-template-columns: 260px 1fr;
  height: 100vh;
}
.panel {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  border-right: 1px solid #d0d7de;
  background: #fff;
}
.panel h1 {
  font-size: 1.25rem;
  margin: 0 0 8px;
}
.panel label {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 0.875rem;
}
.panel input {
  font: inherit;
  padding: 4px 6px;
}
.error {
  color: #cf222e;
  margin: 0;
  overflow-wrap: anywhere;
}
.error p {
  margin: 0 0 8px;
}
.warnings {
  color: #9a6700;
  padding-left: 1.2em;
  margin: 0;
}
.meta {
  margin-top: auto;
  color: #656d76;
  font-size: 0.75rem;
}
.view {
  min-width: 0;
  min-height: 0;
}
@media (max-width: 640px) {
  .layout {
    grid-template-columns: 1fr;
    grid-template-rows: auto 1fr;
  }
}
</style>
