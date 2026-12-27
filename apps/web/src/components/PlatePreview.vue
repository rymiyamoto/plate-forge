<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";

import { logFailure } from "../model/logFailure";
import type { PlatePart } from "../model/plate";
import type { PlateColors } from "../model/plateColor";
import { plateLabel } from "../preview/plateLabel";
import { createPlateScene } from "../preview/plateScene";
import type { PlateScene } from "../preview/plateScene";
import { readSceneColors } from "../preview/sceneColors";

const { parts, colors, stale } = defineProps<{
  parts: PlatePart[];
  colors: PlateColors;
  stale: boolean;
}>();

const container = ref<HTMLDivElement>();
const webglFailed = ref(false);
const contextLost = ref(false);
// 数秒で戻る想定の数倍待っても戻らなければ、再読み込みを勧める
const contextLostHintMs = 10_000;
const contextLostLong = ref(false);
let contextLostTimer: ReturnType<typeof setTimeout> | undefined;

let scene: PlateScene | undefined;
let observer: ResizeObserver | undefined;
let darkScheme: MediaQueryList | undefined;

function show() {
  scene?.show(parts, colors);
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

function recolor() {
  scene?.recolor(readSceneColors());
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
    scene = createPlateScene(window.devicePixelRatio, readSceneColors());
  } catch (error) {
    logFailure("WebGL を使えません", error);
    webglFailed.value = true;
    return;
  }
  scene.canvas.setAttribute("role", "img");
  el.append(scene.canvas);
  scene.canvas.addEventListener("webglcontextlost", onContextLost);
  scene.canvas.addEventListener("webglcontextrestored", onContextRestored);
  darkScheme = matchMedia("(prefers-color-scheme: dark)");
  darkScheme.addEventListener("change", recolor);
  observer = new ResizeObserver(resize);
  observer.observe(el);
  resize();
  show();
});

watch(() => parts, show);
watch(
  () => colors,
  () => scene?.paint(colors),
);
watch(() => stale, label);

onBeforeUnmount(() => {
  observer?.disconnect();
  darkScheme?.removeEventListener("change", recolor);
  clearTimeout(contextLostTimer);
  scene?.canvas.removeEventListener("webglcontextlost", onContextLost);
  scene?.canvas.removeEventListener("webglcontextrestored", onContextRestored);
  scene?.dispose();
});
</script>

<template>
  <div ref="container" class="preview" :class="{ stale: stale && parts.length > 0 }">
    <!-- 上に知らせ、下に状態を置き、低い画面でも重ねずに知らせのほうをスクロールさせる -->
    <div class="overlay">
      <slot name="notice" />
      <div class="notes">
        <p v-if="webglFailed" class="note error" role="alert">3D 表示を利用できません<br>ブラウザを更新するか、別のブラウザで開いてください</p>
        <p v-else-if="contextLost" class="note stale-note">
          <template v-if="contextLostLong">3D 表示が停止しました<br>ページを再読み込みしてください</template>
          <template v-else>3D 表示が一時的に停止しました<br>復帰を待っています</template>
        </p>
        <p v-else-if="stale && parts.length > 0" class="note stale-note"
        >変更前の内容を表示しています</p>
        <slot name="status" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.preview {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
}
.preview.stale :deep(canvas) {
  opacity: var(--stale-opacity);
  filter: grayscale(1);
}
/* 重なりのない所は、下の 3D を回せるように通す */
.overlay {
  position: absolute;
  inset: 12px;
  z-index: 1;
  display: flex;
  flex-direction: column;
  gap: 8px;
  pointer-events: none;
}
.notes {
  display: flex;
  flex: none;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  margin-top: auto;
}
.notes :deep(.note) {
  margin: 0;
  padding: 4px 10px;
  border-radius: 6px;
  background: var(--panel);
  font-size: 13px;
  overflow-wrap: anywhere;
}
.notes .stale-note {
  background: var(--warn-bg);
  color: var(--warn-ink);
}
.notes .error {
  background: var(--error-bg);
  color: var(--error-ink);
}
</style>
