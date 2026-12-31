<script setup lang="ts">
import { ElButton, ElDrawer, ElInput } from "element-plus";
import { computed, nextTick, ref, useId, useTemplateRef } from "vue";
import { useWheelScroll } from "../composables/useWheelScroll";
import { choices } from "../model/plateRange";
import type { NumberRange } from "../model/plateRange";
import { readNumber } from "../input/readNumber";
import { selectAll } from "../input/selectAll";
import NumberWheel from "./NumberWheel.vue";
import SmoothHeight from "./SmoothHeight.vue";

const { modelValue, label, range, tip } = defineProps<{
  // 単位は mm
  modelValue: number;
  label: string;
  range: NumberRange;
  tip: string;
}>();
const emit = defineEmits<{ "update:modelValue": [mm: number] }>();

const id = useId();
const list = useTemplateRef<InstanceType<typeof NumberWheel>>("list");
const open = ref(false);
const typing = ref(false);
const draft = ref("");
// 一覧を開いたときの値。刻みから外れていても、一覧に混ぜて選んだままにする
const opened = ref(modelValue);
const values = computed(() => choices(range, opened.value));
const read = computed(() => readNumber(draft.value, range, modelValue));

const scroll = useWheelScroll({
  element: () => list.value?.wheel,
  values: () => values.value,
  current: () => modelValue,
  change: (mm) => emit("update:modelValue", mm),
});

function show() {
  opened.value = modelValue;
  typing.value = false;
  scroll.start();
  open.value = true;
}

function done() {
  if (typing.value) {
    if ("problem" in read.value) {
      return;
    }
    emit("update:modelValue", read.value.value);
  }
  open.value = false;
}

async function swap() {
  scroll.finish();
  // 知らせた値は、親が描き直すまで modelValue に届かない
  await nextTick();
  if (typing.value && "value" in read.value) {
    opened.value = read.value.value;
    emit("update:modelValue", opened.value);
  } else {
    opened.value = modelValue;
  }
  draft.value = String(opened.value);
  typing.value = !typing.value;
  await scroll.place();
}
</script>

<template>
  <div>
    <button
      type="button"
      aria-haspopup="dialog"
      class="picker-button"
      :aria-label="`${label} ${modelValue} mm を変更`"
      @click="show"
    >
      {{ modelValue.toFixed(range.digits) }}
      <svg aria-hidden="true" viewBox="0 0 12 16"><path d="M2 6l4-4 4 4M2 10l4 4 4-4" /></svg>
    </button>
    <ElDrawer
      v-model="open"
      append-to-body
      direction="btt"
      modal-class="number-sheet"
      :show-close="false"
      size="auto"
      @close="scroll.close"
      @open="scroll.place"
      @opened="scroll.ready"
    >
      <template #header="{ titleId }">
        <b :id="titleId">{{ label }}<small>{{ tip }}</small></b>
        <ElButton link type="primary" @click="done">完了</ElButton>
      </template>
      <SmoothHeight>
        <div v-if="typing" class="typing">
          <ElInput
            v-model="draft"
            :aria-describedby="`${id}-problem`"
            :aria-invalid="'problem' in read"
            :aria-label="`${label} (mm)`"
            :class="{ bad: 'problem' in read }"
            :inputmode="range.digits ? 'decimal' : 'numeric'"
            @focus="selectAll"
            @keyup.enter="done"
          />
          mm
          <p :id="`${id}-problem`" :class="{ bad: 'problem' in read }" role="status">
            {{ "problem" in read ? read.problem : `${range.min}〜${range.max} mm` }}
          </p>
        </div>
        <NumberWheel
          v-else
          :id="id"
          ref="list"
          :label="label"
          :range="range"
          :value="modelValue"
          :values="values"
          @jump="scroll.jump"
          @pick="scroll.pick"
          @scroll="scroll.onScroll"
          @touch="scroll.onTouch"
        />
      </SmoothHeight>
      <ElButton link type="primary" @click="swap">
        {{ typing ? "一覧から選択" : "キーボードで入力" }}
      </ElButton>
    </ElDrawer>
  </div>
</template>

<style scoped>
.picker-button {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-width: 110px;
  min-height: 44px;
  border: 1px solid var(--el-border-color);
  border-radius: 4px;
  background: var(--panel);
  color: var(--ink);
  font: inherit;
  font-size: 16px;
}
.picker-button svg {
  width: 10px;
  fill: none;
  stroke: var(--sub);
  stroke-width: 1.6;
}
.typing {
  padding: 24px 0;
}
.typing .el-input {
  --el-component-size: 48px;
  width: 140px;
}
.typing :deep(.el-input__inner) {
  font-size: 20px;
}
.typing .bad :deep(.el-input__wrapper) {
  box-shadow: 0 0 0 1px var(--error-line) inset;
}
.typing p {
  margin-top: 8px;
  color: var(--sub);
}
.typing p.bad {
  color: var(--error-ink);
}
</style>
