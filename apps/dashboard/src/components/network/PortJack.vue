<script setup lang="ts">
// A network socket, drawn flat. The two lights are link and activity.
defineProps<{ color?: string; up?: boolean; active?: boolean }>();
</script>

<template>
  <svg class="jack" :class="{ up, active }" viewBox="0 0 44 40" :style="{ '--c': color ?? 'var(--pulse-accent)' }" aria-hidden="true">
    <rect x="1" y="1" width="42" height="38" rx="7" class="plate" />
    <circle cx="9" cy="8" r="2.200" class="link" />
    <circle cx="35" cy="8" r="2.200" class="act" />
    <path d="M9 14h26v18h-6v4H15v-4H9z" class="hole" />
    <path d="M14 14v6M18 14v6M22 14v6M26 14v6M30 14v6" class="pins" />
  </svg>
</template>

<style scoped>
.jack {
  width: 44px;
  height: 40px;
  flex-shrink: 0;
}
.plate {
  fill: color-mix(in srgb, var(--c) 10%, var(--pulse-solid));
  stroke: color-mix(in srgb, var(--c) 45%, var(--pulse-solid));
  stroke-width: 1.5;
}
.hole {
  fill: var(--pulse-solid-2);
  stroke: color-mix(in srgb, var(--c) 45%, var(--pulse-solid));
  stroke-width: 1.5;
  stroke-linejoin: round;
}
.pins {
  stroke: var(--c);
  stroke-width: 1.5;
}
circle {
  fill: color-mix(in srgb, var(--pulse-text-muted) 40%, transparent);
}
.up .link {
  fill: var(--pulse-healthy);
}
.active .act {
  fill: var(--pulse-degraded);
  animation: act 1.1s steps(2, jump-none) infinite;
}
@keyframes act {
  to {
    opacity: 0.2;
  }
}
@media (prefers-reduced-motion: reduce) {
  .active .act {
    animation: none;
  }
}
</style>
