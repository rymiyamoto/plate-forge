<script setup lang="ts">
import { ElButton } from "element-plus";
import { ref, useTemplateRef, watch } from "vue";
import type { ColorChange } from "../model/plate";
import HelpTip from "./HelpTip.vue";
import SmoothHeight from "./SmoothHeight.vue";

const { change, needed, filled, thin, ready } = defineProps<{
  change: ColorChange | undefined;
  // 単色のプリンターで、手で色を替える
  needed: boolean;
  // ロゴか文字を入れてある
  filled: boolean;
  // 盛り上げが積層ピッチより薄く、盛り上げの層ができるとは限らない
  thin: boolean;
  ready: boolean;
}>();

const line = useTemplateRef<HTMLElement>("line");
const message = ref<string[]>([]);

watch(
  () => change?.gcode,
  () => (message.value = []),
);

async function copy() {
  if (!ready || !change) {
    return;
  }
  const { gcode } = change;
  let text = ["コピーしました"];
  try {
    // 許可されていないか、https でないと使えない
    await navigator.clipboard.writeText(gcode);
  } catch {
    if (line.value) {
      line.value.focus();
      getSelection()?.selectAllChildren(line.value);
    }
    text = [
      "コピーできませんでした",
      "選択されている行を、キーボードか右クリックでコピーしてください",
    ];
  }
  // 待つあいだに行が変わっていたら、コピーしたのは古い行
  if (gcode === change?.gcode) {
    message.value = text;
  }
}
</script>

<template>
  <div class="gcode">
    <h2>色替えの G-code<HelpTip label="色替え" topic="gcode" /></h2>
    <SmoothHeight>
      <p v-if="!needed" class="hint">多色で印刷するときは不要です</p>
      <template v-else-if="change">
        <div class="output">
          <code ref="line" tabindex="-1">{{ change.gcode }}</code>
          <ElButton :aria-disabled="!ready" aria-label="G-code をコピー" @click="copy"
          >コピー</ElButton>
        </div>
        <p v-if="thin" class="hint">
          ロゴ・文字の厚さが積層ピッチより薄く、1 層も印刷されず、この行でも一時停止しないことがあります
        </p>
        <p class="hint"
        >高さ {{ change.heightMm }} mm の層の前で一時停止し、フィラメントを交換できます</p>
      </template>
      <p v-else class="hint">
        {{
          filled
            ? "色替えの高さが決まると、ここに表示されます"
            : "画像か文字を追加すると、ここに表示されます"
        }}
      </p>
      <div aria-live="polite" class="hint">
        <p v-for="text in message" :key="text">{{ text }}</p>
      </div>
    </SmoothHeight>
  </div>
</template>

<style scoped>
code {
  padding: 8px;
  border-radius: 6px;
  background: var(--field);
  font-size: 12px;
}
</style>
