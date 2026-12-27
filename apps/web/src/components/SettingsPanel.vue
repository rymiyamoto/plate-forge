<script setup lang="ts">
import type { Plate } from "../composables/usePlate";
import type { PlateParams } from "../model/plate";
import type { PlateColors } from "../model/plateColor";
import ColorPicker from "./ColorPicker.vue";
import LogoPicker from "./LogoPicker.vue";
import PrinterPicker from "./PrinterPicker.vue";
import ShapeFields from "./ShapeFields.vue";
import TextEditor from "./TextEditor.vue";

const { plate, colors, ams } = defineProps<{
  // 画面を開いているあいだ同じもの
  plate: Plate;
  colors: PlateColors;
  ams: boolean;
}>();
const emit = defineEmits<{
  "update:colors": [colors: PlateColors];
  "update:ams": [ams: boolean];
}>();

const { params, fontId, hasText, areaSelectable } = plate;
const { logo, reading, error, select, clear } = plate.logo;

function change(values: Partial<PlateParams>) {
  Object.assign(params, values);
}
</script>

<template>
  <aside aria-label="プレートの設定" class="settings">
    <LogoPicker
      :area="areaSelectable ? params.logoArea : undefined"
      :error="error"
      :name="logo?.name"
      :reading="reading"
      @clear="clear"
      @select="select"
      @update:area="(logoArea) => change({ logoArea })"
    />
    <TextEditor
      :font="fontId"
      :has-text="hasText"
      :text="params.text"
      :text-mm="params.textMm"
      @update:font="(id) => (fontId = id)"
      @update:text="(text) => change({ text })"
      @update:text-mm="(textMm) => change({ textMm })"
    />
    <ColorPicker :colors="colors" @update:colors="(value) => emit('update:colors', value)" />
    <ShapeFields :params="params" @change="change" />
    <PrinterPicker
      :ams="ams"
      :params="params"
      @change="change"
      @update:ams="(value) => emit('update:ams', value)"
    />
  </aside>
</template>

<style scoped>
.settings > * + * {
  border-top: 1px solid var(--line);
}
</style>
