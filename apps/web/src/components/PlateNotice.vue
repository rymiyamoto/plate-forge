<script setup lang="ts">
import { ElAlert, ElButton } from "element-plus";
import { useTemplateRef, watch } from "vue";
import { warningMessages } from "../content/warningMessages";
import { logFailure } from "../model/logFailure";
import type { Message } from "../model/message";
import type { PlateParams } from "../model/plate";
import NoticeActions from "./NoticeActions.vue";
import PlateWarning from "./PlateWarning.vue";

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

const root = useTemplateRef<HTMLElement>("root");

// 直ると注意ごと消えるので、消えずに残る外側の要素にフォーカスを移す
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
        <NoticeActions v-if="retry">
          <ElButton @click="press(retry)">再試行</ElButton>
        </NoticeActions>
      </template>
    </ElAlert>
    <PlateWarning
      :ams="ams"
      :filled="filled"
      :params="params"
      :warnings="warnings"
      @fix="(change) => press(() => emit('fix', change))"
    />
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
  animation: appear 0.2s ease-out;
}
.notices .el-alert {
  width: auto;
}
.failure {
  border: 1px solid var(--el-color-error-light-5);
}
</style>
