<script setup lang="ts">
import { ElPopover } from "element-plus";
import { onBeforeUnmount, ref, useId, watch } from "vue";
import { helpTopics } from "../content/helpTopics";
import type { HelpId } from "../content/helpTopics";

const { topic, label } = defineProps<{
  topic: HelpId;
  // 何の説明か。読み上げの名前にする
  label: string;
}>();

const id = useId();
const open = ref(false);

// 画面の端から離し、低い画面でもはみ出させない
const popperOptions = {
  modifiers: [{ name: "preventOverflow", options: { padding: 12, altAxis: true } }],
};

// 3D の上を押したときは click が起きず、ElPopover の外側の判定が効かないので、自分で閉じる
function onPointerDown(event: PointerEvent) {
  if (!(event.target as Element).closest(`[id="${id}"], .help-tip`)) {
    open.value = false;
  }
}

function onKeyDown(event: KeyboardEvent) {
  if (event.key === "Escape") {
    open.value = false;
  }
}

function unlisten() {
  document.removeEventListener("pointerdown", onPointerDown, true);
  document.removeEventListener("keydown", onKeyDown, true);
}

watch(open, (opened) => {
  unlisten();
  if (opened) {
    document.addEventListener("pointerdown", onPointerDown, true);
    document.addEventListener("keydown", onKeyDown, true);
  }
});
onBeforeUnmount(unlisten);
</script>

<template>
  <ElPopover
    v-model:visible="open"
    :aria-label="helpTopics[topic].title"
    placement="bottom-start"
    popper-class="help-tip"
    :popper-options="popperOptions"
    role="dialog"
    trigger="click"
    :width="300"
  >
    <template #reference>
      <button :id="id" type="button" class="tip-button" :aria-label="`${label}のヘルプ`">
        ?
      </button>
    </template>
    <b>{{ helpTopics[topic].title }}</b>
    <ul>
      <li v-for="line in helpTopics[topic].lines" :key="line">{{ line }}</li>
    </ul>
    <slot />
  </ElPopover>
</template>

<style scoped>
.tip-button {
  position: relative;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 1px solid var(--line-strong);
  border-radius: 50%;
  background: var(--panel);
  color: var(--sub);
  font: 600 12px / 1 system-ui;
  cursor: pointer;
}
/* 見た目より広く押せるようにする */
.tip-button::after {
  position: absolute;
  inset: -9px;
  content: "";
}
@media (pointer: coarse) {
  .tip-button {
    width: 26px;
    height: 26px;
  }
}
</style>
