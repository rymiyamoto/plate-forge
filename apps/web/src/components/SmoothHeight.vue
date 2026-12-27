<script setup lang="ts">
import { onBeforeUpdate, onUpdated, useTemplateRef } from "vue";
import { reducedMotion } from "../model/reducedMotion";

const box = useTemplateRef<HTMLElement>("box");
const content = useTemplateRef<HTMLElement>("content");
const timing = { duration: 220, easing: "ease-out" };

let height = 0;
let children = new Set<Element>();
let moving: Animation | undefined;

const heightOf = () => box.value?.getBoundingClientRect().height ?? 0;

// 動いている途中なら、いま見えている高さから続ける
onBeforeUpdate(() => {
  height = heightOf();
  children = new Set(content.value?.children);
});

onUpdated(() => {
  moving?.cancel();
  if (reducedMotion()) {
    return;
  }
  const next = heightOf();
  if (next !== height) {
    // hidden だと、中にフォーカスが移ったときに中身がずれる
    moving = box.value?.animate(
      [
        { height: `${height}px`, overflow: "clip" },
        { height: `${next}px`, overflow: "clip" },
      ],
      timing,
    );
  }
  for (const child of content.value?.children ?? []) {
    if (!children.has(child)) {
      child.animate([{ opacity: 0 }, { opacity: 1 }], timing);
    }
  }
});
</script>

<template>
  <div ref="box" class="smooth">
    <div ref="content" class="content">
      <slot />
    </div>
  </div>
</template>

<style scoped>
/* 中身が空のときに、親の gap だけが残らないようにする */
.smooth {
  --gap: 8px;

  min-width: 0;
  margin-top: calc(-1 * var(--gap));
}
.content {
  display: flex;
  flex-direction: column;
  gap: var(--gap);
}
.content:not(:empty) {
  padding-top: var(--gap);
}
</style>
