<script setup lang="ts">
import { ElButton } from "element-plus";
import { ui } from "./store";
const { main = false } = defineProps<{ main?: boolean }>();
</script>
<template><ElButton v-if="ui.look === 'ep'" :type="main ? 'primary' : undefined"><slot /></ElButton><button v-else type="button" :class="main ? 'primary' : 'second'"><slot /></button></template>
