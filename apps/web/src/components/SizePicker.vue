<script setup lang="ts">
import { ElSegmented } from "element-plus";
import { computed, ref } from "vue";
import type { PlateParams } from "../model/plate";
import { rangeOf } from "../model/plateRange";
import { plateSizeOf, plateSizes } from "../model/plateSize";
import HelpTip from "./HelpTip.vue";
import NumberField from "./NumberField.vue";
import ScaleFigure from "./ScaleFigure.vue";
import SmoothHeight from "./SmoothHeight.vue";

const { params } = defineProps<{ params: PlateParams }>();
const emit = defineEmits<{ change: [change: Partial<PlateParams>] }>();

const options = [
  ...plateSizes.map(({ label, mm }) => ({ label, value: String(mm), note: `${mm} mm` })),
  { label: "自由", value: "free", note: "mm で指定" },
];

const size = computed(() => plateSizeOf(params.widthMm, params.heightMm));
// 自由を選んだら、寸法が小・中・大と同じでも自由のままにする
const free = ref(false);
const chosen = computed(() => (free.value || !size.value ? "free" : String(size.value.mm)));
const maxHeight = computed(() => rangeOf("heightMm", params.tab).max);

function choose(value: unknown) {
  free.value = value === "free";
  if (free.value) {
    // 寸法が同じでも、自分で選んだことを伝える
    const { widthMm, heightMm } = params;
    emit("change", { widthMm, heightMm });
  } else {
    const mm = Number(value);
    emit("change", { widthMm: mm, heightMm: mm });
  }
}
</script>

<template>
  <section class="section">
    <h2>
      サイズ
      <HelpTip label="サイズ" topic="size">
        <ScaleFigure :height-mm="params.heightMm" :width-mm="params.widthMm" />
      </HelpTip>
    </h2>
    <ElSegmented
      aria-label="サイズ"
      block
      class="sizes"
      :model-value="chosen"
      :options="options"
      @update:model-value="choose"
    >
      <template #default="{ item }">
        <b>{{ (item as (typeof options)[number]).label }}</b>
        <small>{{ (item as (typeof options)[number]).note }}</small>
      </template>
    </ElSegmented>
    <SmoothHeight>
      <template v-if="chosen === 'free'">
        <NumberField
          :controls="false"
          label="横"
          :model-value="params.widthMm"
          :range="rangeOf('widthMm', params.tab)"
          :tip="`最大 ${rangeOf('widthMm', params.tab).max}`"
          @update:model-value="(widthMm) => emit('change', { widthMm })"
        />
        <NumberField
          :controls="false"
          label="縦"
          :model-value="params.heightMm"
          :range="rangeOf('heightMm', params.tab)"
          :tip="`最大 ${maxHeight}${params.tab ? '（タブの分を除く）' : ''}`"
          @update:model-value="(heightMm) => emit('change', { heightMm })"
        />
        <p class="hint">横と縦を自由に指定できます</p>
      </template>
      <p v-else class="hint">
        横 {{ params.widthMm }} × 縦 {{ params.heightMm }} mm<br />{{ size?.like }}
      </p>
    </SmoothHeight>
  </section>
</template>

<style scoped>
.sizes :deep(.el-segmented__item) {
  min-height: 52px;
}
.sizes :deep(.el-segmented__item-label) {
  display: flex;
  flex-direction: column;
  align-items: center;
  line-height: 1.35;
  white-space: nowrap;
}
.sizes small {
  color: inherit;
}
</style>
