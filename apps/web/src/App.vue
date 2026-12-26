<script setup lang="ts">
import { computed } from "vue";
import ColorChangeGuide from "./components/ColorChangeGuide.vue";
import { coreErrorMessage } from "./components/coreErrorMessage";
import ExportPanel from "./components/ExportPanel.vue";
import LogoPicker from "./components/LogoPicker.vue";
import PlatePreview from "./components/PlatePreview.vue";
import TextEditor from "./components/TextEditor.vue";
import { notRaised, warningMessages } from "./components/warningMessages";
import { usePlate } from "./composables/usePlate";
import type { PlateParams } from "./model/plate";

const { params, fontId, hasText, areaSelectable, core, ...inputs } = usePlate();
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
  textOmitted,
  current,
  exportable,
  exporting,
  exportError,
  exportFile,
  retry,
} = core;
const { logo, reading, error: logoError, select, clear } = inputs.logo;
const { loading: fontLoading, error: fontError, retry: retryFont } = inputs.font;

const warnings = computed(() => {
  if (stale.value || !result.value) {
    return [];
  }
  const texts = result.value.warnings.map((w) => warningMessages[w] ?? w);
  // 0 mm はコアが「盛り上げなし」として受け付け、警告も返さない
  return (logo.value || hasText.value) && params.raiseMm === 0 ? [...texts, notRaised] : texts;
});

const colorChange = computed(() =>
  stale.value || textOmitted.value ? undefined : result.value?.colorChange,
);

// 範囲の検査はコアに任せる（min や max では入力を止められない）
const fields: {
  key: Exclude<keyof PlateParams, "tab" | "text" | "textMm" | "logoArea">;
  label: string;
  step: number;
}[] = [
  { key: "widthMm", label: "横 (mm)", step: 1 },
  { key: "heightMm", label: "縦 (mm)", step: 1 },
  { key: "baseMm", label: "土台の厚さ (mm)", step: 0.1 },
  { key: "raiseMm", label: "盛り上げ (mm)", step: 0.1 },
  { key: "layerMm", label: "積層ピッチ (mm)", step: 0.02 },
  { key: "firstLayerMm", label: "初層の高さ (mm)", step: 0.02 },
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
      <label class="check">
        <input v-model="params.tab" name="tab" type="checkbox" />
        スタンド用のタブを付ける
      </label>
      <LogoPicker
        :name="logo?.name"
        :reading="reading"
        :error="logoError"
        :area="areaSelectable ? params.logoArea : undefined"
        @update:area="(area) => (params.logoArea = area)"
        @select="select"
        @clear="clear"
      />
      <TextEditor
        v-model:text="params.text"
        v-model:text-mm="params.textMm"
        v-model:font="fontId"
        :loading="fontLoading"
        :error="fontError"
        @retry="retryFont"
      />
      <div v-if="fatal" class="error" role="alert">
        <p>{{ fatal }}</p>
        <button type="button" @click="retry">再試行</button>
      </div>
      <div v-if="error" class="error" role="alert">
        <p>{{ coreErrorMessage(error) }}</p>
        <button v-if="retryable && !fatal" type="button" @click="retry">再試行</button>
      </div>
      <ul v-if="warnings.length" class="warnings">
        <li v-for="w in warnings" :key="w">{{ w }}</li>
      </ul>
      <ExportPanel
        :ready="exportable"
        :raised="colorChange !== undefined"
        :has-tab="params.tab"
        :exporting="exporting"
        :error="exportError && coreErrorMessage(exportError)"
        @export="(format) => exportFile(format, logo?.name)"
      />
      <ColorChangeGuide
        v-if="colorChange"
        :height-mm="colorChange.heightMm"
        :thin="result?.warnings.includes('raise_below_layer') ?? false"
        :gcode="colorChange.gcode"
        :ready="current"
      />
      <p class="meta">
        core {{ version ?? "読み込み中…" }}<span
          v-if="version === undefined && loadedBytes !== undefined"
        >（{{ Math.round(loadedBytes / 1024) }} KiB）</span><span v-if="retrying"
        >・再試行しています…</span><span v-else-if="busy">・生成中…</span>
        <br />
        <a href="/THIRD_PARTY_LICENSES.txt" target="_blank">使っているソフトウェアのライセンス</a>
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
  grid-template: minmax(0, 1fr) / 260px 1fr;
  height: 100vh;
}
.panel {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  border-right: 1px solid #d0d7de;
  background: #fff;
  overflow-y: auto;
}
/* 高さが足りないときは、縮めずにスクロールさせる */
.panel > * {
  flex-shrink: 0;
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
.panel .check {
  flex-direction: row;
  align-items: center;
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
.meta a {
  color: inherit;
}
.view {
  min-width: 0;
  min-height: 0;
}
@media (max-width: 640px) {
  .layout {
    grid-template: auto 1fr / 1fr;
  }
  /* 縦に並べたときは、ページ全体でスクロールする */
  .panel {
    overflow-y: visible;
  }
}
</style>
