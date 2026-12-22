<script setup lang="ts">
import type { RunStatus } from "@/api/types";
import { statusColor } from "@/lib/runs";

// The state of a step or a run as one small ring: it turns while running, then
// closes and draws its result.
withDefaults(defineProps<{ status: RunStatus; size?: number }>(), { size: 24 });
</script>

<template>
  <svg class="mark" :class="status" :width="size" :height="size" viewBox="0 0 24 24" fill="none" stroke-linecap="round" stroke-linejoin="round" :style="{ '--c': statusColor(status) }" aria-hidden="true">
    <circle class="track" cx="12" cy="12" r="10" />
    <circle v-if="status !== 'pending' && status !== 'skipped'" class="ring" cx="12" cy="12" r="10" pathLength="100" />
    <path v-if="status === 'success'" class="sign" pathLength="100" d="M7.5 12.4l3 3 6-6.6" />
    <path v-else-if="status === 'failed'" class="sign" pathLength="100" d="M8.7 8.7l6.6 6.6M15.3 8.7l-6.6 6.6" />
    <rect v-else-if="status === 'stopped'" class="fill" x="8.8" y="8.8" width="6.4" height="6.4" rx="1.2" />
    <path v-else-if="status === 'lost'" class="sign" pathLength="100" d="M12 7.5v5M12 16.2v.1" />
    <path v-else-if="status === 'skipped'" class="dash" d="M9 12h6" />
  </svg>
</template>

<style scoped>
.mark {
  flex-shrink: 0;
  stroke: var(--c);
  stroke-width: 2;
}
.track {
  stroke: color-mix(in srgb, var(--pulse-text-muted) 30%, transparent);
}
.ring {
  stroke-dasharray: 100;
  transform: rotate(-90deg);
  transform-origin: center;
  animation: close 0.45s ease-out;
}
.mark.running .ring {
  stroke-dasharray: 28 72;
  animation: turn 0.9s linear infinite;
}
.sign {
  stroke-dasharray: 100;
  animation: draw 0.35s 0.25s ease-out backwards;
}
.fill {
  fill: var(--c);
  stroke: none;
}
.dash {
  stroke: color-mix(in srgb, var(--pulse-text-muted) 60%, transparent);
}
@keyframes turn {
  from {
    transform: rotate(-90deg);
  }
  to {
    transform: rotate(270deg);
  }
}
@keyframes close {
  from {
    stroke-dasharray: 28 72;
  }
}
@keyframes draw {
  from {
    stroke-dashoffset: 100;
  }
}
@media (prefers-reduced-motion: reduce) {
  .ring,
  .sign {
    animation: none !important;
  }
}
</style>
