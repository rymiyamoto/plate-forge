<script setup lang="ts">
import { computed, useId } from "vue";

import type { ExportFormat } from "../model/plate";

const { ready, raised, hasTab, exporting, error } = defineProps<{
  ready: boolean;
  // ロゴか文字があり、2 色になる
  raised: boolean;
  hasTab: boolean;
  exporting: string | undefined;
  error: string | undefined;
}>();
const emit = defineEmits<{ export: [format: ExportFormat] }>();

const towerId = useId();
const standId = useId();

const formats = computed<{ format: ExportFormat; label: string; describedBy?: string }[]>(() => [
  { format: "stl", label: "STL をダウンロード（単色機向け）" },
  {
    format: "3mf",
    label: "3MF をダウンロード（AMS 向け）",
    describedBy: raised ? towerId : undefined,
  },
  ...(hasTab
    ? [{ format: "stand" as const, label: "台座の STL をダウンロード", describedBy: standId }]
    : []),
]);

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
      :aria-describedby="f.describedBy"
      @click="onClick(f.format)"
    >
      {{ f.label }}
    </button>
    <p v-if="raised" :id="towerId" class="tower">
      3MF を開いて「プライムタワーが近すぎる」と出たら、A キー（自動レイアウト）で離してください。離れないときは、プレートを中か小くらいまで小さくしてください（大は空きが足りません）。
    </p>
    <p v-if="hasTab" :id="standId" class="stand">
      台座は、プレートとは別に刷ってください。すその短い側が手前です。単色機で色替えの行を足したときは、台座を刷る前にその行を消してください。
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
.stand,
.status,
.error {
  margin: 0;
  overflow-wrap: anywhere;
}
.error {
  color: #cf222e;
}
</style>
