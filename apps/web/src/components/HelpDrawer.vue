<script setup lang="ts">
import { ElCollapse, ElCollapseItem, ElDrawer } from "element-plus";
import { helpTopics } from "../content/helpTopics";

const { open } = defineProps<{
  open: boolean;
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
    <ElCollapse accordion model-value="about">
      <ElCollapseItem v-for="(topic, id) in helpTopics" :key="id" :name="id" :title="topic.title">
        <ul>
          <li v-for="line in topic.lines" :key="line">{{ line }}</li>
          <template v-if="id === 'about'">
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
      </ElCollapseItem>
    </ElCollapse>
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
section {
  padding: 0 20px;
  border-top: 1px solid var(--line);
  color: var(--ink);
}
h3 {
  margin: 0;
  padding: 11px 0;
  font-size: inherit;
  font-weight: 600;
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
