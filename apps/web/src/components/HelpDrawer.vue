<script setup lang="ts">
import { ElDrawer } from "element-plus";
import { helpTopics } from "./helpTopics";

const { open, version } = defineProps<{
  open: boolean;
  // コアの版。読み込むまでは無い
  version: string | undefined;
}>();
const emit = defineEmits<{ close: [] }>();
</script>

<template>
  <ElDrawer
    append-to-body
    direction="rtl"
    modal-class="help-drawer"
    :model-value="open"
    size="min(360px, 100%)"
    title="ヘルプ"
    @update:model-value="emit('close')"
  >
    <details v-for="(topic, id) in helpTopics" :key="id" name="help" :open="id === 'about'">
      <summary>{{ topic.title }}</summary>
      <ul>
        <li v-for="line in topic.lines" :key="line">{{ line }}</li>
        <template v-if="id === 'about'">
          <li>バージョン：{{ version ?? "読み込み中" }}</li>
          <li><a href="/THIRD_PARTY_LICENSES.txt" target="_blank"
            >使用しているソフトウェアのライセンス</a></li>
          <li><a href="/fonts/MPLUSRounded1c-Bold-1.060-OFL.txt" target="_blank"
            >M PLUS Rounded 1c のライセンス</a></li>
          <li><a href="/fonts/ZenMaruGothic-Bold-1.001-OFL.txt" target="_blank"
            >Zen Maru Gothic のライセンス</a></li>
          <li><a href="/fonts/NotoSansJP-Bold-2.004-OFL.txt" target="_blank"
            >Noto Sans JP のライセンス</a></li>
        </template>
      </ul>
    </details>
  </ElDrawer>
</template>

<style scoped>
details {
  padding: 0 20px;
  border-top: 1px solid var(--line);
  color: var(--ink);
}
summary {
  padding: 11px 0;
  font-weight: 600;
  cursor: pointer;
}
ul {
  display: grid;
  gap: 6px;
  margin: 0 0 14px;
  padding-left: 18px;
}
a {
  color: var(--accent);
}
</style>
