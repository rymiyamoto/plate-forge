<script setup lang="ts">
import { fonts } from "../model/font";
import { plate } from "./store";
const font = plate.fontId;
</script>
<template>
  <section class="sec">
    <h2>文字</h2>
    <textarea v-model="plate.params.text" rows="2" aria-label="文字" placeholder="入れたい文字（改行できます）" />
    <div v-if="plate.hasText.value" class="row">
      <label class="field grow"><span class="lab">フォント</span><select v-model="font"><option v-for="(f, id) in fonts" :key="id" :value="id">{{ f.label }}</option></select></label>
      <label class="field num"><span class="lab">大きさ</span><span class="unit"><input v-model.number="plate.params.textMm" type="number" inputmode="decimal" /><i>mm</i></span></label>
    </div>
  </section>
</template>
