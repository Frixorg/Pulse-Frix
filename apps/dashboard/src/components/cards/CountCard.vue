<script setup lang="ts">
import { computed } from "vue";
import { RouterLink } from "vue-router";

// One total, and what is wrong with it only when something is.
const props = defineProps<{
  label: string;
  /** Route name of the page that lists these. */
  to: string;
  /** Path of a 24px line icon. */
  icon: string;
  value: number;
  word: string;
  issues: { n: number; label: string; tone: "degraded" | "down" }[];
  /** Said when there are no issues. */
  calm: string;
}>();

const wrong = computed(() => props.issues.filter((i) => i.n > 0));
</script>

<template>
  <RouterLink :to="{ name: to }" class="card count">
    <span class="head">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="icon" /></svg>{{ label }}
    </span>
    <span class="total"><b>{{ value }}</b> {{ word }}</span>
    <span class="state">
      <span v-for="i in wrong" :key="i.label" :style="{ '--tone': `var(--pulse-${i.tone})` }"><i></i>{{ i.n }} {{ i.label }}</span>
      <span v-if="!wrong.length" class="calm"><i></i>{{ calm }}</span>
    </span>
  </RouterLink>
</template>

<style scoped>
.count {
  display: flex;
  flex-direction: column;
  min-width: 0;
  color: var(--pulse-text);
  transition: border-color 0.15s, transform 0.12s;
}
@media (hover: hover) {
  .count:hover {
    border-color: color-mix(in srgb, var(--pulse-accent) 50%, transparent);
  }
}
.count:active {
  transform: scale(0.98);
}
.head {
  display: flex;
  align-items: center;
  gap: 9px;
  font-size: 13px;
  font-weight: 500;
  color: var(--pulse-text-muted);
}
svg {
  width: 18px;
  flex-shrink: 0;
  fill: none;
  stroke: var(--pulse-accent);
  stroke-width: 1.8;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.total {
  margin: 12px 0 10px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.total b {
  margin-right: 2px;
  font-family: var(--pulse-font-display);
  font-size: 36px;
  line-height: 1;
  letter-spacing: -0.04em;
  color: var(--pulse-text);
}
.state {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  margin-top: auto;
  font-size: 12.5px;
}
.state span {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: var(--tone);
}
.state .calm {
  --tone: var(--pulse-healthy);
  color: var(--pulse-text-muted);
}
i {
  width: 7px;
  height: 7px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--tone);
}
</style>
