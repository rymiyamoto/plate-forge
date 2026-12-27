<script setup lang="ts">
import { computed } from "vue";
import { boxSize, columnWidth, scaleItems } from "../content/scaleItems";

const { widthMm, heightMm } = defineProps<{ widthMm: number; heightMm: number }>();
const items = computed(() => scaleItems(widthMm, heightMm));
const label = computed(() => {
  const names = items.value.map((i) => i.name);
  return `${names.join("・")}を同じ縮尺で並べた図`;
});
</script>

<template>
  <figure class="scale">
    <!-- 線の太さの分だけ外に広げる -->
    <svg
      role="img"
      :aria-label="label"
      :viewBox="`0 -1 ${columnWidth * items.length} ${boxSize + 2}`"
    >
      <rect
        v-for="(item, i) in items"
        :key="item.name"
        :class="{ plate: i === 0 }"
        :x="item.shape.x"
        :y="item.shape.y"
        :width="item.shape.width"
        :height="item.shape.height"
        :rx="item.shape.radius"
      />
    </svg>
    <figcaption>
      <span v-for="item in items" :key="item.name">{{ item.name }}<br />{{ item.size }}</span>
      <span class="unit">同じ縮尺、単位は mm</span>
    </figcaption>
  </figure>
</template>

<style scoped>
.scale {
  max-width: 320px;
  margin: 10px auto 0;
  font-size: 0.6875rem;
  line-height: 1.4;
  text-align: center;
}
.scale svg {
  display: block;
  width: 100%;
}
.scale rect {
  fill: var(--field);
  stroke: var(--sub);
}
.scale .plate {
  fill: var(--picked-bg);
  stroke: var(--accent);
}
.scale figcaption {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  margin-top: 4px;
  overflow-wrap: anywhere;
}
.scale .unit {
  grid-column: 1 / -1;
  margin-top: 2px;
  color: var(--sub);
}
</style>
