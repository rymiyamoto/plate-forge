<script setup lang="ts">
import { computed } from "vue";
import { exportFileName } from "../composables/saveFile";
import type { Plate } from "../composables/usePlate";
import type { ExportFormat } from "../model/plate";
import { fitsPrimeTower } from "../model/plateSize";
import ColorChangeGuide from "./ColorChangeGuide.vue";
import FileList from "./FileList.vue";

const { plate, filled } = defineProps<{
  // 画面を開いているあいだ同じもの
  plate: Plate;
  // ロゴか文字を入れてある
  filled: boolean;
}>();

const { result, stale, textOmitted, current, exportable, exporting, exportError, exportFile } =
  plate.core;
const { logo } = plate.logo;
const { ams, params } = plate;

const listed = (logoName: string | undefined, format: ExportFormat, what: string) => ({
  format,
  name: exportFileName(logoName, format),
  what,
});
const files = computed(() => {
  const name = logo.value?.name;
  return [
    listed(name, ams.value ? "3mf" : "stl", "プレート"),
    ...(params.tab ? [listed(name, "stand", "スタンド（別印刷）")] : []),
  ];
});

// ロゴも文字もなければ 1 色で、プライムタワーは立たない
const towerHint = computed(() => filled && ams.value && fitsPrimeTower(params));

const shown = computed(() => (stale.value ? undefined : result.value));
const change = computed(() => (textOmitted.value ? undefined : shown.value?.colorChange));
const thin = computed(() => shown.value?.warnings.includes("raise_below_layer") === true);
</script>

<template>
  <section aria-label="出力">
    <FileList
      :error="exportError"
      :exporting="exporting"
      :files="files"
      :ready="exportable"
      :tower-hint="towerHint"
      @export="(format) => exportFile(format, logo?.name)"
    />
    <ColorChangeGuide
      :change="change"
      :filled="filled"
      :needed="!ams"
      :ready="current"
      :thin="thin"
    />
  </section>
</template>
