<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";
import AtmosphereBg from "@/components/AtmosphereBg.vue";

// The dashboard's tiled background, awake: tiles light up now and then, and
// the grid brightens around the pointer.
const light = ref<HTMLElement | null>(null);
// Column (from the middle), row, start and length of each tile's glow.
const TILES = [
  [-7, 1, 0, 9], [6, 2, 2.5, 11], [-5, 4, 5, 10], [4, 0, 7, 9], [-8, 7, 3.5, 12], [7, 6, 6, 10],
  [-3, 9, 1.5, 11], [5, 9, 8, 12], [-6, 11, 4, 10], [8, 11, 0.8, 9], [2, 12, 6.5, 11],
];
let frame = 0;
function move(e: PointerEvent) {
  if (e.pointerType !== "mouse") return;
  cancelAnimationFrame(frame);
  frame = requestAnimationFrame(() => {
    light.value?.style.setProperty("--x", `${e.clientX}px`);
    light.value?.style.setProperty("--y", `${e.clientY}px`);
    light.value?.classList.add("on");
  });
}
const leave = () => light.value?.classList.remove("on");
onMounted(() => {
  window.addEventListener("pointermove", move, { passive: true });
  document.documentElement.addEventListener("pointerleave", leave);
});
onBeforeUnmount(() => {
  cancelAnimationFrame(frame);
  window.removeEventListener("pointermove", move);
  document.documentElement.removeEventListener("pointerleave", leave);
});
</script>

<template>
  <div aria-hidden="true">
    <AtmosphereBg />
    <div class="field">
      <i v-for="([c, r, d, s], n) in TILES" :key="n" :style="{ '--c': c, '--r': r, animationDelay: `${d}s`, animationDuration: `${s}s` }"></i>
      <div ref="light" class="light"></div>
    </div>
  </div>
</template>

<style scoped>
.field {
  position: fixed;
  inset: 0;
  z-index: 0;
  overflow: hidden;
  pointer-events: none;
}
/* Whole tiles from the left edge, like the grid, but gathered round the middle. */
i {
  position: absolute;
  left: calc(round(50vw, 64px) + var(--c) * 64px + 1px);
  top: calc(var(--r) * 64px + 1px);
  width: 63px;
  height: 63px;
  background: var(--pulse-accent);
  opacity: 0;
  animation: glow 10s ease-in-out infinite;
}
@keyframes glow {
  0%, 60%, 100% { opacity: 0; }
  25% { opacity: 0.09; }
}
.light {
  position: absolute;
  inset: 0;
  opacity: 0;
  transition: opacity 0.6s;
  background-image:
    linear-gradient(var(--pulse-accent) 1px, transparent 1px),
    linear-gradient(90deg, var(--pulse-accent) 1px, transparent 1px);
  background-size: 64px 64px;
  -webkit-mask-image: radial-gradient(circle 230px at var(--x, 50%) var(--y, 0), rgb(0 0 0 / 0.4), transparent);
  mask-image: radial-gradient(circle 230px at var(--x, 50%) var(--y, 0), rgb(0 0 0 / 0.4), transparent);
}
.light.on {
  opacity: 1;
}
@media (prefers-reduced-motion: reduce) {
  i {
    animation: none;
  }
}
</style>
