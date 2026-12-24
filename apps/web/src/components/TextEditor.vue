<script setup lang="ts">
import { computed } from "vue";
import { fonts } from "../model/font";
import type { FontId } from "../model/font";

// 名前付きの defineModel は、Stryker が名前を式に置き換えると Vue のコンパイラが通らない
const { text, textMm, font, loading, error } = defineProps<{
  text: string;
  // 空欄のあいだは "" になる
  textMm: number;
  font: FontId;
  loading: boolean;
  error: string | undefined;
}>();
const emit = defineEmits<{
  "update:text": [value: string];
  "update:textMm": [value: number];
  "update:font": [value: FontId];
  retry: [];
}>();
const typedText = computed({ get: () => text, set: (value) => emit("update:text", value) });
const typedMm = computed({ get: () => textMm, set: (value) => emit("update:textMm", value) });
const chosenFont = computed({ get: () => font, set: (value) => emit("update:font", value) });
</script>

<template>
  <fieldset class="text">
    <legend>文字入れ</legend>
    <label>
      文字（改行できます）
      <textarea v-model="typedText" name="text" rows="3" />
    </label>
    <label>
      文字の大きさ (mm)
      <input v-model.number="typedMm" name="textMm" step="0.5" type="number" />
    </label>
    <label>
      フォント
      <select v-model="chosenFont" name="font">
        <option v-for="(f, id) in fonts" :key="id" :value="id">{{ f.label }}</option>
      </select>
    </label>
    <p class="licenses">
      フォントのライセンス:
      <a href="/fonts/MPLUSRounded1c-Bold-1.060-OFL.txt" target="_blank">M PLUS Rounded 1c</a>、<a
        href="/fonts/ZenMaruGothic-Bold-1.001-OFL.txt"
        target="_blank"
      >Zen Maru Gothic</a>、<a href="/fonts/NotoSansJP-Bold-2.004-OFL.txt" target="_blank"
      >Noto Sans JP</a>
    </p>
    <p aria-live="polite" class="status">
      <template v-if="loading">フォントを読み込んでいます…</template>
    </p>
    <div v-if="error" class="error" role="alert">
      <p>{{ error }}</p>
      <p>読み込めるまで、文字は入らず、保存もできません。文字を消すと、文字なしで保存できます。</p>
      <button type="button" @click="emit('retry')">再試行</button>
    </div>
  </fieldset>
</template>

<style scoped>
.text {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
  font-size: 0.875rem;
}
.text legend {
  padding: 0 0 4px;
}
.text label {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.text textarea,
.text input,
.text select {
  box-sizing: border-box;
  width: 100%;
  padding: 4px 6px;
  font: inherit;
}
.text textarea {
  resize: vertical;
}
.licenses {
  color: #656d76;
  font-size: 0.75rem;
}
.licenses a {
  color: inherit;
}
.licenses,
.status,
.error p {
  margin: 0;
}
.error {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  color: #cf222e;
  overflow-wrap: anywhere;
}
</style>
