<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import type { Resource, Topology } from "@/api/types";
import { LANES, NODE_H, NODE_W, buildGraph, laneOf, layoutGraph, type NodeKind, type Placed } from "./graph";

const props = withDefaults(
  defineProps<{ topology: Topology | null; resources?: Resource[]; loading?: boolean }>(),
  { resources: () => [], loading: false },
);

const full = ref(false);
const query = ref("");
const hidden = ref<Set<NodeKind>>(new Set());
const selectedId = ref<string | null>(null);
const hoverId = ref<string | null>(null);

const stage = ref<HTMLDivElement | null>(null);
const size = ref({ w: 900, h: 420 });
const view = ref({ x: 0, y: 0, k: 1 });
const smooth = ref(false); // ease button-driven moves, never drags
let touched = false; // the operator moved the view; stop auto-fitting

const graph = computed(() => buildGraph(props.topology, props.resources));
const counts = computed(() => {
  const m = new Map<NodeKind, number>();
  for (const n of graph.value.nodes) m.set(n.kind, (m.get(n.kind) ?? 0) + 1);
  return m;
});
const lanes = computed(() => LANES.filter((l) => counts.value.get(l.kind)));
const shown = computed(() => {
  const nodes = graph.value.nodes.filter((n) => !hidden.value.has(n.kind));
  const ids = new Set(nodes.map((n) => n.id));
  return { nodes, edges: graph.value.edges.filter((e) => ids.has(e.from) && ids.has(e.to)) };
});
const layout = computed(() => layoutGraph(shown.value, size.value.w - 40, size.value.h - 40));
const placed = computed(() => new Map(layout.value.nodes.map((n) => [n.id, n])));

const peers = computed(() => {
  const m = new Map<string, Set<string>>();
  for (const e of shown.value.edges) {
    if (!m.has(e.from)) m.set(e.from, new Set());
    if (!m.has(e.to)) m.set(e.to, new Set());
    m.get(e.from)!.add(e.to);
    m.get(e.to)!.add(e.from);
  }
  return m;
});

const selected = computed(() => (selectedId.value ? placed.value.get(selectedId.value) ?? null : null));
const focusId = computed(() => hoverId.value ?? (selected.value ? selectedId.value : null));

const lit = computed<Set<string> | null>(() => {
  const q = query.value.trim().toLowerCase();
  if (focusId.value) return new Set([focusId.value, ...(peers.value.get(focusId.value) ?? [])]);
  if (q) return new Set(shown.value.nodes.filter((n) => `${n.label} ${n.sub}`.toLowerCase().includes(q)).map((n) => n.id));
  return null;
});
const matchCount = computed(() => (query.value.trim() && !focusId.value ? lit.value?.size ?? 0 : null));

const edges = computed(() =>
  shown.value.edges.map((e) => {
    const a = placed.value.get(e.from)!;
    const b = placed.value.get(e.to)!;
    return {
      ...e,
      key: `${e.from}>${e.to}`,
      d: path(a, b, layout.value.vertical),
      flow: e.source !== "docker_network",
      on: focusId.value ? e.from === focusId.value || e.to === focusId.value : false,
      color: laneOf(b.kind).color,
    };
  }),
);

function path(a: Placed, b: Placed, vertical: boolean): string {
  if (vertical) {
    const [t, u] = a.y <= b.y ? [a, b] : [b, a];
    const x1 = t.x + NODE_W / 2;
    const x2 = u.x + NODE_W / 2;
    const y1 = t.y + NODE_H;
    const y2 = t.y === u.y ? u.y + NODE_H : u.y;
    const bend = t.y === u.y ? y1 + 24 : (y1 + y2) / 2;
    return `M${x1},${y1} C${x1},${bend} ${x2},${bend} ${x2},${y2}`;
  }
  const [l, r] = a.x <= b.x ? [a, b] : [b, a];
  const y1 = l.y + NODE_H / 2;
  const y2 = r.y + NODE_H / 2;
  const x1 = l.x + NODE_W;
  if (l.x === r.x) return `M${x1},${y1} C${x1 + 34},${y1} ${x1 + 34},${y2} ${x1},${y2}`;
  const bend = Math.max(28, (r.x - x1) / 2);
  return `M${x1},${y1} C${x1 + bend},${y1} ${r.x - bend},${y2} ${r.x},${y2}`;
}

const short = (s: string, n: number) => (s.length > n ? `${s.slice(0, n - 1)}…` : s);
const healthColor = (h?: string) =>
  ({ HEALTHY: "var(--pulse-healthy)", DEGRADED: "var(--pulse-degraded)", DOWN: "var(--pulse-down)" })[h ?? ""] ??
  "var(--pulse-unknown)";
const healthLabel = (h?: string) => (h ? h[0] + h.slice(1).toLowerCase() : "Not checked");
const SOURCES: Record<string, string> = {
  docker_network: "shares a Docker network",
  nginx_upstream: "routes traffic",
  reverse_proxy: "public entry",
  compose: "depends on",
};
const connections = computed(() =>
  selected.value
    ? shown.value.edges
        .filter((e) => e.from === selectedId.value || e.to === selectedId.value)
        .map((e) => ({
          node: placed.value.get(e.from === selectedId.value ? e.to : e.from)!,
          why: SOURCES[e.source] ?? e.source.replace(/_/g, " "),
        }))
    : [],
);

// --- view -------------------------------------------------------------------

const MIN = 0.12;
const MAX = 2.5;
const clampK = (k: number) => Math.min(MAX, Math.max(MIN, k));

function fit(animate = true) {
  touched = false;
  smooth.value = animate;
  const { width, height } = layout.value;
  const k = clampK(Math.min((size.value.w - 40) / width, (size.value.h - 40) / height, 1.15));
  view.value = { k, x: (size.value.w - width * k) / 2, y: (size.value.h - height * k) / 2 };
}
function zoomAt(cx: number, cy: number, factor: number) {
  const v = view.value;
  const k = clampK(v.k * factor);
  view.value = { k, x: cx - ((cx - v.x) * k) / v.k, y: cy - ((cy - v.y) * k) / v.k };
  touched = true;
}
function zoomBy(factor: number) {
  smooth.value = true;
  zoomAt(size.value.w / 2, size.value.h / 2, factor);
}

function local(e: { clientX: number; clientY: number }) {
  const r = stage.value!.getBoundingClientRect();
  return { x: e.clientX - r.left, y: e.clientY - r.top };
}
function onWheel(e: WheelEvent) {
  // Inline, a plain wheel keeps scrolling the page; ctrl/pinch zooms the map.
  if (!full.value && !e.ctrlKey && !e.metaKey) return;
  e.preventDefault();
  smooth.value = false;
  const p = local(e);
  zoomAt(p.x, p.y, Math.exp(-e.deltaY * (e.ctrlKey ? 0.01 : 0.0015)));
}

const pointers = new Map<number, { x: number; y: number }>();
let moved = 0;
let dragging = false;
function onDown(e: PointerEvent) {
  if (e.button !== 0) return;
  if (pointers.size === 0) moved = 0;
  pointers.set(e.pointerId, local(e));
  smooth.value = false;
}
function onMove(e: PointerEvent) {
  const prev = pointers.get(e.pointerId);
  if (!prev) return;
  const cur = local(e);
  const others = [...pointers].filter(([id]) => id !== e.pointerId).map(([, p]) => p);
  if (others.length) {
    const o = others[0];
    const before = Math.hypot(prev.x - o.x, prev.y - o.y) || 1;
    zoomAt((cur.x + o.x) / 2, (cur.y + o.y) / 2, Math.hypot(cur.x - o.x, cur.y - o.y) / before);
    moved = 99;
  } else {
    moved += Math.abs(cur.x - prev.x) + Math.abs(cur.y - prev.y);
    if (moved > 5) {
      // Capture only once it is a drag, so a plain click still reaches its node.
      if (!dragging) stage.value?.setPointerCapture(e.pointerId);
      dragging = true;
      view.value = { ...view.value, x: view.value.x + cur.x - prev.x, y: view.value.y + cur.y - prev.y };
      touched = true;
    }
  }
  pointers.set(e.pointerId, cur);
}
function onUp(e: PointerEvent) {
  pointers.delete(e.pointerId);
  dragging = false;
}
function onStageClick() {
  if (moved <= 5) selectedId.value = null;
}
function pick(id: string) {
  if (moved > 5) return;
  if (selectedId.value === id) selectedId.value = null;
  else if (phone.matches) goTo(id);
  else selectedId.value = id;
}
// On a phone the details are a sheet over the lower half of the screen, so the
// map comes up and the chosen node moves into what is left of it.
const phone = window.matchMedia("(max-width: 720px)");
function goTo(id: string) {
  selectedId.value = id;
  if (phone.matches && !full.value) stage.value?.scrollIntoView({ block: "start", behavior: "smooth" });
  const n = placed.value.get(id);
  if (!n) return;
  smooth.value = true;
  touched = true;
  const k = Math.max(view.value.k, 0.8);
  view.value = { k, x: size.value.w / 2 - (n.x + NODE_W / 2) * k, y: size.value.h * (!phone.matches ? 0.5 : full.value ? 0.25 : 0.15) - (n.y + NODE_H / 2) * k };
}

function toggleKind(k: NodeKind) {
  const s = new Set(hidden.value);
  if (s.has(k)) s.delete(k);
  else s.add(k);
  if (s.size < lanes.value.length) hidden.value = s; // never hide everything
}
async function setFull(on: boolean) {
  full.value = on;
  touched = false;
  await nextTick();
  measure();
  fit(false);
}
function onKey(e: KeyboardEvent) {
  if (e.key !== "Escape") return;
  if (selectedId.value) selectedId.value = null;
  else if (full.value) setFull(false);
}

function measure() {
  const el = stage.value;
  if (el && el.clientWidth > 0) size.value = { w: el.clientWidth, h: el.clientHeight };
}
let ro: ResizeObserver | null = null;
onMounted(() => {
  measure();
  fit(false);
  ro = new ResizeObserver(() => {
    measure();
    if (!touched) fit(false);
  });
  if (stage.value) ro.observe(stage.value);
  window.addEventListener("keydown", onKey);
});
onBeforeUnmount(() => {
  ro?.disconnect();
  window.removeEventListener("keydown", onKey);
});

// A refresh that changes nothing structural must not move the view.
const shape = computed(() => shown.value.nodes.map((n) => n.id).join("|"));
watch(shape, () => {
  if (selectedId.value && !placed.value.has(selectedId.value)) selectedId.value = null;
  fit(false);
});
</script>

<template>
  <Teleport to="body" :disabled="!full">
    <section class="topo" :class="{ full }" :role="full ? 'dialog' : undefined" :aria-modal="full || undefined" aria-label="Service topology">
      <header class="head">
        <div class="title">
          <h2>Service topology</h2>
          <span v-if="graph.nodes.length">{{ graph.nodes.length }} nodes · {{ graph.edges.length }} links</span>
        </div>
        <div v-if="graph.nodes.length" class="tools">
          <label class="search">
            <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-4-4" /></svg>
            <input v-model="query" type="search" placeholder="Find a service" aria-label="Find a service in the map" />
            <span v-if="matchCount !== null" class="hits">{{ matchCount }}</span>
          </label>
          <div class="btns">
            <button type="button" title="Zoom out" aria-label="Zoom out" @click="zoomBy(0.75)">
              <svg viewBox="0 0 24 24"><path d="M5 12h14" /></svg>
            </button>
            <button type="button" title="Zoom in" aria-label="Zoom in" @click="zoomBy(1.33)">
              <svg viewBox="0 0 24 24"><path d="M12 5v14M5 12h14" /></svg>
            </button>
            <button type="button" title="See everything" aria-label="Fit everything in view" @click="fit()">
              <svg viewBox="0 0 24 24"><path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" /><circle cx="12" cy="12" r="2.5" /></svg>
            </button>
          </div>
          <button type="button" class="full-btn" @click="setFull(!full)">
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path v-if="!full" d="M14 4h6v6M20 4l-7 7M10 20H4v-6M4 20l7-7" />
              <path v-else d="M20 10h-6V4M14 10l7-7M4 14h6v6M10 14l-7 7" />
            </svg>
            {{ full ? "Exit" : "Full screen" }}
          </button>
        </div>
      </header>

      <div v-if="lanes.length" class="kinds" role="group" aria-label="Show or hide node types">
        <button
          v-for="l in lanes"
          :key="l.kind"
          type="button"
          class="kind"
          :class="{ off: hidden.has(l.kind) }"
          :aria-pressed="!hidden.has(l.kind)"
          :style="{ '--c': l.color }"
          @click="toggleKind(l.kind)"
        >
          <i></i>{{ l.label }}<b>{{ counts.get(l.kind) }}</b>
        </button>
      </div>

      <div
        ref="stage"
        class="stage"
        :class="{ focusing: lit }"
        @wheel="onWheel"
        @pointerdown="onDown"
        @pointermove="onMove"
        @pointerup="onUp"
        @pointercancel="onUp"
        @click="onStageClick"
      >
        <svg v-if="layout.nodes.length" class="svg" :class="{ smooth }">
          <g class="world" :style="{ transform: `translate(${view.x}px, ${view.y}px) scale(${view.k})` }">
            <path
              v-for="e in edges"
              :key="e.key"
              class="edge"
              :class="{ on: e.on, flow: e.flow }"
              :d="e.d"
              :style="{ '--c': e.color }"
            />
            <text v-for="l in layout.lanes" :key="l.kind" class="lane" :x="l.x" :y="l.y">{{ l.label }}</text>
            <g
              v-for="n in layout.nodes"
              :key="n.id"
              class="node"
              :class="{ lit: lit?.has(n.id), sel: n.id === selectedId }"
              :transform="`translate(${n.x},${n.y})`"
              :style="{ '--c': laneOf(n.kind).color }"
              role="button"
              tabindex="0"
              :aria-label="`${n.label}, ${n.sub}, ${healthLabel(n.health)}`"
              @click.stop="pick(n.id)"
              @keydown.enter.prevent="moved = 0; pick(n.id)"
              @pointerenter="(e: PointerEvent) => e.pointerType === 'mouse' && (hoverId = n.id)"
              @pointerleave="hoverId = null"
            >
              <title>{{ n.label }}</title>
              <rect class="box" :width="NODE_W" :height="NODE_H" rx="12" />
              <rect class="chip" x="7" y="8" width="30" height="30" rx="8" />
              <path class="icon" :d="laneOf(n.kind).icon" transform="translate(13,14) scale(0.75)" />
              <text class="name" x="45" y="20">{{ short(n.label, 16) }}</text>
              <text class="sub" x="45" y="35">{{ short(n.sub, 19) }}</text>
              <circle v-if="n.health" class="led" :cx="NODE_W - 11" cy="11" r="3.5" :fill="healthColor(n.health)" />
            </g>
          </g>
        </svg>

        <div v-else class="empty">
          <template v-if="loading">Mapping your services…</template>
          <template v-else>
            <strong>No topology discovered yet</strong>
            Links are drawn only from what the agent actually finds.
          </template>
        </div>

        <div v-if="selected" class="veil" @click.stop="selectedId = null" @pointerdown.stop></div>
        <aside v-if="selected" class="panel" @click.stop @pointerdown.stop @wheel.stop>
          <div class="p-head">
            <div class="p-name">{{ selected.label }}</div>
            <button type="button" aria-label="Close details" @click="selectedId = null">
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
            </button>
          </div>
          <div class="p-meta">
            <span class="p-led" :style="{ background: healthColor(selected.health) }"></span>
            {{ healthLabel(selected.health) }} · {{ selected.sub }}
          </div>
          <div class="p-k">{{ connections.length }} {{ connections.length === 1 ? "connection" : "connections" }}</div>
          <ul>
            <li v-for="c in connections" :key="c.node.id">
              <button type="button" @click="goTo(c.node.id)">
                <i :style="{ background: laneOf(c.node.kind).color }"></i>
                <span>{{ c.node.label }}</span>
                <em>{{ c.why }}</em>
              </button>
            </li>
          </ul>
        </aside>
      </div>
    </section>
  </Teleport>
</template>

<style scoped>
.topo {
  border: 1px solid var(--pulse-border);
  border-radius: 16px;
  background: var(--pulse-surface);
  overflow: hidden;
  color: var(--pulse-text);
}
.topo.full {
  position: fixed;
  inset: 0;
  z-index: 90;
  border: 0;
  border-radius: 0;
  background: var(--pulse-bg);
  display: flex;
  flex-direction: column;
  padding: env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left);
}
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 14px 16px 10px;
}
.title h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}
.title span {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.tools {
  display: flex;
  align-items: center;
  gap: 8px;
}
.search {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  padding: 0 11px;
  border-radius: 10px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-solid-2);
  color: var(--pulse-text-muted);
}
.search:focus-within {
  border-color: var(--pulse-accent);
}
.search input {
  width: 140px;
  min-width: 0;
  background: transparent;
  border: 0;
  outline: 0;
  color: var(--pulse-text);
  font-size: 13px;
}
.hits {
  font-size: 11px;
  color: var(--pulse-accent);
}
.btns {
  display: flex;
  border: 1px solid var(--pulse-border);
  border-radius: 10px;
  overflow: hidden;
  background: var(--pulse-solid-2);
}
.btns button {
  width: 36px;
  height: 34px;
  display: grid;
  place-items: center;
  border: 0;
  background: transparent;
  color: var(--pulse-text-muted);
  cursor: pointer;
}
.btns button + button {
  border-left: 1px solid var(--pulse-border);
}
.btns button:hover {
  color: var(--pulse-text);
  background: var(--pulse-surface-2);
}
.btns button:focus-visible {
  outline-offset: -2px;
}
.head svg {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.full-btn {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  padding: 0 14px;
  border-radius: 10px;
  border: 0;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
  white-space: nowrap;
}
.kinds {
  display: flex;
  gap: 6px;
  padding: 0 16px 12px;
  overflow-x: auto;
  scrollbar-width: none;
}
.kinds::-webkit-scrollbar {
  display: none;
}
.kind {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  flex-shrink: 0;
  height: 28px;
  padding: 0 10px;
  border-radius: 999px;
  border: 1px solid var(--pulse-border);
  background: transparent;
  color: var(--pulse-text);
  font-size: 12px;
  cursor: pointer;
}
.kind i {
  width: 8px;
  height: 8px;
  border-radius: 3px;
  background: var(--c);
}
.kind b {
  font-weight: 500;
  color: var(--pulse-text-muted);
}
.kind.off {
  color: var(--pulse-text-muted);
  text-decoration: line-through;
}
.kind.off i {
  background: transparent;
  box-shadow: inset 0 0 0 1.5px var(--pulse-text-muted);
}
.stage {
  position: relative;
  height: clamp(320px, 52vh, 560px);
  border-top: 1px solid var(--pulse-border);
  background:
    radial-gradient(circle at 1px 1px, var(--pulse-border) 1px, transparent 0) 0 0 / 22px 22px,
    var(--pulse-bg);
  overflow: hidden;
  cursor: grab;
  user-select: none;
  /* Inline, a vertical swipe still scrolls the page. */
  touch-action: pan-y;
}
.stage:active {
  cursor: grabbing;
}
.full .stage {
  flex: 1;
  height: auto;
  min-height: 0;
  touch-action: none;
}
.svg {
  width: 100%;
  height: 100%;
  display: block;
}
.world {
  transform-origin: 0 0;
}
.smooth .world {
  transition: transform 0.32s cubic-bezier(0.2, 0.8, 0.2, 1);
}
.lane {
  fill: var(--pulse-text-muted);
  font-size: 12px;
  font-weight: 700;
}
.edge {
  fill: none;
  stroke: var(--pulse-text-muted);
  stroke-width: 1.3;
  opacity: 0.28;
  transition: opacity 0.15s;
}
.edge.flow {
  stroke: var(--c);
  opacity: 0.55;
  stroke-dasharray: 5 6;
  animation: flow 1.4s linear infinite;
}
.focusing .edge {
  opacity: 0.07;
}
.focusing .edge.on {
  stroke: var(--c);
  stroke-width: 2.2;
  opacity: 1;
}
@keyframes flow {
  to {
    stroke-dashoffset: -22;
  }
}
.node {
  cursor: pointer;
  transition: opacity 0.15s;
  outline: none;
}
.box {
  fill: var(--pulse-solid);
  stroke: color-mix(in srgb, var(--c) 34%, var(--pulse-border));
  stroke-width: 1.2;
}
.node:hover .box,
.node:focus-visible .box,
.node.sel .box {
  stroke: var(--c);
  stroke-width: 2;
}
.chip {
  fill: var(--c);
  opacity: 0.16;
}
.icon {
  fill: none;
  stroke: var(--c);
  stroke-width: 2.2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.name {
  fill: var(--pulse-text);
  font-size: 12px;
  font-weight: 700;
}
.sub {
  fill: var(--pulse-text-muted);
  font-size: 10px;
}
.focusing .node {
  opacity: 0.2;
}
.focusing .node.lit {
  opacity: 1;
}
.empty {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  padding: 24px;
  text-align: center;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.empty strong {
  color: var(--pulse-text);
}
.veil {
  display: none;
}
.panel {
  position: absolute;
  top: 12px;
  right: 12px;
  width: min(290px, calc(100% - 24px));
  max-height: calc(100% - 24px);
  overflow-y: auto;
  padding: 14px;
  border-radius: 14px;
  background: var(--pulse-solid);
  border: 1px solid var(--pulse-border);
  box-shadow: var(--pulse-shadow);
  cursor: default;
  user-select: text;
  touch-action: pan-y;
}
.p-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
}
.p-head svg {
  width: 16px;
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
  stroke-linecap: round;
}
.p-head button {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  width: 28px;
  height: 28px;
  margin: -4px -4px 0 0;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--pulse-text-muted);
  cursor: pointer;
}
.p-name {
  font-size: 14px;
  font-weight: 700;
  word-break: break-all;
}
.p-meta {
  display: flex;
  align-items: center;
  gap: 7px;
  margin: 6px 0 14px;
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.p-led {
  width: 8px;
  height: 8px;
  border-radius: 50%;
}
.p-k {
  font-size: 12px;
  color: var(--pulse-text-muted);
  margin-bottom: 6px;
}
.panel ul {
  list-style: none;
  margin: 0;
  padding: 0;
}
.panel li button {
  display: grid;
  grid-template-columns: 8px 1fr;
  gap: 1px 9px;
  width: 100%;
  padding: 7px 8px;
  border: 0;
  border-radius: 9px;
  background: transparent;
  color: var(--pulse-text);
  font-size: 12.5px;
  text-align: left;
  cursor: pointer;
}
.panel li button:hover {
  background: var(--pulse-surface-2);
}
.panel li i {
  width: 8px;
  height: 8px;
  margin-top: 5px;
  border-radius: 3px;
}
.panel li span {
  word-break: break-all;
}
.panel li em {
  grid-column: 2;
  font-style: normal;
  font-size: 11px;
  color: var(--pulse-text-muted);
}
@media (max-width: 720px) {
  .head {
    padding: 12px 12px 10px;
  }
  .tools {
    width: 100%;
    flex-wrap: wrap;
    justify-content: space-between;
  }
  .search {
    flex: 1 0 100%;
    box-sizing: border-box;
  }
  .search input {
    width: 100%;
    font-size: 16px; /* anything smaller makes iOS zoom the page on focus */
  }
  .kinds {
    padding: 0 12px 10px;
  }
  .full-btn {
    padding: 0 12px;
  }
  /* A sheet along the bottom of the screen; a tap above it closes it. */
  .veil {
    display: block;
    position: fixed;
    inset: 0;
    z-index: 40;
    background: linear-gradient(transparent 20%, rgba(3, 4, 6, 0.7));
    cursor: default;
    touch-action: none;
  }
  .panel {
    position: fixed;
    z-index: 41;
    inset: auto 0 0;
    width: auto;
    max-height: 54vh;
    max-height: 54dvh;
    padding: 0 14px calc(14px + env(safe-area-inset-bottom));
    border-width: 1px 0 0;
    border-radius: 24px 24px 0 0;
    overscroll-behavior: contain;
    animation: rise 0.28s cubic-bezier(0.22, 1, 0.36, 1);
  }
  .p-head {
    position: sticky;
    top: 0;
    align-items: center;
    margin: 0 -14px;
    padding: 14px 14px 6px 20px;
    background: var(--pulse-solid);
  }
  .p-head button {
    width: 42px;
    height: 42px;
    margin: 0;
    border-radius: 50%;
    background: var(--pulse-surface-2);
    color: var(--pulse-text);
  }
  .p-name {
    font-family: var(--pulse-font-display);
    font-size: 21px;
    line-height: 1.2;
    letter-spacing: -0.02em;
  }
  .p-meta,
  .p-k {
    margin-left: 6px;
    font-size: 13.5px;
  }
  .panel li button {
    grid-template-columns: 10px minmax(0, 1fr) auto;
    align-items: center;
    gap: 14px;
    min-height: 50px;
    padding: 8px 10px 8px 6px;
    border-radius: 14px;
    font-size: 15px;
  }
  .panel li i {
    width: 10px;
    height: 10px;
    margin: 0;
  }
  .panel li em {
    grid-column: 3;
    font-size: 12.5px;
  }
}
@keyframes rise {
  from {
    transform: translateY(100%);
  }
}
@media (prefers-reduced-motion: reduce) {
  .edge.flow {
    animation: none;
  }
  .smooth .world {
    transition: none;
  }
  .panel {
    animation: none;
  }
}
</style>
