<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import type { SecurityCategory, SecurityFinding } from "@/api/types";
import { levelOf } from "./levels";

// Every problem as a blip: the closer to the middle, the more urgent. Each
// slice is one area of the server. The beam turns while a check runs.
const props = defineProps<{
  areas: SecurityCategory[];
  findings: SecurityFinding[];
  score: number;
  scanning: boolean;
  /** Only this area is lit, or all when empty. */
  area: string;
}>();
const emit = defineEmits<{ (e: "open", id: string): void; (e: "area", id: string): void }>();

const C = 220;
const rad = (deg: number) => ((deg - 90) * Math.PI) / 180;
const at = (deg: number, r: number) => [C + Math.cos(rad(deg)) * r, C + Math.sin(rad(deg)) * r] as const;
const span = computed(() => 360 / Math.max(1, props.areas.length));

const slices = computed(() =>
  props.areas.map((a, i) => {
    const mid = i * span.value;
    const from = mid - span.value / 2;
    const to = mid + span.value / 2;
    // Names in the lower half run the other way, so they are never upside down.
    const under = mid > 95 && mid < 265;
    const [s, e] = under ? [to, from] : [from, to];
    const r = under ? 209 : 199;
    const [ax, ay] = at(s, r);
    const [bx, by] = at(e, r);
    const [x1, y1] = at(from, 188);
    const [x2, y2] = at(to, 188);
    const [ix, iy] = at(from, 68);
    return {
      ...a,
      arc: `M${ax} ${ay}A${r} ${r} 0 0 ${under ? 0 : 1} ${bx} ${by}`,
      wedge: `M${C} ${C}L${x1} ${y1}A188 188 0 0 1 ${x2} ${y2}Z`,
      edge: `M${ix} ${iy}L${x1} ${y1}`,
      n: props.findings.filter((f) => f.category === a.id).length,
    };
  }),
);

const blips = computed(() =>
  props.areas.flatMap((a, i) => {
    const mine = props.findings.filter((f) => f.category === a.id);
    // Spread within the slice, so that neighbours do not cover each other.
    const room = span.value - 20;
    return mine.map((f, k) => {
      const deg = i * span.value - room / 2 + (room * (k + 0.5)) / mine.length;
      const l = levelOf(f);
      const [x, y] = at(deg, l.at);
      return { f, l, x, y, delay: ((deg + 360) % 360) / 360 };
    });
  }),
);
const hover = ref("");
const tip = computed(() => blips.value.find((b) => b.f.id === hover.value));

const shown = ref(props.score);
let frame = 0;
watch(
  () => props.score,
  (to) => {
    cancelAnimationFrame(frame);
    const from = shown.value;
    if (matchMedia("(prefers-reduced-motion: reduce)").matches || document.documentElement.classList.contains("reduce-motion")) {
      shown.value = to;
      return;
    }
    const start = performance.now();
    const step = (t: number) => {
      const p = Math.min(1, (t - start) / 800);
      shown.value = Math.round(from + (to - from) * (1 - (1 - p) ** 3));
      if (p < 1) frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
  },
);
onBeforeUnmount(() => cancelAnimationFrame(frame));

const mood = computed(() => (props.score >= 85 ? "var(--pulse-healthy)" : props.score >= 60 ? "var(--pulse-degraded)" : "var(--pulse-down)"));
</script>

<template>
  <div class="radar" :class="{ scanning }" :style="{ '--mood': mood }">
    <div class="beam" aria-hidden="true"></div>
    <svg viewBox="0 0 440 440" role="group" aria-label="Problems by area">
      <circle v-for="r in [68, 98, 119, 141, 188]" :key="r" class="ring" :cx="C" :cy="C" :r="r" />
      <g v-for="s in slices" :key="s.id" class="slice" :class="{ on: area === s.id, off: area && area !== s.id }" @click="emit('area', s.id)">
        <path class="wedge" :d="s.wedge" />
        <path class="edge" :d="s.edge" />
        <path :id="`arc-${s.id}`" :d="s.arc" fill="none" />
        <text :class="{ some: s.n }"><textPath :href="`#arc-${s.id}`" startOffset="50%">{{ s.name }}</textPath></text>
      </g>
      <g
        v-for="b in blips"
        :key="b.f.id"
        class="blip"
        :class="{ off: area && area !== b.f.category, hot: b.l.cost >= 22 }"
        :style="{ '--tone': b.l.tone, '--delay': `${b.delay * 0.7}s`, transformOrigin: `${b.x}px ${b.y}px` }"
        role="button"
        tabindex="0"
        :aria-label="`${b.l.label}: ${b.f.title}`"
        @click="emit('open', b.f.id)"
        @keydown.enter="emit('open', b.f.id)"
        @keydown.space.prevent="emit('open', b.f.id)"
        @pointerenter="hover = b.f.id"
        @pointerleave="hover = ''"
        @focus="hover = b.f.id"
        @blur="hover = ''"
      >
        <circle class="reach" :cx="b.x" :cy="b.y" r="17" />
        <circle class="echo" :cx="b.x" :cy="b.y" :r="b.l.r" />
        <circle class="dot" :cx="b.x" :cy="b.y" :r="b.l.r" />
      </g>
      <circle class="hub" :cx="C" :cy="C" r="58" />
      <circle class="track" :cx="C" :cy="C" r="58" />
      <circle class="fill" :cx="C" :cy="C" r="58" pathLength="100" :stroke-dasharray="`${score} 100`" />
    </svg>
    <div class="score"><strong>{{ shown }}</strong><span>of 100</span></div>
    <div v-if="tip" class="tip" :style="{ left: `${(tip.x / 440) * 100}%`, top: `${((tip.y - tip.l.r) / 440) * 100}%` }"><b>{{ tip.f.title }}</b>{{ tip.l.label }}</div>
  </div>
</template>

<style scoped>
.radar {
  position: relative;
  width: 100%;
  max-width: 480px;
  aspect-ratio: 1;
  margin: 0 auto;
}
svg {
  position: relative;
  display: block;
  width: 100%;
  overflow: visible;
}
.ring {
  fill: none;
  stroke: var(--pulse-border);
}
.edge {
  stroke: var(--pulse-border);
}
.wedge {
  fill: transparent;
  transition: fill 0.2s;
}
.slice {
  cursor: pointer;
  transition: opacity 0.25s;
}
.slice:hover .wedge,
.on .wedge {
  fill: color-mix(in srgb, var(--pulse-accent) 9%, transparent);
}
text {
  fill: var(--pulse-text-muted);
  font-size: 13.5px;
  text-anchor: middle;
}
text.some {
  fill: var(--pulse-text);
  font-weight: 700;
}
.off {
  opacity: 0.25;
}
.beam {
  position: absolute;
  inset: 7.3%;
  border-radius: 50%;
  opacity: 0;
  background: conic-gradient(from 0deg, transparent 62%, color-mix(in srgb, var(--pulse-accent) 42%, transparent));
  transition: opacity 0.6s;
}
.scanning .beam {
  opacity: 1;
  animation: turn 2.6s linear infinite;
}
@keyframes turn {
  to { transform: rotate(1turn); }
}
.blip {
  cursor: pointer;
  outline: none;
  transition: opacity 0.25s;
  animation: land 0.6s var(--delay) cubic-bezier(0.34, 1.5, 0.64, 1) backwards;
}
@keyframes land {
  from { opacity: 0; transform: scale(0); }
}
.reach {
  fill: transparent;
}
.dot {
  fill: var(--tone);
  stroke: var(--pulse-bg, var(--pulse-solid));
  stroke-width: 2.5;
  transform-box: fill-box;
  transform-origin: center;
  transition: transform 0.25s cubic-bezier(0.34, 1.5, 0.64, 1);
}
.blip:hover .dot,
.blip:focus-visible .dot {
  transform: scale(1.3);
}
.blip:focus-visible .reach {
  stroke: var(--pulse-text);
  stroke-width: 2;
}
.echo {
  display: none;
  fill: none;
  stroke: var(--tone);
  stroke-width: 1.5;
  transform-box: fill-box;
  transform-origin: center;
}
.hot .echo {
  display: block;
  animation: echo 2.8s calc(var(--delay) + 0.6s) ease-out infinite backwards;
}
@keyframes echo {
  from { opacity: 0.9; transform: scale(1); }
  70%, to { opacity: 0; transform: scale(2.5); }
}
.hub {
  fill: var(--pulse-solid);
}
.track,
.fill {
  fill: none;
  stroke-width: 7;
}
.track {
  stroke: color-mix(in srgb, var(--mood) 18%, transparent);
}
.fill {
  stroke: var(--mood);
  stroke-linecap: round;
  transform: rotate(-90deg);
  transform-origin: 220px 220px;
  transition: stroke-dasharray 0.9s cubic-bezier(0.22, 1, 0.36, 1), stroke 0.5s;
}
.score {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  pointer-events: none;
}
.score strong {
  font-family: var(--pulse-font-display);
  font-size: 40px;
  line-height: 1;
  letter-spacing: -0.03em;
  font-variant-numeric: tabular-nums;
}
.score span {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.tip {
  position: absolute;
  z-index: 3;
  width: max-content;
  max-width: 210px;
  padding: 9px 13px;
  border-radius: 12px;
  background: var(--pulse-text);
  color: var(--pulse-solid);
  font-size: 12px;
  line-height: 1.4;
  text-align: center;
  pointer-events: none;
  transform: translate(-50%, calc(-100% - 9px));
}
.tip b {
  display: block;
  font-size: 13px;
}
@media (prefers-reduced-motion: reduce) {
  .scanning .beam,
  .blip,
  .hot .echo {
    animation: none;
  }
}
</style>
