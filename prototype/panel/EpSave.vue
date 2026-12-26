<script setup lang="ts">
import { ElButton, ElSegmented } from "element-plus";
import { opts, plate, save, ui } from "./store";
const { inline = false } = defineProps<{ inline?: boolean }>();
</script>
<template>
  <section class="sec save"><div class="field"><span class="lab">プリンター</span><ElSegmented v-model="ui.printer" block :options="opts({ single: '単色（手で色替え）', ams: '多色（AMS）' })" /></div>
    <ElButton type="primary" size="large" @click="save(ui.printer === 'ams' ? '3mf' : 'stl')">プレートを保存（{{ ui.printer === "ams" ? "3MF" : "STL" }}）</ElButton>
    <ElButton v-if="plate.params.tab" @click="save('stand')">台座を保存（STL）</ElButton>
    <ElButton v-if="ui.printer === 'single' && !inline" link type="primary" @click="ui.guide = true">色替えのしかたを見る</ElButton>
    <p v-if="ui.printer === 'ams'" class="hint">「プライムタワーが近すぎる」と出たら、A キーで自動レイアウトしてください</p></section>
</template>
