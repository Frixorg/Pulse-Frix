<script setup lang="ts">
// Pulse living in the owner's own house: what it knows goes round inside, and
// the only thing outside is the browser looking in.
defineProps<{ small?: boolean; address?: string }>();
const ROOMS = [
  { t: "Dashboard", x: 268, y: 118 },
  { t: "API", x: 424, y: 118 },
  { t: "Agent", x: 268, y: 196 },
  { t: "Database", x: 424, y: 196 },
];
</script>

<template>
  <svg class="home" viewBox="0 0 640 286" role="img" aria-label="The dashboard, API, agent and database all run on your server. Only your browser connects to it from outside.">
    <path class="house" d="M236 104 398 18a16 16 0 0 1 15 0l162 86a16 16 0 0 1 8.5 14v136a16 16 0 0 1-16 16H243.5a16 16 0 0 1-16-16V118a16 16 0 0 1 8.5-14Z" />
    <text v-if="!small" class="name" x="405" y="80" text-anchor="middle">Your server</text>
    <path class="pipe" d="M334 146H490V222H334Z" />
    <path class="run" d="M334 146H490V222H334Z" />
    <g v-for="r in ROOMS" :key="r.t">
      <rect class="room" :x="r.x" :y="r.y" width="132" height="54" rx="12" />
      <circle class="led" :cx="r.x + 18" :cy="r.y + 27" r="4" />
      <text class="label" :x="r.x + 32" :y="r.y + 32">{{ r.t }}</text>
    </g>
    <path class="look" d="M176 145H260" />
    <g class="browser">
      <rect x="14" y="88" width="160" height="114" rx="13" />
      <path d="M14 114H174" />
      <circle cx="30" cy="101" r="3.5" /><circle cx="42" cy="101" r="3.5" /><circle cx="54" cy="101" r="3.5" />
      <path class="line" d="M34 176l18-20 16 12 22-28 18 22 14-9 24-17" />
    </g>
    <text v-if="!small" class="name" x="94" y="228" text-anchor="middle">Your browser</text>
  </svg>
</template>

<style scoped>
.home {
  display: block;
  width: 100%;
  overflow: visible;
}
.house {
  fill: var(--pulse-solid-2);
  stroke: color-mix(in srgb, var(--pulse-accent) 60%, transparent);
  stroke-width: 2;
}
.room {
  fill: var(--pulse-solid);
  stroke: var(--pulse-border);
}
.led {
  fill: var(--pulse-healthy);
}
text {
  font: 600 15px var(--pulse-font-display);
  fill: var(--pulse-text);
}
.name {
  font-weight: 500;
  fill: var(--pulse-text-muted);
}
.pipe,
.run,
.look {
  fill: none;
  stroke: var(--pulse-border);
  stroke-width: 2;
}
.run {
  stroke: var(--pulse-accent);
  stroke-width: 3;
  stroke-linecap: round;
  stroke-dasharray: 16 100;
  animation: run 3.4s linear infinite;
}
@keyframes run {
  to { stroke-dashoffset: -464; }
}
.look {
  stroke: var(--pulse-text-muted);
  stroke-dasharray: 2 8;
  stroke-linecap: round;
  stroke-width: 3;
}
.browser rect {
  fill: var(--pulse-solid);
  stroke: var(--pulse-text-muted);
}
.browser path {
  fill: none;
  stroke: var(--pulse-border);
}
.browser circle {
  fill: var(--pulse-text-muted);
}
.browser .line {
  stroke: var(--pulse-accent);
  stroke-width: 3;
  stroke-linecap: round;
  stroke-linejoin: round;
}
@media (max-width: 640px) {
  text { font-size: 18.5px; }
}
@media (prefers-reduced-motion: reduce) {
  .run { animation: none; }
}
</style>
