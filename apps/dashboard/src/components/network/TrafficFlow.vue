<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { bytes } from "@/lib/format";

// Traffic between the internet and the server: two woven streams with light
// travelling along them. Busier traffic means faster and more of it. Drawn on
// a canvas so a new reading eases into the motion instead of restarting it.
const props = defineProps<{ rateIn?: number; rateOut?: number; name: string }>();

const canvas = ref<HTMLCanvasElement | null>(null);
const shown = ref({ in: props.rateIn ?? 0, out: props.rateOut ?? 0 });
const text = (v: number | undefined, now: number) => (v === undefined ? "–" : `${bytes(Math.round(now))}/s`);
const inText = computed(() => text(props.rateIn, shown.value.in));
const outText = computed(() => text(props.rateOut, shown.value.out));

const STRANDS = 5;
const PACKETS = 16;
const TAIL = 14;
/** 0 when idle, 1 at about 100 MB/s; every tenfold step looks the same size. */
const energy = (v?: number) => (v && v > 0 ? Math.min(1, Math.max(0.12, Math.log10(v) / 8)) : 0);

interface Stream {
  dir: 1 | -1;
  y: number;
  level: number;
  phase: number;
  color: string;
  packets: { at: number; strand: number }[];
}
const stream = (dir: 1 | -1, y: number, v?: number): Stream => ({
  dir,
  y,
  level: energy(v),
  phase: dir * 2,
  color: "#fff",
  packets: Array.from({ length: PACKETS }, (_, i) => ({
    // Uneven gaps, one shared speed: never in step, never bunched up.
    at: (i * 0.618) % 1,
    strand: (i * 2) % STRANDS,
  })),
});
const streams = [stream(1, 0.29, props.rateIn), stream(-1, 0.71, props.rateOut)];

let ctx: CanvasRenderingContext2D | null = null;
let w = 0;
let h = 0;
let frame = 0;
let before = 0;
let watcher: ResizeObserver | undefined;
const system = window.matchMedia("(prefers-reduced-motion: reduce)");
const calm = () => system.matches || document.documentElement.classList.contains("reduce-motion");

function colors() {
  const light = document.documentElement.classList.contains("light");
  streams[0].color = getComputedStyle(document.documentElement).getPropertyValue("--pulse-accent").trim() || "#c7f542";
  streams[1].color = light ? "#2a78d6" : "#5b9df5";
}
/** Strands meet at both ends and open up in the middle. */
function yAt(s: Stream, strand: number, u: number) {
  const open = Math.sin(Math.PI * u) ** 0.7;
  const swell = Math.sin(u * Math.PI * 2 * (w / 420) - s.phase * s.dir + strand * 0.55);
  return h * s.y + open * (swell * h * 0.1 + (strand - (STRANDS - 1) / 2) * h * 0.034);
}

function draw() {
  if (!ctx) return;
  ctx.clearRect(0, 0, w, h);
  ctx.lineCap = "round";
  for (const s of streams) {
    const fade = ctx.createLinearGradient(0, 0, w, 0);
    fade.addColorStop(0, "transparent");
    fade.addColorStop(0.12, s.color);
    fade.addColorStop(0.88, s.color);
    fade.addColorStop(1, "transparent");
    ctx.strokeStyle = fade;
    ctx.lineWidth = 1.25;
    ctx.globalAlpha = 0.16 + s.level * 0.2;
    for (let i = 0; i < STRANDS; i++) {
      ctx.beginPath();
      for (let x = 0; x <= w; x += 8) ctx.lineTo(x, yAt(s, i, x / w));
      ctx.stroke();
    }
    // The last packet fades in, so the count changes without popping.
    const count = s.level * PACKETS;
    ctx.fillStyle = ctx.strokeStyle = s.color;
    s.packets.forEach((p, i) => {
      const alpha = Math.min(1, Math.max(0, count - i)) * Math.min(1, Math.sin(Math.PI * p.at) * 3);
      if (alpha <= 0) return;
      const u = s.dir > 0 ? p.at : 1 - p.at;
      const step = ((0.05 + s.level * 0.07) / TAIL) * s.dir;
      for (let k = TAIL; k > 0; k--) {
        const a = u - step * k;
        const b = a + step;
        if (a < 0 || a > 1 || b < 0 || b > 1) continue;
        ctx!.globalAlpha = alpha * (1 - k / (TAIL + 1)) ** 1.6;
        ctx!.lineWidth = 2.6 * (1 - k / (TAIL * 1.6));
        ctx!.beginPath();
        ctx!.moveTo(a * w, yAt(s, p.strand, a));
        ctx!.lineTo(b * w, yAt(s, p.strand, b));
        ctx!.stroke();
      }
      for (const [r, o] of [[7, 0.14], [2.4, 1]] as const) {
        ctx!.globalAlpha = alpha * o;
        ctx!.beginPath();
        ctx!.arc(u * w, yAt(s, p.strand, u), r, 0, Math.PI * 2);
        ctx!.fill();
      }
    });
  }
  ctx.globalAlpha = 1;
}

function tick(t: number) {
  // A tab that was hidden must not jump ahead.
  const dt = Math.min(0.05, (t - before) / 1000);
  before = t;
  const ease = 1 - Math.exp(-dt * 1.8);
  const target = { in: props.rateIn ?? 0, out: props.rateOut ?? 0 };
  const near = (a: number, b: number) => (Math.abs(b - a) < Math.max(1, b * 0.002) ? b : a + (b - a) * ease);
  const next = { in: near(shown.value.in, target.in), out: near(shown.value.out, target.out) };
  if (next.in !== shown.value.in || next.out !== shown.value.out) shown.value = next;
  [props.rateIn, props.rateOut].forEach((v, i) => {
    const s = streams[i];
    s.level += (energy(v) - s.level) * ease;
    s.phase += dt * (0.35 + s.level * 1.5);
    for (const p of s.packets) p.at = (p.at + dt * (0.04 + s.level * 0.24)) % 1;
  });
  draw();
  frame = requestAnimationFrame(tick);
}
/** Without motion: the same picture, standing still. */
function still() {
  shown.value = { in: props.rateIn ?? 0, out: props.rateOut ?? 0 };
  streams[0].level = energy(props.rateIn);
  streams[1].level = energy(props.rateOut);
  draw();
}
function start() {
  cancelAnimationFrame(frame);
  if (calm()) return still();
  before = performance.now();
  frame = requestAnimationFrame(tick);
}
function size() {
  const el = canvas.value;
  if (!el || !ctx) return;
  const dpr = Math.min(2, window.devicePixelRatio || 1);
  w = el.clientWidth;
  h = el.clientHeight;
  el.width = Math.round(w * dpr);
  el.height = Math.round(h * dpr);
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  draw();
}
function onTheme() {
  colors();
  draw();
}

onMounted(() => {
  ctx = canvas.value?.getContext("2d") ?? null;
  colors();
  size();
  watcher = new ResizeObserver(size);
  if (canvas.value) watcher.observe(canvas.value);
  window.addEventListener("pulse-theme", onTheme);
  system.addEventListener("change", start);
  start();
});
onBeforeUnmount(() => {
  cancelAnimationFrame(frame);
  watcher?.disconnect();
  window.removeEventListener("pulse-theme", onTheme);
  system.removeEventListener("change", start);
});
watch(() => [props.rateIn, props.rateOut], () => calm() && still());
</script>

<template>
  <section class="flow">
    <div class="end">
      <svg viewBox="0 0 48 48" aria-hidden="true"><circle cx="24" cy="24" r="17" /><path d="M7 24h34M24 7c-10 9-10 25 0 34M24 7c10 9 10 25 0 34" /></svg>
      <b>Internet</b>
    </div>
    <div class="mid">
      <p><i class="in"></i><b>{{ inText }}</b> in</p>
      <canvas ref="canvas" aria-hidden="true"></canvas>
      <p><i class="out"></i><b>{{ outText }}</b> out</p>
    </div>
    <div class="end">
      <svg viewBox="0 0 48 48" aria-hidden="true"><rect x="8" y="9" width="32" height="9" rx="2.5" /><rect x="8" y="20" width="32" height="9" rx="2.5" /><rect x="8" y="31" width="32" height="9" rx="2.5" /><path d="M13 13.5h.01M13 24.5h.01M13 35.5h.01M20 13.5h14M20 24.5h14M20 35.5h14" /></svg>
      <b>{{ name }}</b>
    </div>
  </section>
</template>

<style scoped>
.flow {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 20px 26px;
  border-radius: 18px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-solid);
}
.end {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  width: 116px;
  flex-shrink: 0;
  font-size: 13px;
  text-align: center;
  overflow-wrap: anywhere;
}
.end svg {
  width: 54px;
  height: 54px;
  fill: none;
  stroke: var(--pulse-text);
  stroke-width: 1.6;
  stroke-linecap: round;
}
.mid {
  flex: 1;
  min-width: 0;
}
canvas {
  display: block;
  width: 100%;
  height: 168px;
}
p {
  display: flex;
  align-items: baseline;
  justify-content: center;
  gap: 7px;
  margin: 0;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
p b {
  font-family: var(--pulse-font-display);
  font-size: 22px;
  color: var(--pulse-text);
  font-variant-numeric: tabular-nums;
}
p i {
  width: 9px;
  height: 9px;
  align-self: center;
  border-radius: 50%;
  background: var(--pulse-accent);
}
p i.out {
  background: #5b9df5;
}
html.light p i.out {
  background: #2a78d6;
}
@media (max-width: 640px) {
  .flow {
    gap: 2px;
    padding: 18px 8px;
  }
  .end {
    width: 64px;
    font-size: 12px;
  }
  .end svg {
    width: 40px;
    height: 40px;
  }
  canvas {
    height: 110px;
  }
  p b {
    font-size: 18px;
  }
}
</style>
