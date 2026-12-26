<script setup lang="ts">
import { ElCollapse, ElCollapseItem } from "element-plus";
import { ref } from "vue";
import type { PlateParams } from "../model/plate";
import { rangeOf } from "../model/plateRange";
import type { NumberKey } from "../model/plateRange";
import NumberField from "./NumberField.vue";

interface Field {
  key: NumberKey;
  label: string;
  tip: string;
  controls: boolean;
}

const { title, fields, params } = defineProps<{
  title: string;
  fields: readonly Field[];
  params: PlateParams;
}>();
const emit = defineEmits<{ change: [change: Partial<PlateParams>] }>();
const open = ref<string[]>([]);
</script>

<template>
  <ElCollapse v-model="open" class="number-fold">
    <ElCollapseItem name="fields" :title="`${title} (mm)`">
      <NumberField
        v-for="field in fields"
        :key="field.key"
        :controls="field.controls"
        :label="field.label"
        :model-value="params[field.key]"
        :range="rangeOf(field.key, params.tab)"
        :tip="field.tip"
        @update:model-value="(mm) => emit('change', { [field.key]: mm })"
      />
    </ElCollapseItem>
  </ElCollapse>
</template>
