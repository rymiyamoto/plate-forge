<script setup lang="ts">
import { ElAlert, ElButton, ElSegmented } from "element-plus";
import { computed, useTemplateRef } from "vue";
import type { Message } from "../model/message";
import type { LogoArea } from "../model/plate";
import HelpTip from "./HelpTip.vue";
import SmoothHeight from "./SmoothHeight.vue";

const { name, reading, error, area } = defineProps<{
  name: string | undefined;
  reading: string | undefined;
  error: Message | undefined;
  // 選べないロゴなら undefined
  area: LogoArea | undefined;
}>();
const emit = defineEmits<{
  select: [file: File];
  clear: [];
  "update:area": [value: LogoArea];
}>();

const areas: { value: LogoArea; label: string }[] = [
  { value: "auto", label: "自動" },
  { value: "dark", label: "濃い部分" },
  { value: "different", label: "背景以外" },
];
const chosen = computed(() => name !== undefined || reading !== undefined);
const status = computed(() =>
  reading === undefined ? (name ?? "") : `${reading} を読み込んでいます…`,
);

const input = useTemplateRef<HTMLInputElement>("input");
const section = useTemplateRef<HTMLElement>("section");

function onChange(ev: Event) {
  const el = ev.target as HTMLInputElement;
  const file = el.files?.[0];
  // 残しておくと、同じファイルを選び直しても change が起きない
  el.value = "";
  if (file) {
    emit("select", file);
  }
}

function onClear() {
  // 押したボタンは消えるので、キーボードの位置を選ぶボタンに残す
  section.value?.querySelector("button")?.focus();
  emit("clear");
}
</script>

<template>
  <section ref="section" class="section">
    <h2>画像</h2>
    <input
      ref="input"
      accept=".svg,.png,.jpg,.jpeg,image/svg+xml,image/png,image/jpeg"
      aria-label="画像ファイル"
      hidden
      name="logo"
      type="file"
      @change="onChange"
    />
    <div class="file" :class="{ chosen }">
      <span class="name" role="status">{{ status }}</span>
      <!-- 選ぶ前と後で同じボタンのままにし、選んだあともキーボードの位置を失わせない -->
      <ElButton
        :aria-label="chosen ? '画像を変更' : undefined"
        :link="chosen"
        :type="chosen ? 'primary' : 'default'"
        @click="input?.click()"
      >
        {{ chosen ? "変更" : "ファイルを選択（SVG・PNG・JPG）" }}
      </ElButton>
      <ElButton v-if="chosen" aria-label="画像を削除" link type="primary" @click="onClear"
      >削除</ElButton>
    </div>
    <SmoothHeight>
      <ElAlert v-if="error" :closable="false" show-icon type="error">
        <template #title>
          {{ error.title }}
          <p v-for="line in error.details" :key="line">{{ line }}</p>
        </template>
      </ElAlert>
      <div v-if="area" class="field">
        <span class="label">ロゴにする部分<HelpTip label="ロゴにする部分" topic="area" /></span>
        <ElSegmented
          aria-label="ロゴにする部分"
          block
          :model-value="area"
          :options="areas"
          @update:model-value="(value) => emit('update:area', value as LogoArea)"
        />
      </div>
    </SmoothHeight>
  </section>
</template>

<style scoped>
.file {
  display: flex;
  align-items: center;
  gap: 10px;
}
.file .el-button {
  flex: 1 1 auto;
  margin-left: 0;
}
/* スクロールバーが幅を取る環境では、文字の左右の余白を詰めて欄に収める */
.file:not(.chosen) .el-button {
  min-width: 0;
}
.file.chosen .el-button {
  flex: none;
}
.name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.chosen .name {
  flex: 1;
}
/* 隠すと、次に入る文が読み上げられない。間だけを詰める */
.name:empty {
  position: absolute;
}
</style>
