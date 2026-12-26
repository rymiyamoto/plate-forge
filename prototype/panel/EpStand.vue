<script setup lang="ts">
import { ElSwitch } from "element-plus";
import { plate } from "./store";
</script>
<template>
  <section class="sec"><div class="row mid"><span class="grow"><b>スタンドに立てる</b><small>下にタブを付け、台座も保存できます</small></span><ElSwitch v-model="plate.params.tab" aria-label="スタンドに立てる" /></div></section>
</template>
