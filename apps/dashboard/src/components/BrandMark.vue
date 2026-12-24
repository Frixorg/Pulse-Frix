<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { calm } from "@/lib/theme";

// The PulseFrix logo mark. Source artwork: docs/brand/mark-horizon.svg.
//
// The surface of the solid half is a wave travelling left to right. It is held
// still at both rims and swells in between, so a crest is born at the left,
// grows, and melts away at the right. Once per cycle it is exactly the static
// logo, which is also what reduced-motion users see. A fainter wave trails
// behind it, visible only while the water moves fast.
//
//   once     rises into shape, sends one wave through, then rests (default)
//   beat     never quite stops: lingers on the logo, then flows on: "live"
//   loading  flows at one speed: "working on it"
//   still    never moves
//
// Decorative: always pair it with text (the product name, a loading message).
const props = withDefaults(defineProps<{ size?: number; motion?: "once" | "beat" | "loading" | "still" }>(), {
  size: 24,
  motion: "once",
});
/** A crest is about to reach the left rim, or has just left at the right. */
const emit = defineEmits<{ arrive: []; leave: [] }>();

const LOGO = "M10.5 56H10.6C14.4 56 18.3 54.5 22.2 51.4C24.9 49.3 27.6 46 30.3 42.5C33 38.9 35.7 35.5 38.4 35.5C42.3 35.5 46.1 44.7 50 56C53.9 67.3 57.7 76.5 61.6 76.5C64.3 76.5 67 73.1 69.7 69.5C72.4 66 75.1 62.7 77.8 60.6C81.7 57.5 85.6 56 89.4 56H89.5A5 5 0 0 1 94.3 62.3A46 46 0 0 1 5.7 62.3A5 5 0 0 1 10.5 56Z";
const BOWL = "A5 5 0 0 1 94.3 62.3A46 46 0 0 1 5.7 62.3A5 5 0 0 1 10.5 56Z";
const LEFT = 10.5;
const WIDTH = 79;
/** Height of the logo's own curve from the left rim to the middle; the right half mirrors it. */
const HALF = [0, 0.1, 0.5, 1.2, 2.1, 3.3, 4.7, 6.5, 8.6, 10.9, 13.4, 16, 18.2, 19.8, 20.5, 19.9, 17.9, 14.7, 10.5, 5.5, 0];
const N = (HALF.length - 1) * 2;
const POINTS = Array.from({ length: N + 1 }, (_, i) => {
  const x = LEFT + (WIDTH * i) / N;
  const rim = Math.sin((Math.PI * i) / N) ** 2;
  const angle = ((x - 50) * Math.PI * 2) / 70;
  const logo = i <= N / 2 ? HALF[i] : -HALF[N - i];
  // What a plain wave misses of the logo's curve.
  return { x, rim, angle, rest: logo + 29.3 * rim * Math.sin(angle) };
});

const wave = ref<SVGPathElement | null>(null);
const wake = ref<SVGPathElement | null>(null);

/** The surface `at` (0 to 1) through its cycle, as a smooth curve closed by the bowl. */
function shape(at: number, height: number) {
  const phase = at * Math.PI * 2;
  // Calmer away from the logo: mid-cycle crests stay below its peak.
  const swell = 29.3 - 11.5 * (1 - Math.cos(Math.PI * at) ** 10);
  const y = POINTS.map((p) => 56 + height * (swell * p.rim * Math.sin(p.angle - phase) - p.rest * Math.cos(phase)));
  const slope = (i: number) => (i === 0 || i === N ? 0 : (y[i + 1] - y[i - 1]) / 6);
  const third = WIDTH / N / 3;
  let d = `M${LEFT} 56`;
  for (let i = 1; i <= N; i++) {
    const { x } = POINTS[i];
    d += `C${(x - third * 2).toFixed(2)} ${(y[i - 1] + slope(i - 1)).toFixed(2)} ${(x - third).toFixed(2)} ${(y[i] - slope(i)).toFixed(2)} ${x.toFixed(2)} ${y[i].toFixed(2)}`;
  }
  return d + BOWL;
}

let frame = 0;
let before = 0;
let at = 0;
let speed = 0;
let height = 0;
let passing = false;

/** Cycles per second. It depends only on where the wave is, so changing the mode never jumps. */
function pace() {
  const mid = Math.sin(Math.PI * at) ** 2;
  if (props.motion === "loading") return 0.5;
  if (props.motion === "beat") return 0.08 + 0.33 * mid;
  return Math.min(0.3 + 0.8 * mid, (1 - at) * 2.4 + 0.01);
}
function tick(t: number) {
  // A tab that was hidden must not jump ahead.
  const dt = Math.min(0.05, (t - before) / 1000);
  before = t;
  height = Math.min(1, height + dt / 1.4);
  speed += (pace() - speed) * (1 - Math.exp(-dt * 7));
  const from = at;
  at += speed * dt;
  if (from < 0.2 && at >= 0.2) emit("arrive");
  if (from < 0.85 && at >= 0.85) emit("leave");
  if (at >= 1) {
    passing = props.motion === "beat" || props.motion === "loading";
    at = passing ? at - 1 : 0;
  }
  const risen = height * height * (3 - 2 * height);
  wave.value?.setAttribute("d", shape(at, risen));
  wake.value?.setAttribute("d", shape((at + 0.86) % 1, risen * 0.8));
  wake.value?.setAttribute("opacity", passing ? Math.min(0.3, Math.max(0, speed - 0.08)).toFixed(3) : "0");
  if (passing || height < 1) frame = requestAnimationFrame(tick);
  else frame = speed = 0;
}
function flow() {
  if (props.motion === "still" || calm()) return;
  passing = true;
  if (frame) return;
  before = performance.now();
  frame = requestAnimationFrame(tick);
}

// Hovering the logo link sends one wave through it.
let link: HTMLElement | null | undefined;
onMounted(() => {
  flow();
  link = wave.value?.closest("a");
  link?.addEventListener("pointerenter", flow);
});
onBeforeUnmount(() => {
  cancelAnimationFrame(frame);
  link?.removeEventListener("pointerenter", flow);
});
watch(() => props.motion, flow);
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
    <path ref="wake" fill="currentColor" opacity="0" :d="LOGO" />
    <path ref="wave" fill="currentColor" :d="LOGO" />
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
}
.is-once .ring,
.is-beat .ring {
  animation: bm-draw 1.4s cubic-bezier(0.45, 0, 0.25, 1);
}
@media (prefers-reduced-motion: reduce) {
  .brand-mark .ring {
    animation: none;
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
