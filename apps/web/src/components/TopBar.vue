<script setup lang="ts">
import { ref } from "vue";
import HelpDrawer from "./HelpDrawer.vue";
import SchemeSwitch from "./SchemeSwitch.vue";

const { dark, version } = defineProps<{
  dark: boolean;
  // コアの版。読み込むまでは無い
  version: string | undefined;
}>();
const emit = defineEmits<{ toggleDark: [] }>();

const helpOpen = ref(false);
</script>

<template>
  <header class="bar">
    <h1>plate-forge</h1>
    <div class="actions">
      <SchemeSwitch :dark="dark" @toggle="emit('toggleDark')" />
      <button type="button" class="help" @click="helpOpen = true">ヘルプ</button>
    </div>
    <HelpDrawer :open="helpOpen" :version="version" @close="helpOpen = false" />
  </header>
</template>

<style scoped>
.bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 20px;
  border-bottom: 1px solid var(--line);
  background: var(--panel);
}
.actions {
  display: flex;
  align-items: center;
  gap: 12px;
}
.help {
  padding: 4px 14px;
  border: 1px solid var(--control-line);
  border-radius: 8px;
  background: var(--panel);
  color: inherit;
  font: inherit;
  cursor: pointer;
}
@media (pointer: coarse) {
  .help {
    min-height: 44px;
  }
}
</style>
