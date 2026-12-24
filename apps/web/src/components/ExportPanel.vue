<script setup lang="ts">
import { useId } from "vue";

import type { ExportFormat } from "../model/plate";

const { ready, hasLogo, exporting, error } = defineProps<{
  ready: boolean;
  hasLogo: boolean;
  exporting: string | undefined;
  error: string | undefined;
}>();
const emit = defineEmits<{ export: [format: ExportFormat] }>();

const towerId = useId();

const formats: { format: ExportFormat; label: string }[] = [
  { format: "stl", label: "STL をダウンロード（単色機向け）" },
  { format: "3mf", label: "3MF をダウンロード（AMS 向け）" },
];

function onClick(format: ExportFormat) {
  if (ready) {
    emit("export", format);
  }
}
</script>

<template>
  <div class="export">
    <!-- disabled だと、押した直後に押せなくなってキーボードの位置を失う -->
    <button
      v-for="f in formats"
      :key="f.format"
      type="button"
      :aria-disabled="!ready"
      :aria-describedby="hasLogo && f.format === '3mf' ? towerId : undefined"
      @click="onClick(f.format)"
    >
      {{ f.label }}
    </button>
    <p v-if="hasLogo" :id="towerId" class="tower">
      3MF を開いて「プライムタワーが近すぎる」と出たら、A キー（自動レイアウト）で離してください。離れないときは、プレートを小さくしてください。
    </p>
    <p aria-live="polite" class="status">
      <template v-if="exporting">{{ exporting }} を書き出しています…</template>
    </p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
  </div>
</template>

<style scoped>
.export {
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 0.875rem;
}
.export button[aria-disabled="true"] {
  opacity: 0.5;
  cursor: not-allowed;
}
.tower,
.status,
.error {
  margin: 0;
  overflow-wrap: anywhere;
}
.error {
  color: #cf222e;
}
</style>
