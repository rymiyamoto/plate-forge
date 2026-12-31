<script setup lang="ts">
import { ElButton } from "element-plus";
import { computed, nextTick, ref, useTemplateRef, watch } from "vue";
import { quickFixes } from "../content/quickFixes";
import { messagesOf, shownCodes } from "../content/shownWarnings";
import type { PlateParams } from "../model/plate";
import ClosableAlert from "./ClosableAlert.vue";
import NoticeActions from "./NoticeActions.vue";
import SmoothHeight from "./SmoothHeight.vue";

const { warnings, params, filled, ams } = defineProps<{
  warnings: string[] | undefined;
  params: PlateParams;
  filled: boolean;
  ams: boolean;
}>();
const emit = defineEmits<{ fix: [change: Partial<PlateParams>] }>();

const codes = computed(() => shownCodes({ warnings, params, filled, ams }));
const messages = computed(() => messagesOf(codes.value));
const fixes = computed(() => quickFixes(codes.value, params));

const chip = useTemplateRef<HTMLElement>("chip");
const opened = useTemplateRef<{ $el: HTMLElement }>("opened");
const detailed = ref(false);
const hasDetails = computed(() => messages.value.some(({ details }) => details.length > 0));
const folded = ref(false);
const contents = computed(() => codes.value.join(" "));
let foldedContents = "";
// 別の注意が出たら、また開いて見せる。結果を待つ間は注意が消えるだけなので、そのままにする
watch([() => warnings, contents], () => {
  if (warnings && contents.value !== foldedContents) {
    folded.value = false;
  }
});

// 押したボタンが消えるので、キーボードの位置を代わりのボタンに移す
async function fold(to: boolean) {
  folded.value = to;
  foldedContents = contents.value;
  await nextTick();
  (chip.value ?? opened.value?.$el.querySelector<HTMLElement>(".close"))?.focus();
}
</script>

<template>
  <button
    v-if="messages.length > 0 && folded"
    ref="chip"
    type="button"
    class="chip"
    :aria-label="`注意 ${messages.length} 件を開く`"
    @click="fold(false)"
  >
    <i aria-hidden="true">!</i>注意 {{ messages.length }} 件
  </button>
  <ClosableAlert
    v-else-if="messages.length > 0"
    ref="opened"
    class="warning"
    close-label="注意を閉じる"
    role="status"
    type="warning"
    @close="fold(true)"
  >
    <SmoothHeight class="lines">
      <ul>
        <li v-for="message in messages" :key="message.title">
          {{ message.title }}
          <template v-if="detailed">
            <p v-for="line in message.details" :key="line">{{ line }}</p>
          </template>
        </li>
      </ul>
      <NoticeActions v-if="fixes.length > 0 || hasDetails">
        <ElButton v-for="{ label, change } in fixes" :key="label" @click="emit('fix', change)">
          {{ label }}
        </ElButton>
        <ElButton v-if="hasDetails" link :aria-expanded="detailed" @click="detailed = !detailed">
          {{ detailed ? "詳細を閉じる" : "詳細を表示" }}
        </ElButton>
      </NoticeActions>
    </SmoothHeight>
  </ClosableAlert>
</template>

<style scoped>
.warning {
  border: 1px solid var(--el-color-warning-light-5);
}
.lines {
  --gap: 0px;
}
ul {
  display: grid;
  gap: 4px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.chip {
  display: flex;
  align-items: center;
  gap: 7px;
  min-height: 36px;
  padding: 0 14px 0 9px;
  border: 1px solid var(--el-color-warning-light-5);
  border-radius: 22px;
  background: var(--warn-bg);
  color: var(--warn-ink);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}
.chip i {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: var(--el-color-warning);
  color: var(--panel);
  font: 700 13px / 18px system-ui;
  text-align: center;
}
@media (pointer: coarse) {
  .chip {
    min-height: 44px;
  }
}
</style>
