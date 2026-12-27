<script setup lang="ts">
import { ElConfigProvider } from "element-plus";
import ja from "element-plus/es/locale/lang/ja";
import { computed, ref } from "vue";
import HelpDrawer from "./components/HelpDrawer.vue";
import OutputDock from "./components/OutputDock.vue";
import PlateNotice from "./components/PlateNotice.vue";
import PlatePreview from "./components/PlatePreview.vue";
import SettingsPanel from "./components/SettingsPanel.vue";
import { usePlate } from "./composables/usePlate";
import { defaultColors } from "./model/plateColor";

const plate = usePlate();
const { params, core, font } = plate;
const { version, result, error, fatal, stale, busy, retryable, retrying, loadedBytes } = core;
const { loading: fontLoading, error: fontError } = font;

const colors = ref(defaultColors);
// 多色（AMS）のプリンターで刷る
const ams = ref(false);
const helpOpen = ref(false);

const filled = computed(() => plate.logo.logo.value !== undefined || plate.hasText.value);
const warnings = computed(() => (stale.value ? undefined : result.value?.warnings));
const failures = computed(() => [
  ...(fatal.value ? [{ message: fatal.value, retry: core.retry }] : []),
  // コアが止まっているときの再試行は、上の 1 つにする
  ...(error.value
    ? [{ message: error.value, retry: retryable.value && !fatal.value ? core.retry : undefined }]
    : []),
  ...(fontError.value ? [{ message: fontError.value, retry: font.retry }] : []),
]);

const progress = computed(() => {
  if (version.value === undefined && !fatal.value) {
    const loaded = loadedBytes.value;
    const size = loaded === undefined ? "" : `（${Math.round(loaded / 1024)} KiB）`;
    return `準備しています…${size}`;
  }
  if (retrying.value) {
    return "再試行しています…";
  }
  return fontLoading.value ? "フォントを読み込んでいます…" : "";
});
</script>

<template>
  <ElConfigProvider :locale="ja">
    <div class="app">
      <header class="top">
        <h1>plate-forge</h1>
        <button type="button" class="help" @click="helpOpen = true">ヘルプ</button>
      </header>
      <SettingsPanel v-model:ams="ams" v-model:colors="colors" class="side" :plate="plate" />
      <main class="view">
        <PlatePreview :colors="colors" :parts="result?.parts ?? []" :stale="stale">
          <template #notice>
            <PlateNotice
              :failures="failures"
              :filled="filled"
              :params="params"
              :warnings="warnings"
              @fix="(change) => Object.assign(params, change)"
            />
          </template>
          <template #status>
            <p class="note" :class="{ empty: !progress }" role="status">{{ progress }}</p>
            <!-- 入力のたびに出るので、読み上げない -->
            <p v-if="busy && !progress" aria-hidden="true" class="note">生成中…</p>
          </template>
        </PlatePreview>
      </main>
      <OutputDock :ams="ams" class="dock" :filled="filled" :plate="plate" />
      <HelpDrawer :open="helpOpen" :version="version" @close="helpOpen = false" />
    </div>
  </ElConfigProvider>
</template>

<style scoped>
.app {
  display: grid;
  grid-template: auto minmax(0, 1fr) auto / 320px minmax(0, 1fr);
  height: 100vh;
  height: 100dvh;
}
.top {
  display: flex;
  grid-column: 1 / -1;
  align-items: center;
  justify-content: space-between;
  padding: 8px 20px;
  border-bottom: 1px solid var(--line);
  background: var(--panel);
}
.help {
  padding: 4px 14px;
  border: 1px solid var(--control-line);
  border-radius: 8px;
  background: var(--panel);
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.side {
  grid-row: 2 / 4;
  min-width: 0;
  overflow-y: auto;
  border-right: 1px solid var(--line);
  background: var(--panel);
}
.side > * + * {
  border-top: 1px solid var(--line);
}
.view {
  min-width: 0;
  min-height: 0;
  background: var(--view);
}
/* display: none にすると、次に入る文が読み上げられない */
.empty {
  position: absolute;
  clip-path: inset(50%);
}
.dock {
  display: grid;
  grid-template-columns: minmax(250px, 1fr) minmax(0, 1.5fr);
  border-top: 1px solid var(--line);
  background: var(--panel);
}
.dock > * {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  padding: 12px 20px 14px;
}
.dock > * + * {
  border-left: 1px solid var(--line);
}
@media (pointer: coarse) {
  .help {
    min-height: 44px;
  }
}
@media (max-width: 900px) {
  .dock {
    grid-template-columns: minmax(0, 1fr);
  }
  .dock > * + * {
    border-top: 1px solid var(--line);
    border-left: 0;
  }
}
/* 低い画面では、ページごとスクロールし、3D だけを画面に残す */
@media (min-width: 641px) and (max-height: 520px) {
  .app {
    grid-template-rows: auto auto auto;
    height: auto;
  }
  .side {
    grid-row: 2;
  }
  .view {
    position: sticky;
    top: 0;
    height: 100vh;
    height: 100dvh;
  }
  .dock {
    position: relative;
    z-index: 2;
    grid-column: 1 / -1;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.5fr);
  }
  .dock > * + * {
    border-top: 0;
    border-left: 1px solid var(--line);
  }
}
/* スマホでは縦に並べ、3D を上に固定する */
@media (max-width: 640px) {
  .app {
    display: flex;
    flex-direction: column;
    height: auto;
  }
  .top {
    order: -2;
  }
  .view {
    position: sticky;
    top: 0;
    z-index: 3;
    flex: none;
    order: -1;
    height: 34vh;
  }
  .side {
    border-right: 0;
  }
  .dock {
    padding-bottom: 20px;
  }
}
</style>
