<script setup lang="ts">
import { computed } from "vue";
import { plateSizeOf, plateSizes } from "../model/plateSize";
import type { PlateSizeMm } from "../model/plateSize";

const { widthMm, heightMm } = defineProps<{ widthMm: number; heightMm: number }>();
const emit = defineEmits<{ select: [mm: PlateSizeMm] }>();
const chosen = computed(() => plateSizeOf(widthMm, heightMm));
</script>

<template>
  <fieldset class="sizes">
    <legend>プレートの大きさ</legend>
    <label v-for="s in plateSizes" :key="s.mm">
      <input
        name="plateSize"
        type="radio"
        :checked="s.mm === chosen"
        :value="s.mm"
        @change="emit('select', s.mm)"
      />
      <span>{{ s.label }} {{ s.mm }} × {{ s.mm }} mm<small v-if="'note' in s">{{ s.note }}</small></span>
    </label>
  </fieldset>
</template>

<style scoped>
.sizes {
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
  font-size: 0.875rem;
}
.sizes legend {
  padding: 0;
}
.sizes label {
  display: flex;
  align-items: baseline;
  gap: 4px;
  margin-top: 4px;
}
.sizes small {
  display: block;
  color: #656d76;
}
</style>
