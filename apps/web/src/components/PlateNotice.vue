<script setup lang="ts">
import { ElAlert, ElButton } from "element-plus";
import { computed, nextTick, ref, useTemplateRef, watch } from "vue";
import { logFailure } from "../model/logFailure";
import type { Message } from "../model/message";
import type { PlateParams } from "../model/plate";
import { fitsPrimeTower } from "../model/plateSize";
import SmoothHeight from "./SmoothHeight.vue";
import { quickFixes } from "../content/quickFixes";
import {
  noTowerSpace,
  noTowerSpaceCode,
  notRaised,
  notRaisedCode,
  unknownWarning,
  warningMessages,
} from "../content/warningMessages";

interface Failure {
  message: Message;
  // 同じ入力で試し直せるときだけ
  retry: (() => void) | undefined;
}

const { failures, warnings, params, filled, ams } = defineProps<{
  failures: Failure[];
  // コアが返した警告のコード。いまの入力の結果がなければ undefined
  warnings: string[] | undefined;
  params: PlateParams;
  // ロゴか文字を入れてある
  filled: boolean;
  // 多色（AMS）のプリンターで刷る
  ams: boolean;
}>();
const emit = defineEmits<{ fix: [change: Partial<PlateParams>] }>();

// コアの警告のほかに、画面が足すもの
const added: Record<string, Message> = {
  [notRaisedCode]: notRaised,
  [noTowerSpaceCode]: noTowerSpace,
};
const codes = computed(() => {
  if (!warnings) {
    return [];
  }
  return [
    ...warnings,
    ...(filled && params.raiseMm === 0 ? [notRaisedCode] : []),
    // ロゴも文字もなければ 1 色で、プライムタワーは立たない
    ...(filled && ams && !fitsPrimeTower(params) ? [noTowerSpaceCode] : []),
  ];
});
// 知らないコードがいくつあっても、同じ文は 1 つにする
const messages = computed(() => [
  ...new Set(codes.value.map((code) => added[code] ?? warningMessages[code] ?? unknownWarning)),
]);
// 生成のたびに同じ警告が届くので、同じコードは 1 度だけ残す
const loggedCodes = new Set<string>();
watch(
  () => warnings,
  () => {
    for (const code of warnings ?? []) {
      if (!warningMessages[code] && !loggedCodes.has(code)) {
        loggedCodes.add(code);
        logFailure("文言のない警告です", code);
      }
    }
  },
  { immediate: true },
);
const fixes = computed(() => quickFixes(codes.value, params));

const root = useTemplateRef<HTMLElement>("root");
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
  root.value?.querySelector<HTMLElement>(".fold")?.focus();
}

// 直ると注意ごと消えるので、キーボードの位置は残る入れ物に置く
function press(run: () => void) {
  root.value?.focus();
  run();
}
</script>

<template>
  <div ref="root" class="notices" tabindex="-1">
    <ElAlert
      v-for="{ message, retry } in failures"
      :key="message.title"
      class="failure"
      :closable="false"
      show-icon
      type="error"
    >
      <template #title>
        {{ message.title }}
        <p v-for="line in message.details" :key="line">{{ line }}</p>
        <div v-if="retry" class="actions">
          <ElButton @click="press(retry)">再試行</ElButton>
        </div>
      </template>
    </ElAlert>
    <template v-if="messages.length > 0">
      <button
        v-if="folded"
        type="button"
        class="chip fold"
        :aria-label="`注意 ${messages.length} 件を開く`"
        @click="fold(false)"
      >
        <i aria-hidden="true">!</i>注意 {{ messages.length }} 件
      </button>
      <ElAlert v-else class="warning" :closable="false" role="status" show-icon type="warning">
        <template #title>
          <SmoothHeight class="lines">
            <ul>
              <li v-for="message in messages" :key="message.title">
                {{ message.title }}
                <template v-if="detailed">
                  <p v-for="line in message.details" :key="line">{{ line }}</p>
                </template>
              </li>
            </ul>
            <div v-if="fixes.length > 0 || hasDetails" class="actions">
              <ElButton
                v-for="{ label, change } in fixes"
                :key="label"
                @click="press(() => emit('fix', change))"
              >
                {{ label }}
              </ElButton>
              <ElButton
                v-if="hasDetails"
                link
                :aria-expanded="detailed"
                @click="detailed = !detailed"
              >
                {{ detailed ? "詳細を閉じる" : "詳細を表示" }}
              </ElButton>
            </div>
          </SmoothHeight>
          <button
            type="button"
            aria-label="注意を閉じる"
            class="close fold"
            title="注意を閉じる"
            @click="fold(true)"
          >
            <svg aria-hidden="true" viewBox="0 0 12 12"><path d="M1 1l10 10M11 1L1 11" /></svg>
          </button>
        </template>
      </ElAlert>
    </template>
  </div>
</template>

<style scoped>
.notices {
  display: flex;
  flex: 0 1 auto;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  min-height: 0;
  max-width: 520px;
  overflow: auto;
  outline: none;
}
.notices > * {
  flex: none;
  pointer-events: auto;
}
.notices .el-alert,
.chip {
  animation: appear 0.2s ease-out;
}
.notices .el-alert {
  width: auto;
}
.failure {
  border: 1px solid var(--el-color-error-light-5);
}
.warning {
  --close-size: 40px;

  position: relative;
  /* 1 行だけの注意でも、ボタンの下が切れない高さ（2px は枠線） */
  min-height: calc(var(--close-size) + 2px);
  padding-right: calc(var(--close-size) + 4px);
  border: 1px solid var(--el-color-warning-light-5);
}
.close {
  position: absolute;
  top: 0;
  right: 0;
  display: grid;
  place-items: center;
  width: var(--close-size);
  height: var(--close-size);
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
.close:hover {
  background: var(--el-color-warning-light-8);
}
/* 枠は overflow: hidden なので、外側の線は切れる */
.close:focus-visible {
  outline-offset: -2px;
}
.close svg {
  width: 12px;
  fill: none;
  stroke: currentColor;
  stroke-linecap: round;
  stroke-width: 1.6;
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
.actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  margin-top: 7px;
}
/* 狭い列でも注意の枠が縮むよう、長い文は折り返す */
.actions .el-button {
  height: auto;
  min-height: 32px;
  margin-left: 0;
  color: inherit;
  line-height: 1.4;
  white-space: normal;
}
.actions .el-button:not(.is-link) {
  padding: 4px 9px;
  border-color: currentColor;
  background: var(--panel);
}
.actions .el-button.is-link {
  padding: 0;
  text-decoration: underline;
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
  font: 700 13px/18px system-ui;
  text-align: center;
}
@media (pointer: coarse) {
  .warning {
    --close-size: 44px;
  }
  .chip,
  .actions .el-button {
    min-height: 44px;
  }
}
</style>
