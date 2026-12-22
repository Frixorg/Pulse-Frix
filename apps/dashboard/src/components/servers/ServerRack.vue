<script setup lang="ts">
import { computed } from "vue";
import { tone } from "@/lib/format";

// A server drawn as a small rack: one unit each for CPU, memory and disk, and
// the lights along each unit are its load.
const props = defineProps<{ cpu?: number; memory?: number; disk?: number; offline?: boolean }>();

const CELLS = 24;
const COLOR = { healthy: "var(--pulse-accent)", degraded: "var(--pulse-degraded)", down: "var(--pulse-down)" };
const units = computed(() =>
  (
    [
      ["CPU", props.cpu],
      ["RAM", props.memory],
      ["Disk", props.disk],
    ] as const
  ).map(([label, raw]) => {
    const value = props.offline ? undefined : raw;
    return {
      label,
      text: value === undefined ? "–" : `${Math.round(value)}%`,
      lit: value === undefined ? 0 : Math.max(value > 0 ? 1 : 0, Math.round((Math.min(100, value) / 100) * CELLS)),
      color: COLOR[tone(value ?? 0)],
    };
  }),
);
</script>

<template>
  <div class="rack" :class="{ offline }" role="img" :aria-label="units.map((u) => `${u.label} ${u.text}`).join(', ')">
    <div v-for="(u, i) in units" :key="u.label" class="unit" :style="{ '--c': u.color, '--i': i }">
      <i class="led"></i>
      <span class="k">{{ u.label }}</span>
      <span class="cells"><i v-for="n in CELLS" :key="n" :class="{ lit: n <= u.lit }" :style="{ transitionDelay: `${n * 14 + i * 70}ms` }"></i></span>
      <span class="v">{{ u.text }}</span>
    </div>
  </div>
</template>

<style scoped>
.rack {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 9px 13px;
  border-radius: 10px;
  /* The two rails the units are mounted on. */
  background:
    linear-gradient(var(--pulse-border), var(--pulse-border)) 5px 0 / 3px 100% no-repeat,
    linear-gradient(var(--pulse-border), var(--pulse-border)) calc(100% - 5px) 0 / 3px 100% no-repeat,
    var(--pulse-solid-2);
}
.unit {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 40px;
  padding: 0 13px;
  border-radius: 6px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-solid);
  transition: transform 0.32s cubic-bezier(0.2, 0.8, 0.2, 1), border-color 0.2s;
  animation: mount 0.45s cubic-bezier(0.2, 0.8, 0.2, 1) backwards;
  animation-delay: calc(var(--i) * 70ms);
}
.led {
  width: 6px;
  height: 6px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--pulse-healthy);
  animation: blink 2.6s ease-in-out infinite;
  animation-delay: calc(var(--i) * 0.45s);
}
.k {
  width: 34px;
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.v {
  width: 38px;
  text-align: right;
  font-size: 13px;
  font-weight: 700;
}
.cells {
  flex: 1;
  display: flex;
  gap: 2px;
  height: 14px;
}
.cells i {
  flex: 1;
  border-radius: 1.5px;
  background: color-mix(in srgb, var(--pulse-text-muted) 20%, transparent);
  transition: background 0.3s;
}
.cells .lit {
  background: var(--c);
}
.offline .led {
  background: var(--pulse-down);
  animation: none;
}
.offline .unit {
  opacity: 0.65;
}
@keyframes blink {
  50% {
    opacity: 0.3;
  }
}
@keyframes mount {
  from {
    opacity: 0;
    transform: translateX(-14px);
  }
}
@media (prefers-reduced-motion: reduce) {
  .unit,
  .led {
    animation: none;
  }
  .cells i {
    transition: none;
  }
}
</style>
