<script setup lang="ts">
defineProps<{
  label: string;
  value: string | number;
  suffix?: string;
  /** Draws the value inside a ring filled this far. */
  percent?: number;
  /** What the percentage is a share of, e.g. "of 16 GB". */
  note?: string;
  tone?: "healthy" | "degraded" | "down";
}>();
</script>

<template>
  <div class="card stat">
    <div v-if="percent !== undefined" class="gauge" :style="{ '--tone': `var(--pulse-${tone ?? 'accent'})` }">
      <div class="dial">
        <svg viewBox="0 0 80 80" aria-hidden="true">
          <circle cx="40" cy="40" r="34" />
          <circle class="arc" cx="40" cy="40" r="34" pathLength="100" :stroke-dasharray="`${Math.min(100, Math.max(0, percent))} 100`" />
        </svg>
        <span class="v">{{ value }}<small>{{ suffix }}</small></span>
      </div>
      <div class="txt">
        <b>{{ label }}</b>
        <span v-if="note">{{ note }}</span>
      </div>
    </div>
    <template v-else>
      <div class="k">{{ label }}</div>
      <div class="big">{{ value }}<small v-if="suffix">{{ suffix }}</small></div>
    </template>
  </div>
</template>

<style scoped>
.stat {
  container-type: inline-size;
  display: grid;
  align-content: center;
  min-height: 108px;
}
.gauge {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  text-align: center;
}
.dial {
  position: relative;
  width: min(80px, 100%);
  aspect-ratio: 1;
  flex-shrink: 0;
}
svg {
  display: block;
  width: 100%;
  overflow: visible;
  transform: rotate(-90deg);
}
circle {
  fill: none;
  stroke: var(--pulse-border);
  stroke-width: 7;
}
.arc {
  stroke: var(--tone);
  stroke-linecap: round;
  filter: drop-shadow(0 0 5px color-mix(in srgb, var(--tone) 45%, transparent));
  transition: stroke-dasharray 0.8s cubic-bezier(0.22, 1, 0.36, 1), stroke 0.3s;
}
/* A round cap would still paint a dot at zero. */
.arc[stroke-dasharray="0 100"] {
  stroke: none;
}
.v {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-family: var(--pulse-font-display);
  font-size: 20px;
  font-weight: 700;
  letter-spacing: -0.04em;
  font-variant-numeric: tabular-nums;
}
small {
  margin-left: 1px;
  font-size: 0.55em;
  font-weight: 500;
  color: var(--pulse-text-muted);
}
.txt {
  display: grid;
  gap: 2px;
  min-width: 0;
}
.txt b {
  font-size: 14px;
}
.txt span,
.k {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.big {
  margin-top: 6px;
  font-family: var(--pulse-font-display);
  font-size: 26px;
  font-weight: 700;
  letter-spacing: -0.03em;
}
@container (min-width: 170px) {
  .v {
    font-size: 23px;
  }
  .gauge {
    flex-direction: row;
    gap: 16px;
    text-align: left;
  }
  .txt b {
    font-size: 16px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .arc {
    transition: none;
  }
}
</style>
