<script setup lang="ts">
import { computed } from "vue";
import { exportFileName } from "../composables/saveFile";
import type { Plate } from "../composables/usePlate";
import type { ExportFormat } from "../model/plate";
import ColorChangeGuide from "./ColorChangeGuide.vue";
import { coreErrorMessage } from "./coreErrorMessage";
import FileList from "./FileList.vue";

const { plate, ams, filled } = defineProps<{
  // 画面を開いているあいだ同じもの
  plate: Plate;
  ams: boolean;
  // ロゴか文字を入れてある
  filled: boolean;
}>();

const { result, stale, textOmitted, current, exportable, exporting, exportError, exportFile } =
  plate.core;
const { logo } = plate.logo;

const error = computed(() => exportError.value && coreErrorMessage(exportError.value));

const listed = (logoName: string | undefined, format: ExportFormat, what: string) => ({
  format,
  name: exportFileName(logoName, format),
  what,
});
const files = computed(() => {
  const name = logo.value?.name;
  return [
    listed(name, ams ? "3mf" : "stl", "プレート"),
    ...(plate.params.tab ? [listed(name, "stand", "台座（別に刷る）")] : []),
  ];
});

const shown = computed(() => (stale.value ? undefined : result.value));
const change = computed(() => (textOmitted.value ? undefined : shown.value?.colorChange));
const thin = computed(() => shown.value?.warnings.includes("raise_below_layer") === true);
</script>

<template>
  <section aria-label="できたもの">
    <FileList
      :error="error"
      :exporting="exporting"
      :files="files"
      :ready="exportable"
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
