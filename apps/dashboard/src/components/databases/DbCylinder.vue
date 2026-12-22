<script setup lang="ts">
import { computed, useId } from "vue";

// A database drawn as its own symbol. The liquid inside is the share of its
// memory limit in use; with no reading the cylinder is simply solid.
const props = defineProps<{ color: string; led: string; fill?: number; off?: boolean }>();

const id = useId();
const TOP = 20;
const BOTTOM = 118;
const level = computed(() => {
  if (props.fill === undefined) return TOP;
  const f = Math.min(1, Math.max(0.04, props.fill / 100));
  return BOTTOM - (BOTTOM - TOP) * f;
});
</script>

<template>
  <svg class="cyl" :class="{ off }" viewBox="0 0 110 142" :style="{ '--c': color }" aria-hidden="true">
    <defs>
      <linearGradient :id="`${id}-g`" x1="0" x2="1">
        <stop offset="0" stop-color="#000" stop-opacity=".42" />
        <stop offset=".25" stop-color="#fff" stop-opacity=".3" />
        <stop offset=".5" stop-color="#fff" stop-opacity="0" />
        <stop offset="1" stop-color="#000" stop-opacity=".46" />
      </linearGradient>
      <clipPath :id="`${id}-c`"><path d="M5 20v98a50 16 0 0 0 100 0V20a50 16 0 0 0-100 0z" /></clipPath>
    </defs>
    <ellipse cx="55" cy="125" rx="50" ry="15" fill="#000" opacity=".25" />
    <g :clip-path="`url(#${id}-c)`">
      <rect class="shell" width="110" height="142" />
      <g class="liquid" :style="{ transform: `translateY(${level}px)` }">
        <path d="M5 0a50 16 0 0 0 100 0v142H5z" fill="var(--c)" />
        <ellipse cx="55" cy="0" rx="50" ry="16" class="surface" />
      </g>
      <rect width="110" height="142" :fill="`url(#${id}-g)`" />
      <path class="band" d="M5 52a50 16 0 0 0 100 0M5 85a50 16 0 0 0 100 0" />
    </g>
    <ellipse class="lid" cx="55" cy="20" rx="50" ry="16" />
    <path class="rim" d="M5 20v98a50 16 0 0 0 100 0V20" />
    <circle v-for="y in [55, 88, 121]" :key="y" cx="26" :cy="y" r="3.2" :fill="led" />
  </svg>
</template>

<style scoped>
.cyl {
  display: block;
  width: 100%;
  height: auto;
}
.shell {
  fill: color-mix(in srgb, var(--c) 22%, var(--pulse-solid));
}
.liquid {
  transition: transform 0.6s cubic-bezier(0.2, 0.8, 0.2, 1);
}
.surface {
  fill: color-mix(in srgb, var(--c) 72%, #fff);
}
.band {
  fill: none;
  stroke: rgba(0, 0, 0, 0.4);
  stroke-width: 2.5;
}
.lid {
  fill: color-mix(in srgb, var(--c) 55%, #fff);
  fill-opacity: 0.5;
  stroke: color-mix(in srgb, var(--c) 60%, #fff);
  stroke-width: 1.5;
}
.rim {
  fill: none;
  stroke: color-mix(in srgb, var(--c) 75%, #000);
  stroke-width: 1.5;
}
.off {
  filter: grayscale(0.85);
  opacity: 0.6;
}
@media (prefers-reduced-motion: reduce) {
  .liquid {
    transition: none;
  }
}
</style>
