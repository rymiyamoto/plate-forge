<script setup lang="ts">
import { useTemplateRef } from "vue";
import { isGood } from "../model/plateRange";
import type { NumberRange } from "../model/plateRange";

const { id, value, label, range, values } = defineProps<{
  id: string;
  // 単位は mm
  value: number;
  label: string;
  range: NumberRange;
  values: readonly number[];
}>();
const emit = defineEmits<{
  pick: [index: number];
  jump: [index: number];
  scroll: [];
  touch: [];
}>();

const pageRows = 5;

const wheel = useTemplateRef<HTMLElement>("wheel");
defineExpose({ wheel });

function onPick(event: MouseEvent) {
  const option = (event.target as Element).closest("[role=option]");
  if (option) {
    emit("pick", [...(wheel.value?.children ?? [])].indexOf(option));
  }
}

function onKeyDown(event: KeyboardEvent) {
  const at = values.indexOf(value);
  const next = {
    ArrowUp: at - 1,
    ArrowDown: at + 1,
    PageUp: at - pageRows,
    PageDown: at + pageRows,
    Home: 0,
    End: values.length - 1,
  }[event.key];
  if (next !== undefined) {
    event.preventDefault();
    emit("jump", next);
  }
}
</script>

<template>
  <div class="wheel-box">
    <div
      ref="wheel"
      class="wheel"
      role="listbox"
      tabindex="0"
      :aria-activedescendant="`${id}-${value}`"
      :aria-label="`${label} (mm)`"
      @click="onPick"
      @keydown="onKeyDown"
      @scroll.passive="emit('scroll')"
      @touchstart.passive="emit('touch')"
      @wheel.passive="emit('touch')"
    >
      <div
        v-for="mm in values"
        :id="`${id}-${mm}`"
        :key="mm"
        role="option"
        tabindex="-1"
        :aria-selected="mm === value"
        :class="{ good: isGood(range, mm) }"
      >
        {{ mm.toFixed(range.digits) }}
      </div>
    </div>
    <span aria-hidden="true" class="unit">mm</span>
  </div>
</template>

<style scoped>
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
/* 高さは composables/useWheelScroll.ts の rowPx とそろえる */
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
</style>
