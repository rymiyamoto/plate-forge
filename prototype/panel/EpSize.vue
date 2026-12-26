<script setup lang="ts">
import { ElSegmented } from "element-plus";
import Num from "./Num.vue";
import { like, plate, sizes, ui } from "./store";
const o = Object.entries(sizes).map(([value, l]) => ({ value, label: l[0], mm: l[1] ? `${l[1]} mm` : "mm で指定" }));
</script>
<template>
  <section class="sec"><h2>{{ ui.v === "n" ? "サイズ" : "プレートの大きさ" }}</h2><ElSegmented v-model="ui.size" class="sizes" block :options="o"><template #default="{ item }"><b>{{ item.label }}</b><small>{{ item.mm }}</small></template></ElSegmented>
    <template v-if="ui.size === 'free'"><Num v-model="plate.params.widthMm" label="横" :tip="`最大 180`" :min="20" :max="180" :step="5" /><Num v-model="plate.params.heightMm" label="縦" :tip="plate.params.tab ? `最大 170（タブの分を除く）` : `最大 180`" :min="20" :max="180" :step="5" /></template>
    <p class="hint"><template v-if="ui.size !== 'free'">横 {{ plate.params.widthMm }} × 縦 {{ plate.params.heightMm }} mm<br></template>{{ like }}</p></section>
</template>
