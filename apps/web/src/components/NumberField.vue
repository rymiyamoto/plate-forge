<script setup lang="ts">
import { ElInputNumber } from "element-plus";
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";
import type { NumberRange } from "../model/plateRange";
import NumberPicker from "./NumberPicker.vue";
import { halfWidth, readNumber } from "../input/readNumber";
import { selectAll } from "../input/selectAll";
import { isTouch } from "../input/touch";

const { modelValue, label, range, tip, controls } = defineProps<{
  // 単位は mm
  modelValue: number;
  label: string;
  range: NumberRange;
  tip: string;
  // パソコンの欄に −/+ を付ける
  controls: boolean;
}>();
const emit = defineEmits<{ "update:modelValue": [mm: number] }>();

const touch = isTouch();
const problemId = useId();
const root = useTemplateRef<HTMLElement>("root");
// 打っている途中の文字。決めるか、欄から離れるまで持つ
const draft = ref<string>();
const problem = computed(() => {
  const read = draft.value === undefined ? {} : readNumber(draft.value, range, modelValue);
  return "problem" in read ? read.problem : "";
});

// ElInputNumber は、打ち込まれた値を範囲に丸めて知らせる。黙って丸めないよう、打ち込みは打たれた文字から読み、
// 部品の知らせは −/+ と矢印キーの分だけを使う。変換の確定は、部品が次の tick で知らせる。
// 途中の桁（200 の 20）を値にしないよう、打つ間は検査だけをし、値にするのは change（Enter か、離れたとき）にする
let typing = false;

async function onTyped(event: Event) {
  if (!(event as InputEvent).isComposing) {
    draft.value = (event.target as HTMLInputElement).value;
  }
  await nextTick();
  typing = false;
}

function onChange(event: Event) {
  if (draft.value === undefined) {
    return;
  }
  const read = readNumber(draft.value, range, modelValue);
  if ("value" in read) {
    emit("update:modelValue", read.value);
    draft.value = undefined;
  } else {
    // 部品に届くと元の値の表示に戻る。Enter のあとも、打った文字と理由を残す
    event.stopPropagation();
  }
}

function onStep(mm: number | null | undefined) {
  if (typing || typeof mm !== "number") {
    return;
  }
  // 受け付けない文字から進めると、部品がその文字を範囲に丸めた値になる。いまの値に戻すだけにする
  if (problem.value === "") {
    emit("update:modelValue", Math.min(Math.max(mm, range.min), range.max));
  }
  draft.value = undefined;
}

// ElInputNumber は、中の input に読み上げの属性を渡せない
watch(problem, (text) => {
  const input = root.value?.querySelector("input");
  input?.setAttribute("aria-invalid", String(text !== ""));
  input?.setAttribute("aria-describedby", problemId);
});
</script>

<template>
  <div class="number" :class="{ bad: problem }">
    <div class="row">
      <span>
        {{ label }}<small class="unit">mm</small>
        <small class="tip">{{ tip }}</small>
      </span>
      <NumberPicker
        v-if="touch"
        :label="label"
        :model-value="modelValue"
        :range="range"
        :tip="tip"
        @update:model-value="(mm) => emit('update:modelValue', mm)"
      />
      <div
        v-else
        ref="root"
        @change.capture="onChange"
        @compositionend.capture="typing = true"
        @compositionend="onTyped"
        @focusout="draft = undefined"
        @input.capture="typing = true"
        @input="onTyped"
      >
        <!-- いまの値が上限を超えていると、部品が上限に書き換えて見せるので、上限のほうを広げる -->
        <!-- formatter を渡すと type が text になり、全角や数字以外も打たれたまま届く -->
        <ElInputNumber
          :aria-label="`${label} (mm)`"
          :controls="controls"
          :formatter="String"
          :inputmode="range.digits ? 'decimal' : 'numeric'"
          :max="Math.max(range.max, modelValue)"
          :min="range.min"
          :model-value="modelValue"
          :parser="halfWidth"
          :precision="range.digits"
          :step="range.step"
          @focus="selectAll"
          @input="onStep"
        />
      </div>
    </div>
    <p :id="problemId" aria-live="polite" class="problem">{{ problem }}</p>
  </div>
</template>

<style scoped>
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.unit {
  margin-left: 5px;
}
.tip {
  display: block;
  line-height: 1.4;
}
.row :deep(.el-input-number) {
  flex: none;
  width: 136px;
}
.bad :deep(.el-input__wrapper) {
  box-shadow: 0 0 0 1px var(--error-line) inset;
}
.problem {
  color: var(--error-ink);
  font-size: 12px;
  text-align: right;
}
</style>
