<script setup lang="ts">
import { ElInput, ElOption, ElSelect } from "element-plus";
import { fonts } from "../model/font";
import type { FontId } from "../model/font";
import { rangeOf } from "../model/plateRange";
import NumberField from "./NumberField.vue";
import SmoothHeight from "./SmoothHeight.vue";

// 名前付きの defineModel は、Stryker が名前を式に置き換えると Vue のコンパイラが通らない
const { text, textMm, font, hasText } = defineProps<{
  text: string;
  textMm: number;
  font: FontId;
  // フォントと大きさが効く
  hasText: boolean;
}>();
const emit = defineEmits<{
  "update:text": [value: string];
  "update:textMm": [value: number];
  "update:font": [value: FontId];
}>();
</script>

<template>
  <section class="section">
    <h2>文字</h2>
    <ElInput
      aria-label="文字"
      :model-value="text"
      name="text"
      placeholder="文字を入力（改行できます）"
      :rows="2"
      type="textarea"
      @update:model-value="(value) => emit('update:text', String(value))"
    />
    <SmoothHeight>
      <template v-if="hasText">
        <div class="field">
          <span class="label">フォント</span>
          <ElSelect
            aria-label="フォント"
            :model-value="font"
            @update:model-value="(value) => emit('update:font', value as FontId)"
          >
            <ElOption v-for="(f, id) in fonts" :key="id" :label="f.label" :value="id" />
          </ElSelect>
        </div>
        <NumberField
          controls
          label="文字の大きさ"
          :model-value="textMm"
          :range="rangeOf('textMm', false)"
          tip="6 mm 以上がおすすめ"
          @update:model-value="(mm) => emit('update:textMm', mm)"
        />
      </template>
    </SmoothHeight>
  </section>
</template>
