<script setup lang="ts">
import { ElButton, ElDrawer, ElInput } from "element-plus";
import { computed, nextTick, ref, useId, useTemplateRef } from "vue";
import { choices, isGood } from "../model/plateRange";
import type { NumberRange } from "../model/plateRange";
import { readNumber } from "../input/readNumber";
import { selectAll } from "../input/selectAll";
import SmoothHeight from "./SmoothHeight.vue";

const { modelValue, label, range, tip } = defineProps<{
  // 単位は mm
  modelValue: number;
  label: string;
  range: NumberRange;
  tip: string;
}>();
const emit = defineEmits<{ "update:modelValue": [mm: number] }>();

// 1 行の高さ（px）。下の style とそろえる
const rowPx = 44;
// スクロールが止まったとみなす時間
const settleMs = 120;
const pageRows = 5;

const id = useId();
const wheel = useTemplateRef<HTMLElement>("wheel");
const open = ref(false);
const typing = ref(false);
const draft = ref("");
// 一覧を開いたときの値。刻みから外れていても、一覧に混ぜて選んだままにする
const opened = ref(modelValue);
const values = computed(() => choices(range, opened.value));
const read = computed(() => readNumber(draft.value, range, modelValue));

let settling: ReturnType<typeof setTimeout> | undefined;
// opening は開く動きの途中、closed は閉じ始めてから。隠れると scrollTop が 0 に戻るので、ready のときだけスクロールを見る
let phase: "opening" | "ready" | "closed" = "closed";
// 画面の側で動かしたスクロールの行き先。値を変えるのは利用者の操作だけにし、どこで止まっても値にしない。
// 送りが重なると、ブラウザは行き過ぎて止まることがある。指かホイールで触れたら消す
let aim: number | undefined;

function show() {
  opened.value = modelValue;
  typing.value = false;
  phase = "opening";
  open.value = true;
}

// 開ききる前に押されることもあるので、開いたときの値でなく、いまの値に合わせる
async function place() {
  await nextTick();
  aim = values.value.indexOf(modelValue);
  align(aim);
}

function align(index: number) {
  const top = index * rowPx;
  // 端数の画素では、入れた値のとおりにならない
  if (wheel.value && Math.abs(wheel.value.scrollTop - top) >= 1) {
    wheel.value.scrollTop = top;
  }
}

async function onOpened() {
  // 開ききる前に触れていれば、送っている位置を戻さない
  if (phase === "opening") {
    await place();
    phase = "ready";
  }
}

function onTouch() {
  if (phase !== "closed") {
    phase = "ready";
    aim = undefined;
  }
}

function settle() {
  clearTimeout(settling);
  settling = undefined;
  if (aim !== undefined) {
    align(aim);
    return;
  }
  const mm = values.value[Math.round((wheel.value?.scrollTop ?? Number.NaN) / rowPx)];
  if (mm !== undefined && mm !== modelValue) {
    emit("update:modelValue", mm);
  }
}

function onScroll() {
  if (phase === "ready") {
    clearTimeout(settling);
    settling = setTimeout(settle, settleMs);
  }
}

function choose(index: number, behavior: ScrollBehavior) {
  const at = Math.min(Math.max(index, 0), values.value.length - 1);
  const mm = values.value[at];
  if (mm !== undefined) {
    clearTimeout(settling);
    settling = undefined;
    aim = at;
    emit("update:modelValue", mm);
    wheel.value?.scrollTo({ top: at * rowPx, behavior });
  }
}

function onPick(event: MouseEvent) {
  const option = (event.target as Element).closest("[role=option]");
  if (option) {
    choose(
      [...(wheel.value?.children ?? [])].indexOf(option),
      phase === "ready" ? "smooth" : "instant",
    );
  }
}

function onKeyDown(event: KeyboardEvent) {
  const at = values.value.indexOf(modelValue);
  const next = {
    ArrowUp: at - 1,
    ArrowDown: at + 1,
    PageUp: at - pageRows,
    PageDown: at + pageRows,
    Home: 0,
    End: values.value.length - 1,
  }[event.key];
  if (next !== undefined) {
    event.preventDefault();
    choose(next, "instant");
  }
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

// 止まりきる前に閉じても、いま真ん中にある値にする
function onClose() {
  if (settling !== undefined) {
    settle();
  }
  phase = "closed";
}

async function swap() {
  if (settling !== undefined) {
    settle();
  }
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
  await place();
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
      @close="onClose"
      @open="place"
      @opened="onOpened"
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
        <div v-else class="wheel-box">
          <div
            ref="wheel"
            class="wheel"
            role="listbox"
            tabindex="0"
            :aria-activedescendant="`${id}-${modelValue}`"
            :aria-label="`${label} (mm)`"
            @click="onPick"
            @keydown="onKeyDown"
            @scroll.passive="onScroll"
            @touchstart.passive="onTouch"
            @wheel.passive="onTouch"
          >
            <div
              v-for="mm in values"
              :id="`${id}-${mm}`"
              :key="mm"
              role="option"
              tabindex="-1"
              :aria-selected="mm === modelValue"
              :class="{ good: isGood(range, mm) }"
            >
              {{ mm.toFixed(range.digits) }}
            </div>
          </div>
          <span aria-hidden="true" class="unit">mm</span>
        </div>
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
.wheel-box {
  position: relative;
  height: 220px;
}
/* 真ん中の行の帯 */
.wheel-box::before {
  position: absolute;
  inset: 88px 0;
  border-radius: 8px;
  background: var(--picked-bg);
  content: "";
}
.unit {
  position: absolute;
  top: 98px;
  left: calc(50% + 44px);
  color: var(--sub);
}
.wheel {
  position: relative;
  height: 220px;
  box-sizing: border-box;
  padding: 88px 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  scroll-snap-type: y mandatory;
  scrollbar-width: none;
  mask: linear-gradient(transparent, #000 40%, #000 60%, transparent);
}
.wheel div {
  height: 44px;
  color: var(--ink);
  font-size: 21px;
  font-variant-numeric: tabular-nums;
  line-height: 44px;
  scroll-snap-align: center;
}
.wheel .good {
  color: var(--good);
  font-weight: 600;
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
