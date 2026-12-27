<script setup lang="ts">
const { dark } = defineProps<{ dark: boolean }>();
const emit = defineEmits<{ toggle: [] }>();
</script>

<template>
  <button
    type="button"
    class="scheme"
    role="switch"
    :aria-checked="dark"
    aria-label="ダークモード"
    @click="emit('toggle')"
  >
    <span class="track">
      <span class="thumb">
        <svg aria-hidden="true" viewBox="0 0 24 24">
          <path v-if="dark" d="M20 14.5A8.5 8.5 0 0 1 9.5 4 8.5 8.5 0 1 0 20 14.5Z" />
          <template v-else>
            <circle cx="12" cy="12" r="4" />
            <path
              d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4"
            />
          </template>
        </svg>
      </span>
    </span>
  </button>
</template>

<style scoped>
.scheme {
  display: grid;
  place-items: center;
  padding: 0 2px;
  border: 0;
  background: none;
  color: inherit;
  cursor: pointer;
}
.track {
  width: 48px;
  height: 26px;
  padding: 2px;
  border: 1px solid var(--control-line);
  border-radius: 13px;
  background: var(--field);
}
.thumb {
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: var(--panel);
  box-shadow: 0 1px 3px var(--thumb-shadow);
  transition: transform 0.2s;
  /* 明暗の切り替えで、つまみだけは薄れずに滑らせる */
  view-transition-name: scheme-thumb;
}
.scheme[aria-checked="true"] .track {
  background: var(--line);
}
.scheme[aria-checked="true"] .thumb {
  background: var(--thumb-on);
  transform: translateX(22px);
}
svg {
  width: 14px;
  height: 14px;
  fill: none;
  stroke: currentcolor;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
@media (prefers-reduced-motion: reduce) {
  .thumb {
    transition: none;
  }
}
@media (pointer: coarse) {
  .scheme {
    min-width: 52px;
    min-height: 44px;
  }
}
</style>
