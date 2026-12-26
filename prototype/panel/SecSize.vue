<script setup lang="ts">
import { like, plate, sizes, ui } from "./store";
</script>
<template>
  <section class="sec">
    <h2>{{ ui.v === "n" ? "サイズ" : "プレートの大きさ" }}</h2>
    <div class="seg two"><label v-for="(l, k) in sizes" :key="k"><input v-model="ui.size" type="radio" name="size" :value="k" /><span>{{ l[0] }}<small>{{ l[1] }}</small></span></label></div>
    <div v-if="ui.size === 'free'" class="row">
      <label class="field grow"><span class="lab">横</span><span class="unit"><input v-model.number="plate.params.widthMm" type="number" inputmode="decimal" /><i>mm</i></span></label>
      <label class="field grow"><span class="lab">縦</span><span class="unit"><input v-model.number="plate.params.heightMm" type="number" inputmode="decimal" /><i>mm</i></span></label>
    </div>
    <p class="hint">{{ like }}</p>
  </section>
</template>
