<script setup lang="ts">
import { ElCollapse, ElCollapseItem } from "element-plus";
import Num from "./Num.vue";
import { plate } from "./store";
const { open = false, only } = defineProps<{ open?: boolean; only?: "thick" | "layer" }>();
const p = plate.params;
const all = [["baseMm", "土台の厚さ", 0.2, 1, 6, 1], ["raiseMm", "盛り上げ", 0.2, 0.2, 5, 1], ["layerMm", "積層ピッチ", 0.04, 0.08, 0.6, 2], ["firstLayerMm", "初層の高さ", 0.04, 0.08, 0.6, 2]] as const;
const good: Record<string, [number, number]> = { baseMm: [2.4, 3], raiseMm: [1.6, 1.6], layerMm: [0.2, 0.2], firstLayerMm: [0.2, 0.2] };
const tips: Record<string, string> = { baseMm: "おすすめ 2.4〜3.0", raiseMm: "おすすめ 1.6", layerMm: "おすすめ 0.2", firstLayerMm: "おすすめ 0.2" };
const f = only === "thick" ? all.slice(0, 2) : only === "layer" ? all.slice(2) : all;
const title = only === "thick" ? "厚み" : only === "layer" ? "積層の設定" : "厚みと積層";
</script>
<template>
  <section :class="only ? 'fold' : 'sec'"><ElCollapse :model-value="open ? ['1'] : []"><ElCollapseItem name="1" :title="`${title} (mm)`">
    <Num v-for="x in f" :key="x[0]" v-model="p[x[0]]" :label="x[1]" :min="x[3]" :max="x[4]" :step="x[2]" :digits="x[5]" :good="good[x[0]]" :tip="tips[x[0]]" :controls="x[0] === 'baseMm' || x[0] === 'raiseMm'" /></ElCollapseItem></ElCollapse></section>
</template>
