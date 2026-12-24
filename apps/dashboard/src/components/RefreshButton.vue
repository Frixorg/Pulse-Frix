<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount } from "vue";

// A single, consistent "re-run the check" control. Pulse cannot push a command
// to an agent (agents never accept commands — see docs/SAFETY_MODEL.md), so
// this re-queries the control plane for the freshest data the agent has
// reported. `updatedAt` keeps the user honest about how old that data is.
const props = withDefaults(
  defineProps<{
    loading?: boolean;
    updatedAt?: number | null;
    title?: string;
    disabled?: boolean;
  }>(),
  {
    loading: false,
    updatedAt: null,
    title: "Re-run the check and pull the latest data",
    disabled: false,
  },
);

const emit = defineEmits<{ (e: "refresh"): void }>();

// Ticks once a second so "Updated 12s ago" stays truthful without the parent
// having to re-render.
const now = ref(Date.now());
let timer: number | undefined;
onMounted(() => {
  timer = window.setInterval(() => (now.value = Date.now()), 1000);
});
onBeforeUnmount(() => {
  if (timer) window.clearInterval(timer);
});

const age = computed(() => {
  if (!props.updatedAt) return "";
  const s = Math.max(0, Math.round((now.value - props.updatedAt) / 1000));
  if (s < 5) return "just now";
  if (s < 60) return `${s}s ago`;
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  return `${Math.floor(s / 3600)}h ago`;
});
</script>

<template>
  <div class="rf-wrap">
    <button
      class="rf"
      type="button"
      :disabled="loading || disabled"
      :title="title"
      :aria-label="title"
      :aria-busy="loading"
      @click="emit('refresh')"
    >
      <svg viewBox="0 0 24 24" :class="{ spin: loading }" aria-hidden="true">
        <path d="M21 12a9 9 0 1 1-2.6-6.4M21 3v6h-6" />
      </svg>
    </button>
    <span v-if="updatedAt" class="rf-age">{{ loading ? "Checking…" : age }}</span>
  </div>
</template>

<style scoped>
.rf-wrap {
  display: inline-flex;
  align-items: center;
  gap: 9px;
}
.rf-age {
  font-size: 12px;
  color: var(--pulse-text-muted);
  white-space: nowrap;
}
.rf {
  position: relative;
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  border: 1px solid var(--pulse-border);
  border-radius: 50%;
  background: var(--pulse-surface);
  color: var(--pulse-accent);
  cursor: pointer;
  transition: background 0.14s, border-color 0.14s, transform 0.12s;
}
/* A finger gets 44px while the button stays small. */
.rf::after {
  content: "";
  position: absolute;
  inset: -5px;
}
.rf svg {
  width: 16px;
  fill: none;
  stroke: currentColor;
  stroke-width: 2.2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
@media (hover: hover) {
  .rf:hover:not(:disabled) {
    background: var(--pulse-surface-2);
    border-color: var(--pulse-accent);
  }
}
.rf:active:not(:disabled) {
  transform: scale(0.92);
}
.rf:disabled {
  cursor: default;
}
.spin {
  animation: rf-spin 0.85s linear infinite;
}
@keyframes rf-spin {
  to {
    transform: rotate(360deg);
  }
}
@media (prefers-reduced-motion: reduce) {
  .spin {
    animation-duration: 2.4s;
  }
}
</style>
