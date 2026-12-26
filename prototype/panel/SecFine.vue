<script setup lang="ts">
import { plate, ui } from "./store";
const { open = false, only } = defineProps<{ open?: boolean; only?: "thick" | "layer" }>();
const p = plate.params;
const all = [["baseMm", "土台の厚さ", 0.1], ["raiseMm", "盛り上げ", 0.1], ["layerMm", "積層ピッチ", 0.02], ["firstLayerMm", "初層の高さ", 0.02]] as const;
const f = only === "thick" ? all.slice(0, 2) : only === "layer" ? all.slice(2) : all;
const title = only === "thick" ? "厚み" : only === "layer" ? "積層の設定" : "厚みと積層";
</script>
<template>
  <details :class="only ? 'fold' : 'sec'" :open="open || ui.fine">
    <summary><b>{{ title }}</b><small>{{ f.map((x) => `${x[1].replace("の厚さ", "").replace("積層", "").replace("の高さ", "")} ${p[x[0]]}`).join("・") }} mm</small></summary>
    <div class="grid"><label v-for="x in f" :key="x[0]" class="field"><span class="lab">{{ x[1] }}</span><span class="unit"><input v-model.number="p[x[0]]" type="number" inputmode="decimal" :step="x[2]" /><i>mm</i></span></label></div>
  </details>
</template>
