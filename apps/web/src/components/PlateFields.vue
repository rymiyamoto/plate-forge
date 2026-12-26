<script setup lang="ts">
import { computed } from "vue";
import type { PlateParams } from "../model/plate";
import PlateSizePicker from "./PlateSizePicker.vue";
import ScaleFigure from "./ScaleFigure.vue";

// 画面の入力（usePlate の params）を受け取り、中身をその場で書き換える
// 引数のある defineModel は、Stryker が引数を変異させると setup の外に出て動かない
const { params } = defineProps<{ params: PlateParams }>();
const plate = computed(() => params);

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

function resize(mm: number) {
  plate.value.widthMm = mm;
  plate.value.heightMm = mm;
}
</script>

<template>
  <div class="fields">
    <PlateSizePicker :width-mm="params.widthMm" :height-mm="params.heightMm" @select="resize" />
    <ScaleFigure :width-mm="params.widthMm" :height-mm="params.heightMm" />
    <label v-for="f in fields" :key="f.key">
      {{ f.label }}
      <input v-model.number="plate[f.key]" type="number" :step="f.step" :name="f.key" />
    </label>
    <label class="check">
      <input v-model="plate.tab" name="tab" type="checkbox" />
      スタンド用のタブを付ける
    </label>
  </div>
</template>

<style scoped>
.fields {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.fields > label {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 0.875rem;
}
.fields > .check {
  flex-direction: row;
  align-items: center;
}
.fields input {
  font: inherit;
  padding: 4px 6px;
}
</style>
