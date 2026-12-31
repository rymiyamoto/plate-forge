<script setup lang="ts">
import { ElAlert } from "element-plus";

const { type, closeLabel } = defineProps<{
  type: "warning" | "error";
  closeLabel: string;
}>();
const emit = defineEmits<{ close: [] }>();
</script>

<template>
  <!-- ElAlert の closable は、一度閉じると中身が変わっても隠れたままになる -->
  <ElAlert class="closable" :closable="false" show-icon :type="type">
    <template #title>
      <slot />
      <button
        type="button"
        :aria-label="closeLabel"
        class="close"
        :title="closeLabel"
        @click="emit('close')"
      >
        <svg aria-hidden="true" viewBox="0 0 12 12"><path d="M1 1l10 10M11 1L1 11" /></svg>
      </button>
    </template>
  </ElAlert>
</template>

<style scoped>
.closable {
  --close-size: 40px;

  position: relative;
  /* 1 行だけでも、ボタンの下が切れない高さ（2px は、使う側が付ける枠線） */
  min-height: calc(var(--close-size) + 2px);
  padding-right: calc(var(--close-size) + 4px);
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
.el-alert--warning .close:hover {
  background: var(--el-color-warning-light-8);
}
.el-alert--error .close:hover {
  background: var(--el-color-error-light-8);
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
@media (pointer: coarse) {
  .closable {
    --close-size: 44px;
  }
}
</style>
