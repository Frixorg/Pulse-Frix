<script setup lang="ts">
// What the installer does to a server, phase by phase: a light passes over
// what is there, then Pulse gets a box of its own next to it.
defineProps<{ phase: number; small?: boolean }>();
const THINGS = ["Your app", "Database", "Nginx", "Firewall", "Your files"];
const spot = (i: number) => ({ x: 30 + (i % 3) * 196, y: 32 + Math.floor(i / 3) * 94 });
</script>

<template>
  <svg class="safe" :class="`p${phase}`" viewBox="0 0 640 238" aria-hidden="true">
    <defs>
      <clipPath id="safe-case"><rect x="2" y="2" width="636" height="234" rx="22" /></clipPath>
      <linearGradient id="safe-beam"><stop offset="0" stop-color="var(--pulse-accent)" stop-opacity="0" /><stop offset="1" stop-color="var(--pulse-accent)" stop-opacity="0.28" /></linearGradient>
    </defs>
    <rect class="case" x="2" y="2" width="636" height="234" rx="22" />
    <g v-for="(t, i) in THINGS" :key="t" :transform="`translate(${spot(i).x} ${spot(i).y})`">
      <rect class="thing" width="184" height="80" rx="14" />
      <text x="20" :y="small ? 46 : 35">{{ t }}</text>
      <text v-if="!small" class="state" x="20" y="57">{{ phase === 0 ? "looking" : "unchanged" }}</text>
      <path class="tick" d="M150 28l5 5 10-11" />
    </g>
    <g class="pulse" transform="translate(422 126)">
      <rect width="184" height="80" rx="14" />
      <text x="20" :y="small ? 46 : 35">Pulse</text>
      <text v-if="!small" class="state" x="20" y="57">{{ phase === 1 ? "planned" : "in its own box" }}</text>
    </g>
    <g clip-path="url(#safe-case)"><g class="beam"><rect x="-130" width="130" height="238" fill="url(#safe-beam)" /><path d="M0 0V238" /></g></g>
  </svg>
</template>

<style scoped>
.safe {
  display: block;
  width: 100%;
}
.case {
  fill: var(--pulse-solid-2);
  stroke: var(--pulse-border);
  stroke-width: 1.5;
}
.thing {
  fill: var(--pulse-solid);
  stroke: var(--pulse-border);
}
text {
  font: 600 17px var(--pulse-font-display);
  fill: var(--pulse-text);
}
.state {
  font-size: 14.5px;
  font-weight: 400;
  fill: var(--pulse-text-muted);
}
.tick {
  fill: none;
  stroke: var(--pulse-healthy);
  stroke-width: 3;
  stroke-linecap: round;
  stroke-linejoin: round;
  opacity: 0;
  transition: opacity 0.25s ease;
}
.p1 .tick,
.p2 .tick {
  opacity: 1;
}
.pulse {
  opacity: 0;
  transition: opacity 0.3s ease;
}
.pulse rect {
  fill: transparent;
  stroke: var(--pulse-accent);
  stroke-width: 2;
  stroke-dasharray: 7 7;
  transition: fill 0.3s ease;
}
.p1 .pulse,
.p2 .pulse {
  opacity: 1;
}
.p2 .pulse rect {
  fill: var(--pulse-accent);
  stroke-dasharray: none;
}
.p2 .pulse text {
  fill: var(--pulse-accent-ink);
}
.beam {
  opacity: 0;
}
.beam path {
  stroke: var(--pulse-accent);
  stroke-width: 2.5;
}
.p0 .beam {
  opacity: 1;
  animation: sweep 4.5s cubic-bezier(0.45, 0, 0.55, 1) infinite;
}
@keyframes sweep {
  from { transform: translateX(0); }
  80%, to { transform: translateX(775px); }
}
@media (max-width: 640px) {
  text { font-size: 22px; }
  .state { font-size: 19px; }
}
@media (prefers-reduced-motion: reduce) {
  .p0 .beam { animation: none; transform: translateX(320px); }
}
</style>
