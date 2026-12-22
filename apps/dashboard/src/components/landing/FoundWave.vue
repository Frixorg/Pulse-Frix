<script setup lang="ts">
// What Pulse finds by itself: a pulse runs along the line and wakes each thing
// up as it passes.
const FOUND = [
  { name: "Containers", d: "M4 8l8-4 8 4v8l-8 4-8-4zM4 8l8 4 8-4M12 12v8" },
  { name: "Websites", d: "M12 3a9 9 0 100 18 9 9 0 000-18zM3.5 9.5h17M3.5 14.5h17M12 3c-5 5-5 13 0 18M12 3c5 5 5 13 0 18" },
  { name: "Databases", d: "M5 6.5c0-4 14-4 14 0s-14 4-14 0v11c0 4 14 4 14 0v-11M5 12c0 4 14 4 14 0" },
  { name: "Open ports", d: "M6 20V6a2 2 0 012-2h8a2 2 0 012 2v14M3 20h18M14.5 12v.5" },
  { name: "Certificates", d: "M12 3l7.5 3v5.5c0 4.5-3 7.5-7.5 9.5-4.500-2-7.500-5-7.500-9.500V6zM8.800 12l2.300 2.300 4.200-4.300" },
  { name: "Disks", d: "M5 5h14l2 8v5a1.500 1.500 0 01-1.500 1.500h-15A1.500 1.500 0 013 18v-5zM3 13h18M17 16.300h.5" },
  { name: "Logs", d: "M5 6h14M5 10.500h9M5 15h12M5 19.500h6" },
];
const N = FOUND.length;
const W = 1080;
const x = (i: number) => (W / N) * (i + 0.5);
const y = (i: number) => (i % 2 ? 128 : 58);
const line = (() => {
  let d = `M0 93`;
  let px = 0;
  let py = 93;
  for (let i = 0; i <= N; i++) {
    const nx = i < N ? x(i) : W;
    const ny = i < N ? y(i) : 93;
    const mid = (px + nx) / 2;
    d += `C${mid} ${py} ${mid} ${ny} ${nx} ${ny}`;
    px = nx;
    py = ny;
  }
  return d;
})();
</script>

<template>
  <div class="found-wave">
    <svg class="path" viewBox="0 0 1080 190" preserveAspectRatio="none" aria-hidden="true">
      <path :d="line" /><path class="run" :d="line" pathLength="100" />
    </svg>
    <ul>
      <li v-for="(f, i) in FOUND" :key="f.name" :style="{ '--x': `${(x(i) / W) * 100}%`, '--y': `${y(i)}px`, '--at': `${((i + 0.5) / N) * 6}s` }">
        <span><svg viewBox="0 0 24 24" aria-hidden="true"><path :d="f.d" /></svg></span>{{ f.name }}
      </li>
    </ul>
  </div>
</template>

<style scoped>
.found-wave {
  position: relative;
  height: 210px;
  margin-top: 46px;
}
svg {
  fill: none;
  stroke: currentColor;
  stroke-width: 1.7;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.path {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 190px;
  stroke: var(--pulse-border);
  -webkit-mask-image: linear-gradient(90deg, transparent, #000 9%, #000 91%, transparent);
  mask-image: linear-gradient(90deg, transparent, #000 9%, #000 91%, transparent);
}
.path path {
  stroke-width: 2.5;
  vector-effect: non-scaling-stroke;
}
.path .run {
  stroke: var(--pulse-accent);
  stroke-dasharray: 9 200;
  animation: run 6s linear infinite;
}
@keyframes run {
  from { stroke-dashoffset: 9; }
  to { stroke-dashoffset: -100; }
}
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  position: absolute;
  left: var(--x);
  top: calc(var(--y) - 35px);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 9px;
  width: 120px;
  margin-left: -60px;
  font-size: 15px;
}
span {
  display: grid;
  place-items: center;
  width: 70px;
  height: 70px;
  border: 1px solid var(--pulse-border);
  border-radius: 24px;
  background: var(--pulse-solid);
  animation: wake 6s var(--at) cubic-bezier(0.22, 1, 0.36, 1) infinite backwards;
}
span svg {
  width: 30px;
}
@keyframes wake {
  0% { transform: none; color: var(--pulse-text); border-color: var(--pulse-border); background: var(--pulse-solid); }
  5% { transform: translateY(-7px) scale(1.09); color: var(--pulse-accent-ink); border-color: var(--pulse-accent); background: var(--pulse-accent); }
  32%, 100% { transform: none; color: var(--pulse-text); border-color: var(--pulse-border); background: var(--pulse-solid); }
}
@media (max-width: 820px) {
  .found-wave {
    height: auto;
    margin-top: 32px;
  }
  .path {
    display: none;
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 22px 6px;
  }
  li {
    position: static;
    width: 100px;
    margin: 0;
    font-size: 14px;
  }
}
@media (prefers-reduced-motion: reduce) {
  span {
    animation: none;
  }
  .run {
    display: none;
  }
}
</style>
