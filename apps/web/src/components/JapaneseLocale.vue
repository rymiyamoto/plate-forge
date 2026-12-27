<script setup lang="ts">
import { ElConfigProvider } from "element-plus";
import ja from "element-plus/es/locale/lang/ja";

// Element Plus の ja に英語のまま残る読み上げの名前のうち、画面に出るものだけを補う
const locale = {
  ...ja,
  el: {
    ...ja.el,
    drawer: { close: "閉じる" },
    inputNumber: { decrease: "減らす", increase: "増やす" },
  },
};
</script>

<template>
  <ElConfigProvider :locale="locale"><slot /></ElConfigProvider>
</template>
