<script setup lang="ts">
import { useId } from "vue";
import { colorChoices } from "../model/plateColor";
import type { PlateColors } from "../model/plateColor";
import HelpTip from "./HelpTip.vue";

const { colors } = defineProps<{ colors: PlateColors }>();
const emit = defineEmits<{ "update:colors": [colors: PlateColors] }>();

const id = useId();
const rows: { key: keyof PlateColors; label: string }[] = [
  { key: "base", label: "土台" },
  { key: "raised", label: "ロゴ・文字" },
];
</script>

<template>
  <section class="section">
    <h2>色<HelpTip label="色" topic="color" /></h2>
    <div
      v-for="row in rows"
      :key="row.key"
      class="colors"
      role="radiogroup"
      :aria-label="`${row.label}の色`"
    >
      <span class="label">{{ row.label }}</span>
      <label v-for="{ name, hex } in colorChoices" :key="hex" :title="name">
        <input
          type="radio"
          :aria-label="name"
          :checked="colors[row.key] === hex"
          :name="`${id}-${row.key}`"
          :value="hex"
          @change="emit('update:colors', { ...colors, [row.key]: hex })"
        />
        <i :style="{ background: hex }" />
      </label>
    </div>
  </section>
</template>

<style scoped>
.colors {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 3px;
  /* 丸の間を 7px にする幅。スクロールバーが幅を取る環境では、間を詰めて欄に収める */
  max-width: 277px;
}
.label {
  flex: none;
  width: 60px;
  white-space: nowrap;
}
.colors label {
  position: relative;
  cursor: pointer;
}
.colors input {
  position: absolute;
  opacity: 0;
}
.colors i {
  display: block;
  box-sizing: border-box;
  width: 24px;
  height: 24px;
  border: 1px solid var(--swatch-line);
  border-radius: 50%;
}
.colors input:checked + i {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
.colors input:focus-visible + i {
  outline: 3px solid var(--ink);
  outline-offset: 2px;
}
@media (pointer: coarse) {
  .colors {
    max-width: none;
  }
  .colors label {
    padding: 8px 0;
  }
  .colors i {
    width: 27px;
    height: 27px;
  }
}
</style>
