<script setup lang="ts">
import { ElPopover } from "element-plus";
import { onBeforeUnmount, ref, useId, watch } from "vue";
import { help } from "./help";
import { ui } from "./store";
const { t, label } = defineProps<{ t: string; label: string }>();
const open = ref(false);
const item = help.find((h) => h[0] === t);
const id = useId();
// 3D の上を押したときは ElPopover の外側の判定が効かないので、自分で閉じる
function outside(e: PointerEvent) {
  if (!(e.target as Element).closest(`#${id}, .tip`)) { open.value = false; }
}
watch(open, (o) => (o ? document.addEventListener("pointerdown", outside, true) : document.removeEventListener("pointerdown", outside, true)));
onBeforeUnmount(() => document.removeEventListener("pointerdown", outside, true));
// 画面の端から離し、低い画面でもはみ出させない
const popper = { modifiers: [{ name: "preventOverflow", options: { padding: 12, altAxis: true } }] };
</script>
<template>
  <ElPopover v-if="ui.v === 'n' && item" v-model:visible="open" trigger="click" placement="bottom-start" :width="300" :popper-options="popper" popper-class="tip">
    <template #reference><button :id="id" class="q" type="button" :aria-label="`${label}のヘルプ`" :aria-expanded="open" @keydown.esc="open = false">?</button></template>
    <b>{{ item[1] }}</b><ul><li v-for="l in item[2]" :key="l">{{ l }}</li></ul>
  </ElPopover>
</template>
