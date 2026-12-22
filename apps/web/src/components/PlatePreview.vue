<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";

import type { PlatePart } from "../model/plate";
import { plateLabel } from "../preview/plateLabel";
import { createPlateScene } from "../preview/plateScene";
import type { PlateScene } from "../preview/plateScene";

// 既定値を変異させると、defineProps がローカルの値を参照するとして Vue のコンパイラが通らない
// Stryker disable next-line all
const { parts, stale = false } = defineProps<{ parts: PlatePart[]; stale?: boolean }>();

const container = ref<HTMLDivElement>();
const webglError = ref<string>();
const contextLost = ref(false);
// 数秒で戻る想定の数倍待っても戻らなければ、再読み込みを勧める
const contextLostHintMs = 10_000;
const contextLostLong = ref(false);
let contextLostTimer: ReturnType<typeof setTimeout> | undefined;

let scene: PlateScene | undefined;
let observer: ResizeObserver | undefined;

function show() {
  scene?.show(parts);
  label();
}

function label() {
  scene?.canvas.setAttribute("aria-label", plateLabel(parts, stale));
}

function onContextLost() {
  contextLost.value = true;
  clearTimeout(contextLostTimer);
  contextLostTimer = setTimeout(() => (contextLostLong.value = true), contextLostHintMs);
}

// three.js は状態を作り直すが描き直さない（three.js のリスナーが先に呼ばれる）
function onContextRestored() {
  contextLost.value = false;
  contextLostLong.value = false;
  clearTimeout(contextLostTimer);
  scene?.render();
}

function resize() {
  const el = container.value;
  if (el) {
    scene?.resize(el.clientWidth, el.clientHeight);
  }
}

onMounted(() => {
  const el = container.value;
  // マウントの後なのでテンプレートの ref は入っている。型の上で undefined を外す
  if (!el) {
    return;
  }
  try {
    scene = createPlateScene(window.devicePixelRatio);
  } catch (error) {
    webglError.value = `3D の表示（WebGL）を使えません: ${error instanceof Error ? error.message : String(error)}`;
    return;
  }
  scene.canvas.setAttribute("role", "img");
  el.append(scene.canvas);
  scene.canvas.addEventListener("webglcontextlost", onContextLost);
  scene.canvas.addEventListener("webglcontextrestored", onContextRestored);
  observer = new ResizeObserver(resize);
  observer.observe(el);
  resize();
  show();
});

watch(() => parts, show);
watch(() => stale, label);

onBeforeUnmount(() => {
  observer?.disconnect();
  clearTimeout(contextLostTimer);
  scene?.canvas.removeEventListener("webglcontextlost", onContextLost);
  scene?.canvas.removeEventListener("webglcontextrestored", onContextRestored);
  scene?.dispose();
});
</script>

<template>
  <div ref="container" class="preview" :class="{ stale: stale && parts.length > 0 }">
    <p v-if="webglError" class="error" role="alert">{{ webglError }}</p>
    <p v-else-if="contextLost" class="stale-note">
      <template v-if="contextLostLong"
      >3D の表示が使えなくなり、戻りません。ページを再読み込みしてください</template>
      <template v-else>3D の表示が一時的に使えなくなりました。戻るのを待っています</template>
    </p>
    <p v-else-if="stale && parts.length > 0" class="stale-note">前の入力の結果を表示しています</p>
  </div>
</template>

<style scoped>
.preview {
  position: relative;
  width: 100%;
  height: 100%;
  min-height: 320px;
  overflow: hidden;
}
.preview.stale :deep(canvas) {
  opacity: 0.35;
  filter: grayscale(1);
}
.stale-note {
  position: absolute;
  top: 12px;
  left: 12px;
  margin: 0;
  padding: 4px 8px;
  background: #fff8c5;
  border: 1px solid #d4a72c;
  border-radius: 4px;
  font-size: 0.875rem;
}
.error {
  color: #cf222e;
  padding: 16px;
}
</style>
