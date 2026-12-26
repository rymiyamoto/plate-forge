<script setup lang="ts">
import { plate } from "./store";
</script>
<template>
  <section class="sec"><label class="switch"><span><b>スタンドに立てる</b><small>下にタブを付け、台座も保存できます</small></span><input v-model="plate.params.tab" type="checkbox" role="switch" /></label></section>
</template>
