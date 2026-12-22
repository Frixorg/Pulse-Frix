<script setup lang="ts">
import { computed, useId } from "vue";
import BrandMark from "@/components/BrandMark.vue";

// The server's cable moves towards Pulse with every step and clicks in when
// the server reports. The gap that is left is how much there is left to do.
const props = defineProps<{ stage: number; name?: string; loads?: number[] }>();

const clip = `cs-${useId()}`;
const GAPS = [236, 168, 100, 26, 0];
const gap = computed(() => GAPS[Math.min(props.stage, 4)]);
const live = computed(() => props.stage >= 4);
const CELLS = 11;
// Real load once it reports, a resting pattern before that.
const lit = (row: number) => {
  const v = props.loads?.[row];
  return !live.value || v === undefined ? 0 : Math.max(1, Math.round((Math.min(v, 100) / 100) * CELLS));
};
</script>

<template>
  <div class="scene" :class="{ live, waiting: stage === 3 }" aria-hidden="true">
    <svg viewBox="0 14 760 162">
      <!-- The cable comes out from behind the server. -->
      <clipPath :id="clip"><rect x="140" y="0" width="620" height="190" /></clipPath>
      <g :clip-path="`url(#${clip})`">
      <g class="cable" :style="{ transform: `translateX(${-gap}px)` }">
        <path class="wire" d="M120 95H566" />
        <path class="flow" d="M120 95H566" />
        <g class="plug">
          <rect x="560" y="77" width="34" height="36" rx="8" />
          <path d="M594 87h13M594 103h13" />
        </g>
      </g>
      </g>
      <g class="rack">
        <rect class="case" x="20" y="22" width="232" height="146" rx="16" />
        <g v-for="r in 3" :key="r" :transform="`translate(34 ${36 + (r - 1) * 41})`">
          <rect class="unit" width="204" height="36" rx="8" />
          <circle class="led" :class="{ on: stage >= r || live }" cx="18" cy="18" r="4" :style="{ animationDelay: `${r * 0.4}s` }" />
          <rect v-for="c in CELLS" :key="c" class="cell" :class="{ lit: c <= lit(r - 1) }" :x="38 + (c - 1) * 14" y="12" width="10" height="12" rx="2" :style="{ transitionDelay: `${c * 28 + r * 60}ms` }" />
        </g>
      </g>
      <g class="dock">
        <rect class="case" x="604" y="22" width="136" height="146" rx="16" />
        <path class="holes" d="M609 87h9M609 103h9" />
      </g>
    </svg>
    <span class="mark"><BrandMark :size="72" :motion="live ? 'beat' : stage === 3 ? 'loading' : 'still'" /></span>
    <span class="tag you">{{ name || "Your server" }}</span>
    <span class="tag us">Pulse</span>
  </div>
</template>

<style scoped>
.scene {
  position: relative;
  padding-bottom: 28px;
}
svg {
  display: block;
  width: 100%;
  overflow: visible;
}
.case {
  fill: var(--pulse-solid-2);
  stroke: var(--pulse-border);
  transition: stroke 0.4s ease;
}
.live .case {
  stroke: color-mix(in srgb, var(--pulse-accent) 55%, transparent);
}
.unit {
  fill: var(--pulse-solid);
  stroke: var(--pulse-border);
}
.led,
.cell {
  fill: color-mix(in srgb, var(--pulse-text-muted) 26%, transparent);
  transition: fill 0.3s ease;
}
.led.on {
  fill: var(--pulse-healthy);
  animation: blink 2.6s ease-in-out infinite;
}
.cell.lit {
  fill: var(--pulse-accent);
}
.cable {
  transition: transform 0.7s cubic-bezier(0.77, 0, 0.175, 1);
}
.wire,
.flow,
.plug path,
.holes {
  fill: none;
  stroke-linecap: round;
}
.wire {
  stroke: color-mix(in srgb, var(--pulse-text-muted) 60%, var(--pulse-bg));
  stroke-width: 7;
}
.plug rect {
  fill: var(--pulse-text);
}
.plug path {
  stroke: var(--pulse-text-muted);
  stroke-width: 5;
}
.holes {
  stroke: var(--pulse-text-muted);
  stroke-width: 5;
  opacity: 0.55;
}
.flow {
  stroke: var(--pulse-accent);
  stroke-width: 3;
  stroke-dasharray: 26 64;
  opacity: 0;
  transition: opacity 0.4s ease;
}
.live .plug rect {
  fill: var(--pulse-accent);
  transition: fill 0.3s ease 0.5s;
}
.live .flow {
  opacity: 1;
  transition-delay: 0.6s;
  animation: flow 1.3s linear infinite;
}
/* It keeps reaching for the socket while the page waits. */
.waiting .plug {
  animation: reach 1.8s ease-in-out infinite;
}
.mark {
  position: absolute;
  left: 88.4%;
  top: calc((100% - 28px) / 2);
  width: 9.6%;
  transform: translate(-50%, -50%);
}
.mark :deep(svg) {
  width: 100%;
  height: auto;
}
.tag {
  position: absolute;
  bottom: 0;
  overflow: hidden;
  max-width: 34%;
  text-align: center;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
  color: var(--pulse-text-muted);
  transform: translateX(-50%);
}
.live .tag {
  color: var(--pulse-text);
}
.you {
  left: 17.9%;
}
.us {
  left: 88.4%;
}
@keyframes blink {
  50% { opacity: 0.35; }
}
@keyframes flow {
  to { stroke-dashoffset: -90; }
}
@keyframes reach {
  50% { transform: translateX(9px); }
}
@media (prefers-reduced-motion: reduce) {
  .led.on, .live .flow, .waiting .plug { animation: none; }
  .cable { transition: none; }
}
</style>
