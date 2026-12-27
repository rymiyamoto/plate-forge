<script setup lang="ts">
import { ElDrawer } from "element-plus";
import { helpTopics } from "./helpTopics";

const { open, version } = defineProps<{
  open: boolean;
  // コアの版。読み込むまでは無い
  version: string | undefined;
}>();
const emit = defineEmits<{ close: [] }>();

// 値は vite.config.ts の define が入れる
declare const BUILD_STAMP: string;
const stamp = BUILD_STAMP;
// build は .github/ISSUE_TEMPLATE/bug_report.yml の欄の id
const issueUrl = `https://github.com/rymiyamoto/plate-forge/issues/new/choose?build=${encodeURIComponent(stamp)}`;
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
    <section>
      <h3>お問い合わせ</h3>
      <ul>
        <li><a href="https://x.com/rymiyamoto129" rel="noopener noreferrer" target="_blank"
          >X（@rymiyamoto129）</a></li>
        <!-- eslint-disable-next-line vue/no-unsafe-url -- 行き先は固定で、変わるのはエンコードした値だけ。この規則は固定の文字列でも指摘する -->
        <li><a :href="issueUrl" rel="noopener noreferrer" target="_blank">不具合の報告・要望（GitHub）</a></li>
        <li><a
            href="https://github.com/rymiyamoto/plate-forge"
            rel="noopener noreferrer"
            target="_blank"
          >ソースコード（GitHub）</a></li>
      </ul>
    </section>
    <p>更新 {{ stamp }}</p>
  </ElDrawer>
</template>

<style scoped>
details,
section {
  padding: 0 20px;
  border-top: 1px solid var(--line);
  color: var(--ink);
}
summary,
h3 {
  padding: 11px 0;
  font-weight: 600;
}
summary {
  cursor: pointer;
}
h3 {
  margin: 0;
  font-size: inherit;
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
p {
  margin: 0;
  padding: 0 20px 14px;
  color: var(--sub);
  font-size: 12px;
}
</style>
