<script setup lang="ts">
import { ElSwitch } from "element-plus";
import type { PlateParams } from "../model/plate";
import NumberFold from "./NumberFold.vue";
import SizePicker from "./SizePicker.vue";

const { params } = defineProps<{ params: PlateParams }>();
const emit = defineEmits<{ change: [change: Partial<PlateParams>] }>();

const fields = [
  { key: "baseMm", label: "土台の厚さ", tip: "おすすめ 2.4〜3.0", controls: true },
  { key: "raiseMm", label: "ロゴ・文字の厚さ", tip: "おすすめ 1.6", controls: true },
] as const;
</script>

<template>
  <div class="shape">
    <SizePicker :params="params" @change="(values) => emit('change', values)" />
    <section class="section stand">
      <h2>スタンドを付ける</h2>
      <ElSwitch
        aria-label="スタンドを付ける"
        :model-value="params.tab"
        @update:model-value="(tab) => emit('change', { tab: Boolean(tab) })"
      />
    </section>
    <section class="section">
      <NumberFold
        :fields="fields"
        :params="params"
        title="厚み"
        @change="(values) => emit('change', values)"
      />
    </section>
  </div>
</template>

<style scoped>
.shape > * + * {
  padding-top: 0;
}
.stand {
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
}
</style>
