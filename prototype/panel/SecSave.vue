<script setup lang="ts">
import { plate, save, ui } from "./store";
const { inline = false } = defineProps<{ inline?: boolean }>();
</script>
<template>
  <section class="sec save">
    <div class="field"><span class="lab">プリンター</span>
      <div class="seg"><label><input v-model="ui.printer" type="radio" name="pr" value="single" /><span>単色（手で色替え）</span></label><label><input v-model="ui.printer" type="radio" name="pr" value="ams" /><span>多色（AMS）</span></label></div></div>
    <button class="primary" @click="save(ui.printer === 'ams' ? '3mf' : 'stl')">プレートを保存（{{ ui.printer === "ams" ? "3MF" : "STL" }}）</button>
    <button v-if="plate.params.tab" class="second" @click="save('stand')">台座を保存（STL）</button>
    <button v-if="ui.printer === 'single' && !inline" class="link" @click="ui.guide = true">色替えのしかたを見る</button>
    <p v-if="ui.printer === 'ams'" class="hint">「プライムタワーが近すぎる」と出たら、A キーで自動レイアウトしてください</p>
  </section>
</template>
