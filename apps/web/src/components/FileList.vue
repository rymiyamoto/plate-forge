<script setup lang="ts">
import { ElAlert, ElButton } from "element-plus";
import type { Message } from "../model/message";
import type { ExportFormat } from "../model/plate";
import HelpTip from "./HelpTip.vue";

interface File {
  format: ExportFormat;
  name: string;
  what: string;
}

const { files, ready, exporting, error, towerFits } = defineProps<{
  files: File[];
  ready: boolean;
  // 書き出しているファイルの名前
  exporting: string | undefined;
  error: Message | undefined;
  // 多色で、プライムタワーを置く空きがある
  towerFits: boolean;
}>();
const emit = defineEmits<{ export: [format: ExportFormat] }>();

function save(format: ExportFormat) {
  if (ready) {
    emit("export", format);
  }
}
</script>

<template>
  <div class="files">
    <h2>
      生成ファイル<HelpTip
        v-if="files.some((f) => f.format === 'stand')"
        label="スタンド"
        topic="stand"
      />
    </h2>
    <div v-for="(file, i) in files" :key="file.format" class="output">
      <span><b>{{ file.name }}</b> <small>{{ file.what }}</small></span>
      <!-- disabled だと、押した直後に押せなくなってキーボードの位置を失う -->
      <ElButton
        :aria-disabled="!ready"
        :aria-label="`${file.name} を保存`"
        :type="i === 0 ? 'primary' : 'default'"
        @click="save(file.format)"
      >
        保存
      </ElButton>
    </div>
    <p v-if="towerFits" class="hint">
      Bambu Studio で開いたら、A キー（全てをレイアウト）でプライムタワーから離してください
    </p>
    <p class="hint" role="status">{{ exporting ? `${exporting} を書き出しています…` : "" }}</p>
    <ElAlert v-if="error" :closable="false" show-icon type="error">
      <template #title>
        {{ error.title }}
        <p v-for="line in error.details" :key="line">{{ line }}</p>
      </template>
    </ElAlert>
  </div>
</template>

<style scoped>
b {
  font-weight: 600;
}
</style>
