<script setup lang="ts">
import { ElConfigProvider } from "element-plus";
import ja from "element-plus/es/locale/lang/ja";
</script>

<template>
  <ElConfigProvider :locale="ja"><slot /></ElConfigProvider>
</template>
