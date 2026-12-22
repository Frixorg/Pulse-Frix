<script setup lang="ts">
import { useId } from "vue";

// The PulseFrix logo mark. Source artwork: docs/brand/mark-horizon.svg.
//
// The solid half is a waveform twice as wide as the circle, so sliding it by
// one period sends the pulse out one side and in the other. At rest it is
// exactly the static logo, which is also what reduced-motion users see. A
// fainter wave trails behind it, visible only while the logo is moving.
//
//   once     draws itself in, then rests (default)
//   beat     as above, then one beat every few seconds: "live"
//   loading  the pulse travels without stopping: "working on it"
//   still    never moves
//
// Decorative: always pair it with text (the product name, a loading message).
withDefaults(defineProps<{ size?: number; motion?: "once" | "beat" | "loading" | "still" }>(), {
  size: 24,
  motion: "once",
});

const clip = `bm-${useId()}`;
</script>

<template>
  <svg
    class="brand-mark"
    :class="`is-${motion}`"
    viewBox="0 0 100 100"
    :width="size"
    :height="size"
    aria-hidden="true"
  >
    <!-- The lower half of the disc, corners rounded, plus the space inside the ring, so a
         travelling peak curves away from the ring instead of touching it. -->
    <clipPath :id="clip">
      <path d="M10.5 56H89.5A5 5 0 0 1 94.3 62.3A46 46 0 0 1 5.7 62.3A5 5 0 0 1 10.5 56Z" />
      <path d="M9 57V56C14 56 17 53 17.24 46A33 33 0 0 1 82.76 46C83 53 86 56 91 56V57Z" />
    </clipPath>
    <g :clip-path="`url(#${clip})`">
      <path class="wake" fill="currentColor" d="M-100 56H-98.6C-93.2 55.7 -87.8 55.4 -82.4 53.1C-79.2 51.8 -76.1 49.6 -73 47.4C-69.8 45.2 -66.7 43 -63.5 43C-59 43 -54.5 48.9 -50 56C-45.5 63.1 -41 69 -36.5 69C-33.3 69 -30.2 66.8 -27 64.6C-23.9 62.4 -20.8 60.2 -17.6 58.9C-12.2 56.6 -6.8 56.3 -1.4 56.1H1.4C6.8 55.7 12.2 55.4 17.6 53.1C20.8 51.8 23.9 49.6 27.1 47.4C30.2 45.2 33.4 43 36.5 43C41 43 45.5 48.9 50 56C54.5 63.1 59 69 63.5 69C66.7 69 69.8 66.8 73 64.6C76.1 62.4 79.2 60.2 82.4 58.9C87.8 56.6 93.2 56.3 98.6 56.1H100V100H-100Z" />
      <path class="wave" fill="currentColor" d="M-100 56H-89.4C-85.6 56 -81.7 54.5 -77.8 51.4C-75.1 49.3 -72.4 46 -69.7 42.5C-67 38.9 -64.3 35.5 -61.6 35.5C-57.7 35.5 -53.9 44.7 -50 56C-46.1 67.3 -42.3 76.5 -38.4 76.5C-35.7 76.5 -33 73.1 -30.3 69.5C-27.6 66 -24.9 62.7 -22.2 60.6C-18.3 57.5 -14.4 56 -10.6 56H10.6C14.4 56 18.3 54.5 22.2 51.4C24.9 49.3 27.6 46 30.3 42.5C33 38.9 35.7 35.5 38.4 35.5C42.3 35.5 46.1 44.7 50 56C53.9 67.3 57.7 76.5 61.6 76.5C64.3 76.5 67 73.1 69.7 69.5C72.4 66 75.1 62.7 77.8 60.6C81.7 57.5 85.6 56 89.4 56H100V100H-100Z" />
    </g>
    <path
      class="ring"
      fill="none"
      stroke="currentColor"
      stroke-width="8"
      stroke-linecap="round"
      pathLength="1"
      d="M8.6 43A42 42 0 0 1 91.4 43"
    />
  </svg>
</template>

<style scoped>
.brand-mark {
  display: block;
  flex-shrink: 0;
  color: var(--pulse-accent);
  --glide: cubic-bezier(0.45, 0, 0.25, 1);
}
.wake {
  opacity: 0;
}
.is-once .wave {
  animation: bm-sweep 1.8s var(--glide);
}
.is-once .wake {
  animation: bm-wake 1.8s var(--glide);
}
.is-beat .wave {
  animation:
    bm-sweep 1.8s var(--glide),
    bm-beat 6s 1.8s infinite;
}
.is-beat .wake {
  animation:
    bm-wake 1.8s var(--glide),
    bm-wake-beat 6s 1.8s infinite;
}
/* Constant speed, so the loop has no visible seam. */
.is-loading .wave {
  animation: bm-sweep 2s linear infinite;
}
.is-loading .wake {
  opacity: 0.35;
  animation: bm-sweep 3.2s linear infinite;
}
.is-once .ring,
.is-beat .ring {
  animation: bm-draw 1.4s var(--glide);
}
/* Hovering the logo link sends one wave through it. */
@media (hover: hover) and (prefers-reduced-motion: no-preference) {
  a:hover .wave {
    animation: bm-hover 1.6s var(--glide);
  }
  a:hover .wake {
    animation: bm-wake-hover 1.6s var(--glide);
  }
}
@media (prefers-reduced-motion: reduce) {
  .brand-mark .wave,
  .brand-mark .wake,
  .brand-mark .ring {
    animation: none;
  }
}
@keyframes bm-sweep {
  to { transform: translateX(100px); }
}
@keyframes bm-hover {
  to { transform: translateX(100px); }
}
/* The wake starts behind the wave and fades as it settles. */
@keyframes bm-wake {
  from { transform: translateX(-24px); }
  50% { opacity: 0.4; }
  to { transform: translateX(100px); }
}
@keyframes bm-wake-hover {
  from { transform: translateX(-24px); }
  50% { opacity: 0.4; }
  to { transform: translateX(100px); }
}
@keyframes bm-beat {
  0%,
  68% {
    transform: translateX(0);
    animation-timing-function: var(--glide);
  }
  100% { transform: translateX(100px); }
}
@keyframes bm-wake-beat {
  0%,
  68% {
    opacity: 0;
    transform: translateX(-24px);
    animation-timing-function: ease-in;
  }
  84% {
    opacity: 0.4;
    transform: translateX(38px);
    animation-timing-function: ease-out;
  }
  100% {
    opacity: 0;
    transform: translateX(100px);
  }
}
@keyframes bm-draw {
  from {
    opacity: 0;
    stroke-dasharray: 0 1.2;
  }
  20% { opacity: 1; }
  to { stroke-dasharray: 1 1.2; }
}
</style>
