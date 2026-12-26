<script setup lang="ts">
import Q from "./Q.vue";
import { ui } from "./store";
const cs = { "#f2f2f2": "白", "#2a2d31": "黒", "#8f979f": "灰", "#c8372d": "赤", "#e9b824": "黄", "#2f8f5b": "緑", "#2b6cb0": "青" };
const rows = [["base", "土台"], ["raise", "盛り上げ"]] as const;
</script>
<template>
  <section class="sec"><h2>色<Q t="color" label="色" /></h2>
    <div v-for="r in rows" :key="r[0]" class="colors" role="radiogroup" :aria-label="r[1]"><span class="lab">{{ r[1] }}</span>
      <label v-for="(n, c) in cs" :key="c" :title="n"><input v-model="ui[r[0]]" type="radio" :name="r[0]" :value="c" :aria-label="n" /><i :class="`c-${n}`" /></label></div>
  </section>
</template>
