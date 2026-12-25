<script setup lang="ts">
import { computed, useTemplateRef } from "vue";
import type { LogoArea } from "../model/plate";

const { name, reading, error, area } = defineProps<{
  name: string | undefined;
  reading: string | undefined;
  error: string | undefined;
  // 選べないロゴなら undefined
  area: LogoArea | undefined;
}>();
const emit = defineEmits<{
  select: [file: File];
  clear: [];
  "update:area": [value: LogoArea];
}>();
const chosenArea = computed({
  get: () => area,
  set: (value) => value && emit("update:area", value),
});
const areas: Record<LogoArea, string> = {
  auto: "自動",
  dark: "濃い所",
  different: "背景と違う色",
};

const input = useTemplateRef<HTMLInputElement>("input");
const chooseButton = useTemplateRef<HTMLButtonElement>("chooseButton");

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
  // 押したボタンは消えるので、キーボードの位置を残す
  chooseButton.value?.focus();
  emit("clear");
}
</script>

<template>
  <fieldset class="logo">
    <legend>ロゴ（SVG・PNG・JPG）</legend>
    <!-- 標準の表示は、値を消すと選んだ後でも「選択されていません」になるので、ボタンと名前を自前で出す -->
    <input
      ref="input"
      accept=".svg,.png,.jpg,.jpeg,image/svg+xml,image/png,image/jpeg"
      aria-label="ロゴのファイル"
      hidden
      name="logo"
      type="file"
      @change="onChange"
    />
    <p id="logo-name" class="name" role="status">
      <template v-if="reading">{{ reading }} を読み込んでいます…</template>
      <template v-else>{{ name ?? "選んでいません" }}</template>
    </p>
    <div class="buttons">
      <button ref="chooseButton" type="button" aria-describedby="logo-name" @click="input?.click()">
        ファイルを選ぶ
      </button>
      <button v-if="name || reading" type="button" @click="onClear">ロゴを外す</button>
    </div>
    <label v-if="area" class="area">
      盛り上げる所
      <select v-model="chosenArea" name="logoArea">
        <option v-for="(label, id) in areas" :key="id" :value="id">{{ label }}</option>
      </select>
    </label>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
  </fieldset>
</template>

<style scoped>
.logo {
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
  font-size: 0.875rem;
}
.logo legend {
  padding: 0;
}
.name {
  margin: 4px 0;
  overflow-wrap: anywhere;
}
.buttons {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.area {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 8px;
}
.area select {
  box-sizing: border-box;
  width: 100%;
  padding: 4px 6px;
  font: inherit;
}
.error {
  margin: 8px 0 0;
  color: #cf222e;
  overflow-wrap: anywhere;
}
</style>
