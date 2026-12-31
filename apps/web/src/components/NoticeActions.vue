<template>
  <div class="actions">
    <slot />
  </div>
</template>

<style scoped>
.actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  margin-top: 7px;
}
/* 狭い列でも注意の枠が縮むよう、長い文は折り返す */
.actions :slotted(.el-button) {
  height: auto;
  min-height: 32px;
  margin-left: 0;
  color: inherit;
  line-height: 1.4;
  white-space: normal;
}
.actions :slotted(.el-button:not(.is-link)) {
  padding: 4px 9px;
  border-color: currentColor;
  background: var(--panel);
}
.actions :slotted(.el-button.is-link) {
  padding: 0;
  text-decoration: underline;
}
@media (pointer: coarse) {
  .actions :slotted(.el-button) {
    min-height: 44px;
  }
}
</style>
