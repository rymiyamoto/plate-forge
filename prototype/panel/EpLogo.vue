<script setup lang="ts">
import { ElButton, ElSegmented } from "element-plus";
import Q from "./Q.vue";
import { useTemplateRef } from "vue";
import { areas, ui, opts, plate } from "./store";
const input = useTemplateRef<HTMLInputElement>("input");
const { logo } = plate.logo;
function on(e: Event) { const el = e.target as HTMLInputElement; const f = el.files?.[0]; el.value = ""; if (f) plate.logo.select(f); }
</script>
<template>
  <section class="sec"><h2>{{ ui.v === "n" ? "画像" : "ロゴ" }}</h2>
    <input ref="input" type="file" hidden @change="on" />
    <div v-if="logo" class="row mid"><span class="grow cut">{{ logo.name }}</span><ElButton link type="primary" @click="input?.click()">変える</ElButton><ElButton link type="primary" @click="plate.logo.clear()">外す</ElButton></div>
    <ElButton v-else @click="input?.click()">ファイルを選ぶ（SVG・PNG・JPG）</ElButton>
    <div v-if="plate.areaSelectable.value" class="field"><span class="lab">ロゴにする部分<Q t="area" label="ロゴにする部分" /></span><ElSegmented v-model="plate.params.logoArea" block :options="opts(areas)" /></div>
  </section>
</template>
