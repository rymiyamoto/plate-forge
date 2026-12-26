<script setup lang="ts">
import Q from "./Q.vue";
import { useTemplateRef } from "vue";
import { areas, ui, plate } from "./store";
const input = useTemplateRef<HTMLInputElement>("input");
const { logo } = plate.logo;
function on(e: Event) { const f = (e.target as HTMLInputElement).files?.[0]; (e.target as HTMLInputElement).value = ""; if (f) plate.logo.select(f); }
</script>
<template>
  <section class="sec">
    <h2>{{ ui.v === "n" ? "画像" : "ロゴ" }}</h2>
    <input ref="input" type="file" name="logo" hidden @change="on" />
    <div v-if="logo" class="file"><span>{{ logo.name }}</span><button class="link" @click="input?.click()">変える</button><button class="link" @click="plate.logo.clear()">外す</button></div>
    <button v-else class="drop" @click="input?.click()">ファイルを選ぶ<small>SVG・PNG・JPG</small></button>
    <div v-if="plate.areaSelectable.value" class="field"><span class="lab">ロゴにする部分<Q t="area" label="ロゴにする部分" /></span>
      <div class="seg"><label v-for="(l, k) in areas" :key="k"><input v-model="plate.params.logoArea" type="radio" name="area" :value="k" /><span>{{ l }}</span></label></div></div>
  </section>
</template>
