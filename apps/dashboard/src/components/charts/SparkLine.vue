<script setup lang="ts">
import { computed } from "vue";

// The shape of a series, without axes. Always shown next to its numbers.
const props = defineProps<{ values: number[]; max?: number }>();

const line = computed(() => {
  const v = props.values;
  if (v.length < 2) return "";
  const top = props.max ?? (Math.max(...v) || 1);
  return v.map((n, i) => `${i ? "L" : "M"}${((i / (v.length - 1)) * 100).toFixed(1)} ${(30 - Math.min(1, n / top) * 27).toFixed(1)}`).join("");
});
</script>

<template>
  <svg viewBox="0 0 100 32" preserveAspectRatio="none" aria-hidden="true">
    <template v-if="line">
      <path class="fill" :d="`${line}L100 32L0 32Z`" />
      <path class="line" :d="line" vector-effect="non-scaling-stroke" />
    </template>
  </svg>
</template>

<style scoped>
svg {
  display: block;
  width: 100%;
  height: 34px;
}
.fill {
  fill: currentColor;
  opacity: 0.12;
}
.line {
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
  stroke-linejoin: round;
}
</style>
