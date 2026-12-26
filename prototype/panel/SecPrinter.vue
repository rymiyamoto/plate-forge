<script setup lang="ts">
import { ElSegmented } from "element-plus";
import EpFine from "./EpFine.vue";
import Q from "./Q.vue";
import SecFine from "./SecFine.vue";
import { opts, ui } from "./store";
const o = { single: "単色（手で色替え）", ams: "多色（AMS）" };
</script>
<template>
  <section class="sec"><h2>プリンター<Q t="printer" label="プリンター" /></h2>
    <ElSegmented v-if="ui.look === 'ep'" v-model="ui.printer" block :options="opts(o)" />
    <div v-else class="seg"><label v-for="(l, k) in o" :key="k"><input v-model="ui.printer" type="radio" name="pr" :value="k" /><span>{{ l }}</span></label></div>
    <component :is="ui.look === 'ep' ? EpFine : SecFine" only="layer" /></section>
</template>
