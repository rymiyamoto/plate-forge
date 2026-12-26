<script setup lang="ts">
import { nextTick, useTemplateRef, watch } from "vue";
import { help } from "./help";
import { ui } from "./store";
const box = useTemplateRef<HTMLElement>("box");
watch(() => ui.info, async (t) => { if (t) { await nextTick(); const d = box.value?.querySelector<HTMLDetailsElement>(`#i-${t}`); if (d) { d.open = true; d.scrollIntoView({ block: "nearest" }); } } });
</script>
<template>
  <aside v-if="ui.info" ref="box" class="info" aria-label="ヘルプ" @keydown.esc="ui.info = ''"><header><h2>ヘルプ</h2><button type="button" @click="ui.info = ''">閉じる</button></header>
    <details v-for="t in help" :id="`i-${t[0]}`" :key="t[0]" name="info" :open="ui.info === t[0]"><summary>{{ t[1] }}</summary><ul><li v-for="l in t[2]" :key="l">{{ l }}</li><li v-if="t[0] === 'about'"><a href="./THIRD_PARTY_LICENSES.txt" target="_blank">使っているソフトウェアのライセンス</a></li></ul></details></aside>
</template>
