<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { bytes } from "@/lib/format";
import type { Item } from "./kinds";

// Everything that could go, as bubbles: the bigger, the more it gives back.
const props = defineProps<{ items: Item[]; dim: string }>();
defineEmits<{ (e: "open", id: string): void }>();

const root = ref<HTMLElement | null>(null);
const width = ref(0);
let ro: ResizeObserver | undefined;
onMounted(() => {
  ro = new ResizeObserver(([e]) => (width.value = e.contentRect.width));
  if (root.value) ro.observe(root.value);
});
onBeforeUnmount(() => ro?.disconnect());

const GAP = 9;
// Largest first, each at the free spot nearest the middle, on a flat ellipse so
// a wide screen is used sideways.
const laid = computed(() => {
  const w = width.value;
  if (!w) return { list: [], height: 280 };
  const sizes = props.items.map((i) => i.disk + i.memory);
  const top = Math.max(1, ...sizes);
  const big = Math.min(118, w * 0.27);
  const squash = w > 640 ? 0.42 : 0.9;
  const out: { item: Item; r: number; x: number; y: number }[] = [];
  props.items
    .map((item, i) => ({ item, r: Math.max(31, big * Math.sqrt(sizes[i] / top)) }))
    .sort((a, b) => b.r - a.r)
    .forEach(({ item, r }) => {
      for (let d = 0; ; d += 0.35) {
        const x = Math.cos(d) * d * 5;
        const y = Math.sin(d) * d * 5 * squash;
        if (d > 400 || (Math.abs(x) + r < w / 2 && out.every((o) => Math.hypot(o.x - x, o.y - y) > o.r + r + GAP))) {
          out.push({ item, r, x, y });
          break;
        }
      }
    });
  const up = Math.min(-110, ...out.map((o) => o.y - o.r)) - 22;
  const down = Math.max(110, ...out.map((o) => o.y + o.r)) + 22;
  return { list: out.map((o) => ({ ...o, left: w / 2 + o.x - o.r, top: o.y - up - o.r })), height: down - up };
});
</script>

<template>
  <div ref="root" class="pool" :style="{ height: `${laid.height}px` }">
    <TransitionGroup name="pop">
      <button
        v-for="(b, i) in laid.list"
        :key="b.item.id"
        type="button"
        class="bubble"
        :class="[`tone-${b.item.tone}`, { dim: dim && dim !== b.item.kind }]"
        :style="{ width: `${b.r * 2}px`, height: `${b.r * 2}px`, transform: `translate(${b.left}px, ${b.top}px)`, '--i': i, '--r': `${b.r}px` }"
        :aria-label="`${b.item.name}${b.item.disk + b.item.memory ? `, ${bytes(b.item.disk + b.item.memory)}` : ''}`"
        :title="b.item.name"
        @click="$emit('open', b.item.id)"
      >
        <span class="ball">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="b.item.icon" /></svg>
          <template v-if="b.r > 46">
            <strong v-if="b.item.disk + b.item.memory">{{ bytes(b.item.disk + b.item.memory) }}</strong>
            <small>{{ b.item.name }}</small>
          </template>
        </span>
      </button>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.pool {
  position: relative;
  transition: height 0.6s cubic-bezier(0.22, 1, 0.36, 1);
}
.bubble {
  position: absolute;
  top: 0;
  left: 0;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: none;
  color: var(--pulse-text);
  cursor: pointer;
  transition: transform 0.7s cubic-bezier(0.22, 1, 0.36, 1), width 0.5s, height 0.5s, opacity 0.3s;
}
.ball {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  width: 100%;
  height: 100%;
  border-radius: 50%;
  border: 1.5px solid color-mix(in srgb, var(--tone) 55%, transparent);
  background: radial-gradient(circle at 32% 24%, color-mix(in srgb, var(--tone) 46%, var(--pulse-solid)), color-mix(in srgb, var(--tone) 15%, var(--pulse-solid)) 72%);
  animation: bob 6s calc(var(--i) * -1.3s) ease-in-out infinite alternate;
  transition: scale 0.35s cubic-bezier(0.22, 1, 0.36, 1), border-color 0.2s;
}
.bubble:hover .ball,
.bubble:focus-visible .ball {
  scale: 1.05;
  border-color: var(--tone);
}
.bubble:focus-visible {
  outline: 2px solid var(--pulse-accent);
  outline-offset: 4px;
}
.dim {
  opacity: 0.22;
}
svg {
  width: clamp(20px, calc(var(--r) * 0.36), 34px);
  fill: none;
  stroke: var(--tone);
  stroke-width: 1.8;
  stroke-linecap: round;
  stroke-linejoin: round;
}
strong {
  font-family: var(--pulse-font-display);
  font-size: clamp(14px, calc(var(--r) * 0.27), 29px);
  letter-spacing: -0.02em;
  line-height: 1.15;
}
small {
  max-width: 78%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  color: var(--pulse-text-muted);
}
@keyframes bob {
  from { translate: 0 -4px; }
  to { translate: 0 4px; }
}
.pop-enter-from .ball {
  scale: 0;
}
.pop-leave-active {
  transition: opacity 0.28s;
}
.pop-leave-active .ball {
  transition: scale 0.28s ease-out;
}
.pop-leave-to {
  opacity: 0;
}
.pop-leave-to .ball {
  scale: 1.3;
}
@media (prefers-reduced-motion: reduce) {
  .pool,
  .bubble {
    transition: none;
  }
  .ball {
    animation: none;
  }
}
</style>
