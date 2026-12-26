<script setup lang="ts">
import { ElAlert, ElButton } from "element-plus";
import { computed, ref } from "vue";
import { failed, fixes, notices } from "./store";
const open = ref(false);
// たたんだあとに別の注意が出たら、また開いて見せる
const folded = ref("");
const key = computed(() => notices.value.join("|"));
const small = computed(() => !failed.value && folded.value === key.value);
// 最初の 1 文が何が起きているか、残りが直し方になっている
// 画面には句点を出さず、1 文ごとに行を分ける。かっこの中の句点では分けない
const list = computed(() => notices.value.map((n) => { const [head = "", ...rest] = n.split(/。(?![^（]*）)/u).filter(Boolean); return { head, rest }; }));
const more = computed(() => list.value.some((n) => n.rest.length));
</script>
<template>
  <button v-if="list.length && small" type="button" class="chip" :aria-label="`注意が ${list.length} 件あります。開く`" @click="folded = ''"><i aria-hidden="true">!</i>注意 {{ list.length }} 件</button>
  <ElAlert v-else-if="list.length" class="notice" :type="failed ? 'error' : 'warning'" show-icon :closable="false" :role="failed ? 'alert' : 'status'">
    <template #title><ul><li v-for="n in list" :key="n.head">{{ n.head }}<template v-if="open"><p v-for="r in n.rest" :key="r">{{ r }}</p></template></li></ul><div class="acts"><ElButton v-for="x in fixes" :key="x.label" @click="x.run">{{ x.label }}</ElButton><ElButton v-if="more" link @click="open = !open">{{ open ? "説明を閉じる" : "くわしく" }}</ElButton><ElButton v-if="!failed" link @click="folded = key">小さくする</ElButton></div></template>
  </ElAlert>
</template>
