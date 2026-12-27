<script setup lang="ts">
import { ElSegmented } from "element-plus";
import type { PlateParams } from "../model/plate";
import HelpTip from "./HelpTip.vue";
import NumberFold from "./NumberFold.vue";

const { params, ams } = defineProps<{ params: PlateParams; ams: boolean }>();
const emit = defineEmits<{
  change: [change: Partial<PlateParams>];
  "update:ams": [ams: boolean];
}>();

const printers = [
  { value: "single", label: "単色（手動で色替え）" },
  { value: "ams", label: "多色（AMS）" },
];
const fields = [
  { key: "layerMm", label: "積層ピッチ", tip: "おすすめ 0.2", controls: false },
  { key: "firstLayerMm", label: "1層目の高さ", tip: "おすすめ 0.2", controls: false },
] as const;
</script>

<template>
  <section class="section">
    <h2>プリンター<HelpTip label="プリンター" topic="printer" /></h2>
    <ElSegmented
      aria-label="プリンター"
      block
      :model-value="ams ? 'ams' : 'single'"
      :options="printers"
      @update:model-value="(value) => emit('update:ams', value === 'ams')"
    />
    <NumberFold
      :fields="fields"
      :params="params"
      title="積層の設定"
      @change="(values) => emit('change', values)"
    />
  </section>
</template>
