<script setup lang="ts">
import { ElInput, ElOption, ElSelect } from "element-plus";
import { fonts } from "../model/font";
import Num from "./Num.vue";
import { plate } from "./store";
const font = plate.fontId;
</script>
<template>
  <section class="sec"><h2>文字</h2>
    <ElInput v-model="plate.params.text" type="textarea" :rows="2" placeholder="入れたい文字（改行できます）" aria-label="文字" />
    <template v-if="plate.hasText.value"><div class="field"><span class="lab">フォント</span><ElSelect v-model="font"><ElOption v-for="(f, id) in fonts" :key="id" :value="id" :label="f.label" /></ElSelect></div>
      <Num v-model="plate.params.textMm" label="文字の大きさ" :min="6" :max="60" :step="1" controls :good="[6, 60]" tip="6 mm 以上がおすすめ" /></template>
  </section>
</template>
