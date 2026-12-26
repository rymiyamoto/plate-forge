<script setup lang="ts">
import { ElButton, ElDrawer, ElInput, ElInputNumber } from "element-plus";
import { computed, nextTick, ref, useTemplateRef } from "vue";
import { pick } from "./store";
const { label, min, max, step, digits = 0, controls = false, good, tip } = defineProps<{ label: string; min: number; max: number; step: number; digits?: number; controls?: boolean; good?: [number, number]; tip?: string }>();
const model = defineModel<number>({ required: true });
const touch = matchMedia("(pointer: coarse)").matches;
const open = ref(false);
const typing = ref(false);
// 打っている途中の空や範囲外を、プレートの生成に渡さない
const draft = ref("");
const tried = ref(false);
const problem = computed(() => {
  const t = draft.value.normalize("NFKC").trim();
  if (t === "") { return "数字を入れてください"; }
  if (!/^\d*\.?\d+$|^\d+\.$/u.test(t)) { return "数字だけで入れてください"; }
  const n = Number(t);
  if (n < min || n > max) { return `${min}〜${max} mm で入れてください`; }
  return Number(n.toFixed(digits)) === n ? "" : digits ? `小数は ${digits} 桁までです` : "整数で入れてください";
});
function done() {
  if (typing.value) {
    tried.value = true;
    if (problem.value) { return; }
    model.value = Number(draft.value.normalize("NFKC"));
  }
  open.value = false;
}
const isGood = (v: number) => good !== undefined && v >= good[0] - 1e-6 && v <= good[1] + 1e-6;
const wheel = useTemplateRef<HTMLElement>("wheel");
const rowPx = 44;
const mode = computed(() => (digits ? "decimal" : "numeric"));
// 刻みから外れた値を打ち込んであっても、開いただけで変わらないように候補へ混ぜる
const values = computed(() => {
  const n = Math.floor((max - min) / step + 1e-6) + 1;
  const list = Array.from({ length: n }, (_, i) => Number((min + i * step).toFixed(digits)));
  return [...new Set([...list, ...(opened.value === undefined ? [] : [opened.value])])].sort((a, b) => a - b);
});
const opened = ref<number>();
let timer: ReturnType<typeof setTimeout> | undefined;
function show() { opened.value = model.value; typing.value = false; open.value = true; }
async function place() { await nextTick(); if (wheel.value) { wheel.value.scrollTop = values.value.indexOf(model.value) * rowPx; } }
async function swap() {
  // 親が描き直すまで model は前の値を返すので、確定した値を別に持つ
  const now = typing.value && !problem.value ? Number(draft.value.normalize("NFKC")) : model.value;
  model.value = now;
  opened.value = now;
  draft.value = String(now);
  tried.value = false;
  typing.value = !typing.value;
  await place();
}
function onScroll() {
  clearTimeout(timer);
  timer = setTimeout(() => { const v = values.value[Math.round((wheel.value?.scrollTop ?? 0) / rowPx)]; if (open.value && v !== undefined) { model.value = v; } }, 120);
}
function to(i: number) { wheel.value?.scrollTo({ top: i * rowPx, behavior: "smooth" }); }
</script>
<template>
  <div class="num-row"><span>{{ label }}<small>mm</small><em v-if="tip">{{ tip }}</em></span>
    <template v-if="touch"><button type="button" class="pickbtn" :aria-label="`${label} ${model} mm を変える`" @click="show">{{ model.toFixed(digits) }}<svg viewBox="0 0 12 16" aria-hidden="true"><path d="M2 6l4-4 4 4M2 10l4 4 4-4" /></svg></button>
      <ElDrawer v-model="open" direction="btt" size="auto" append-to-body modal-class="pickmask" :show-close="false" @opened="place" @open="place">
        <template #header><b>{{ label }}<em v-if="tip">{{ tip }}</em></b><ElButton link type="primary" @click="done">完了</ElButton></template>
        <div v-if="typing" class="typing"><ElInput v-model="draft" :inputmode="mode" :aria-label="label" :aria-invalid="problem !== ''" aria-describedby="num-problem" :class="{ bad: problem && (tried || draft) }" @focus="pick" @keyup.enter="done" /> mm<p id="num-problem" role="status" :class="{ bad: problem && (tried || draft) }">{{ (tried || draft) && problem ? problem : `${min}〜${max} mm` }}</p></div>
        <div v-else class="wheelbox"><div ref="wheel" class="wheel" role="listbox" :aria-label="label" tabindex="0" @scroll.passive="onScroll"><div v-for="(v, i) in values" :key="v" role="option" :aria-selected="v === model" :class="{ good: isGood(v) }" @click="to(i)">{{ v.toFixed(digits) }}</div></div><i>mm</i></div>
        <ElButton link type="primary" class="swap" @click="swap">{{ typing ? "一覧から選ぶ" : "数字を打って入れる" }}</ElButton>
      </ElDrawer></template>
    <ElInputNumber v-else :model-value="model" @update:model-value="(v) => { if (typeof v === 'number') { model = v; } }" :min="min" :max="max" :step="step" :precision="digits" :controls="controls" :inputmode="mode" :aria-label="`${label} (mm)`" @focus="pick" /></div>
</template>
