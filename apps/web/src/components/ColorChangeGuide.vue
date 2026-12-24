<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from "vue";

const { heightMm, thin, gcode, ready } = defineProps<{
  heightMm: number;
  // 盛り上げが積層ピッチより薄く、盛り上げの層ができるとは限らない
  thin: boolean;
  gcode: string;
  ready: boolean;
}>();

const start = computed(() => {
  const layer = `上の面が高さ ${heightMm} mm の層から始まります。`;
  return thin
    ? `盛り上げが積層ピッチより薄いので、盛り上げが 1 層も刷られず、次の行でも止まらないことがあります。刷られるときは、${layer}`
    : `盛り上げは、${layer}`;
});

const id = useId();
const line = useTemplateRef<HTMLTextAreaElement>("line");
const message = ref("");

watch(
  () => gcode,
  () => (message.value = ""),
);

async function copy() {
  if (!ready) {
    return;
  }
  const copied = gcode;
  let text = "コピーしました";
  try {
    // 許可されていないか、https でないと使えない
    await navigator.clipboard.writeText(copied);
  } catch {
    line.value?.focus();
    line.value?.select();
    text = "コピーできませんでした。選んである行を、キーボードか右クリックでコピーしてください";
  }
  // 待つあいだに行が変わっていたら、写したのは古い行
  if (copied === gcode) {
    message.value = text;
  }
}
</script>

<template>
  <section class="guide" :aria-labelledby="`${id}-title`">
    <h2 :id="`${id}-title`">単色機（STL）での色替え</h2>
    <p :id="`${id}-help`">
      {{ start }}Bambu Studio の「Layer change G-code」の末尾に次の行を足すと、この層の前で一時停止するので、フィラメントを替えてください。既にある内容は消さずに残します。
    </p>
    <textarea
      ref="line"
      aria-label="Layer change G-code に足す行"
      :aria-describedby="`${id}-help`"
      readonly
      rows="3"
      spellcheck="false"
      :value="gcode"
    />
    <button type="button" :aria-disabled="!ready" @click="copy">行をコピー</button>
    <p aria-live="polite" class="status">{{ message }}</p>
    <p>
      足した行はプリンターの設定に残り、次の造形でも同じ高さで止まります。刷り終わったら、足した行だけを消してください。
    </p>
    <p>
      積層ピッチと初層の高さは、Bambu Studio の設定に合わせてください。違うと、止まる層がずれます。AMS で 3MF を使うときは、この行は要りません。
    </p>
  </section>
</template>

<style scoped>
.guide {
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 0.875rem;
}
.guide h2 {
  margin: 0;
  font-size: 1rem;
}
.guide p {
  margin: 0;
}
.guide textarea {
  box-sizing: border-box;
  width: 100%;
  resize: vertical;
  overflow-wrap: anywhere;
}
.guide button[aria-disabled="true"] {
  opacity: 0.5;
  cursor: not-allowed;
}
</style>
