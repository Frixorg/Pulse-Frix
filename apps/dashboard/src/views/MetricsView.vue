<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import { RouterLink } from "vue-router";
import { useServersStore } from "@/stores/servers";
import { api } from "@/api/client";
import type { MetricPoint, MetricSeries, Resource } from "@/api/types";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import RefreshButton from "@/components/RefreshButton.vue";
import SegControl from "@/components/SegControl.vue";
import MetricChart from "@/components/charts/MetricChart.vue";
import SparkLine from "@/components/charts/SparkLine.vue";
import BusyHours from "@/components/charts/BusyHours.vue";
import { bytes } from "@/lib/format";
import { persisted } from "@/lib/persisted";
import { isRunning, num } from "@/lib/resources";
import { stats, thin, trend } from "@/lib/series";

// Six signals as tiles, the chosen one in detail, then the questions a chart
// does not answer by itself: who, when, and for how much longer.
const { selected } = storeToRefs(useServersStore());

const SIGNAL_IDS = ["cpu", "memory", "disk", "network", "io", "load"] as const;
type SignalId = (typeof SIGNAL_IDS)[number];
interface Signal {
  label: string;
  what: string;
  unit?: string;
  metrics: string[]; // the tile shows their sum
  chart?: string[]; // when the chart shows other series than the tile
  names?: string[];
  stacked?: boolean;
  high?: number;
}
const SIGNALS: Record<SignalId, Signal> = {
  cpu: { label: "CPU", what: "What the processor spends its time on", unit: "%", metrics: ["cpu"], chart: ["cpu_user", "cpu_system", "cpu_iowait"], names: ["Programs", "System", "Waiting for disk"], stacked: true, high: 85 },
  memory: { label: "Memory", what: "Swap is disk used as spare memory. If it keeps growing, memory is short", unit: "%", metrics: ["memory"], chart: ["memory", "swap"], names: ["Memory", "Swap"], high: 90 },
  disk: { label: "Disk", what: "How full the disk is", unit: "%", metrics: ["disk"], high: 85 },
  network: { label: "Network", what: "Traffic in and out", unit: "B/s", metrics: ["net_in", "net_out"], names: ["In", "Out"] },
  io: { label: "Disk activity", what: "How much is read from and written to disk", unit: "B/s", metrics: ["disk_read", "disk_write"], names: ["Read", "Write"] },
  load: { label: "Load", what: "Programs that want the processor at once. More than one per core means waiting", metrics: ["load"], chart: ["load", "load5", "load15"], names: ["1 min", "5 min", "15 min"] },
};
const ALL = [...new Set(Object.values(SIGNALS).flatMap((s) => [...s.metrics, ...(s.chart ?? [])]))].join(",");

const RANGES = ["1h", "6h", "24h", "7d", "30d"] as const;
type Range = (typeof RANGES)[number];
const HOUR = 3600e3;
const RANGE_MS: Record<Range, number> = { "1h": HOUR, "6h": 6 * HOUR, "24h": 24 * HOUR, "7d": 168 * HOUR, "30d": 720 * HOUR };
const range = persisted<Range>("pulse-metric-range", RANGES);
const focus = persisted<SignalId>("pulse-metric-focus", SIGNAL_IDS);

const series = ref<Record<string, MetricSeries>>({});
const week = ref<Record<string, MetricPoint[]>>({});
const resources = ref<Resource[]>([]);
const now = ref(Date.now());
const loading = ref(false);
const loaded = ref(false);
const updatedAt = ref<number | null>(null);
const error = ref("");
let inflight: AbortController | null = null;
let slowAt = 0;

// A newer load replaces the older one. The silent poll never starts during a
// load, and never shows a loading state.
async function load(silent = false) {
  const id = selected.value?.id;
  if (!id || (silent && inflight)) return;
  inflight?.abort();
  const ctrl = new AbortController();
  inflight = ctrl;
  if (!silent) {
    loading.value = true;
    error.value = "";
  }
  if (!silent || Date.now() - slowAt > 5 * 60_000) loadSlow(id);
  try {
    const got = await api.metrics(id, ALL, range.value, ctrl.signal);
    if (ctrl.signal.aborted) return;
    now.value = Date.now();
    series.value = Object.fromEntries((got.series ?? []).map((s) => [s.name, s]));
    updatedAt.value = Date.now();
    loaded.value = true;
  } catch (e) {
    if (!ctrl.signal.aborted && !silent) error.value = e instanceof Error ? e.message : "Could not load the metrics.";
  } finally {
    if (inflight === ctrl) {
      inflight = null;
      loading.value = false;
    }
  }
}
/** The week and the container list change slowly, so they load less often. */
async function loadSlow(id: string) {
  slowAt = Date.now();
  const [w, d] = await Promise.allSettled([api.metrics(id, "cpu,disk", "7d"), api.discovery(id)]);
  if (id !== selected.value?.id) return;
  if (w.status === "fulfilled") week.value = Object.fromEntries((w.value.series ?? []).map((s) => [s.name, s.points]));
  if (d.status === "fulfilled") resources.value = d.value.resources ?? [];
}
let timer: number | undefined;
onMounted(() => {
  load();
  timer = window.setInterval(() => document.visibilityState === "visible" && load(true), 15_000);
});
onBeforeUnmount(() => {
  clearInterval(timer);
  inflight?.abort();
});
watch(range, () => load());
watch(
  () => selected.value?.id,
  () => {
    series.value = {};
    week.value = {};
    resources.value = [];
    loaded.value = false;
    updatedAt.value = null;
    load();
  },
);

const cores = computed(() => resources.value.map((r) => num(r, "cpu_cores")).find((n) => n));
function value(id: SignalId, v?: number) {
  if (v === undefined) return "–";
  const unit = SIGNALS[id].unit;
  if (unit === "B/s") return `${bytes(v)}/s`;
  if (unit === "%") return `${v < 10 ? v.toFixed(1) : Math.round(v)}%`;
  return v.toFixed(2);
}
/** Adds series that were sampled at the same moments, such as in and out. */
function joined(id: SignalId): MetricPoint[] {
  const lists = SIGNALS[id].metrics.map((m) => series.value[m]?.points ?? []);
  if (lists.length === 1) return lists[0];
  const sums = new Map<number, number>();
  for (const l of lists) for (const p of l) sums.set(p.t, (sums.get(p.t) ?? 0) + p.v);
  return [...sums].map(([t, v]) => ({ t, v })).sort((a, b) => a.t - b.t);
}
const limit = (id: SignalId) => (id === "load" ? cores.value : SIGNALS[id].high);
const tiles = computed(() =>
  SIGNAL_IDS.map((id) => {
    const points = joined(id);
    const s = stats(points);
    const top = limit(id);
    return { id, ...SIGNALS[id], points, s, high: !!s && !!top && s.now >= top, line: thin(points, 48), max: SIGNALS[id].unit === "%" ? 100 : undefined };
  }),
);
const current = computed(() => tiles.value.find((t) => t.id === focus.value) ?? tiles.value[0]);
const chart = computed(() => {
  const c = current.value;
  const wanted = (c.chart ?? c.metrics).map((m, i) => ({ s: series.value[m], name: c.names?.[i] ?? c.label })).filter((x) => x.s?.points.length);
  return { series: wanted.map((x) => x.s), names: wanted.map((x) => x.name) };
});
const strained = computed(() => tiles.value.filter((t) => t.high));
const verdict = computed(() => {
  if (!strained.value.length) return "Nothing is under pressure right now.";
  const names = strained.value.map((t) => t.label);
  return `${names.join(" and ")} ${names.length > 1 ? "are" : "is"} high right now.`;
});
const when = (ms: number) => new Date(ms).toLocaleString(undefined, { ...(RANGE_MS[range.value] > 24 * HOUR ? { month: "short", day: "numeric" } : {}), hour: "2-digit", minute: "2-digit" });

// Who is using it
const by = ref<"cpu" | "memory">("cpu");
const users = computed(() => {
  const key = by.value === "cpu" ? "cpu_percent" : "memory_bytes";
  const rows = resources.value
    .filter((r) => r.type === "docker_container" && isRunning(r))
    .map((r) => ({ id: r.id, name: r.name, v: num(r, key) ?? 0 }))
    .sort((a, b) => b.v - a.v)
    .slice(0, 6);
  return rows.map((r) => ({ ...r, width: rows[0].v ? (r.v / rows[0].v) * 100 : 0, text: by.value === "cpu" ? `${r.v.toFixed(1)}%` : bytes(r.v) }));
});

// How long the disk lasts
const disk = computed(() => {
  const points = week.value.disk ?? [];
  const t = trend(points);
  if (!t || t.span < 2) return { title: "Not enough history", text: "Two days of history are needed to see where the disk is heading.", line: thin(points, 48) };
  const line = thin(points, 48);
  if (t.daysLeft === null) return { title: "Not filling up", text: t.perDay <= -0.05 ? "The disk has been getting emptier this week." : "Disk use has been steady this week.", line };
  const rate = `It grows about ${t.perDay.toFixed(1)}% a day.`;
  if (t.daysLeft > 365) return { title: "Over a year left", text: rate, line };
  const date = new Date(now.value + t.daysLeft * 86400e3).toLocaleDateString(undefined, { day: "numeric", month: "long" });
  const n = Math.max(1, Math.round(t.daysLeft));
  return { title: `About ${n} ${n === 1 ? "day" : "days"} left`, text: `${rate} At this pace it is full around ${date}.`, line, soon: n <= 14 };
});
</script>

<template>
  <div>
    <PageHeader title="Metrics" subtitle="How hard this server is working, and what is behind it.">
      <template #actions><RefreshButton :loading="loading" :updated-at="updatedAt" :disabled="!selected" @refresh="load()" /></template>
    </PageHeader>
    <EmptyState v-if="!selected" title="No server selected" />
    <template v-else>
      <div class="top">
        <p class="verdict" :class="{ bad: strained.length }"><i v-if="loaded"></i>{{ loaded ? verdict : error || "Reading the numbers…" }}</p>
        <SegControl v-model="range" label="Time range" :options="RANGES.map((r) => ({ value: r, label: r }))" />
      </div>
      <p v-if="error && loaded" class="err" role="alert">{{ error }}</p>

      <div class="tiles" role="group" aria-label="Choose what to look at">
        <button v-for="t in tiles" :key="t.id" type="button" :class="{ on: focus === t.id, bad: t.high }" :aria-pressed="focus === t.id" @click="focus = t.id">
          <span class="t-l">{{ t.label }}<em v-if="t.high">High</em></span>
          <b>{{ value(t.id, t.s?.now) }}</b>
          <SparkLine :values="t.line" :max="t.max" />
        </button>
      </div>

      <section class="focus">
        <header>
          <div>
            <h2>{{ current.label }}</h2>
            <p>{{ current.what }}{{ current.id === "load" && cores ? `. This server has ${cores}.` : "." }}</p>
          </div>
          <dl v-if="current.s">
            <div><dt>Average</dt><dd>{{ value(current.id, current.s.avg) }}</dd></div>
            <div><dt>Lowest</dt><dd>{{ value(current.id, current.s.low) }}</dd></div>
            <div><dt>Highest, {{ when(current.s.peakAt) }}</dt><dd>{{ value(current.id, current.s.peak) }}</dd></div>
          </dl>
        </header>
        <MetricChart
          :key="current.id"
          bare
          :title="current.label"
          :series="chart.series"
          :names="chart.names"
          :unit="current.unit"
          :stacked="current.stacked"
          type="area"
          :min="now - RANGE_MS[range]"
          :max="now"
          :loading="loading"
          :loading-label="range"
        />
      </section>

      <div class="pair">
        <section v-if="users.length">
          <div class="head">
            <h2>Who is using it</h2>
            <SegControl v-model="by" label="Sort by" :options="[{ value: 'cpu', label: 'CPU' }, { value: 'memory', label: 'Memory' }]" />
          </div>
          <ol>
            <li v-for="u in users" :key="u.id">
              <span class="n">{{ u.name }}</span><strong>{{ u.text }}</strong>
              <span class="meter"><i :style="{ width: `${u.width}%` }"></i></span>
            </li>
          </ol>
          <p class="note"><template v-if="by === 'cpu'">100% is one full core. </template><RouterLink :to="{ name: 'stack' }">See all containers</RouterLink></p>
        </section>
        <section>
          <h2>Disk outlook</h2>
          <p class="big" :class="{ soon: disk.soon }">{{ disk.title }}</p>
          <p class="note">{{ disk.text }}</p>
          <SparkLine v-if="disk.line.length > 1" class="outlook" :values="disk.line" :max="100" />
          <p class="note">Last 7 days. <RouterLink :to="{ name: 'storage' }">See what fills it</RouterLink></p>
        </section>
      </div>

      <section>
        <h2>Busy hours</h2>
        <BusyHours :points="week.cpu ?? []" :now="now" />
      </section>
    </template>
  </div>
</template>

<style scoped>
.top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px 24px;
  margin-bottom: 18px;
}
.verdict {
  display: flex;
  align-items: center;
  gap: 11px;
  margin: 0;
  font-family: var(--pulse-font-display);
  font-size: clamp(19px, 2.4vw, 25px);
  font-weight: 700;
  letter-spacing: -0.01em;
}
.verdict i {
  width: 11px;
  height: 11px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--pulse-healthy);
}
.verdict.bad i {
  background: var(--pulse-degraded);
}
.err {
  margin: 0 0 14px;
  font-size: 13px;
  color: var(--pulse-down);
}
.tiles {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 14px;
}
.tiles button {
  display: block;
  min-width: 0;
  padding: 14px 0 0;
  overflow: hidden;
  border: 1px solid var(--pulse-border);
  border-radius: 14px;
  background: var(--pulse-solid);
  color: var(--pulse-text);
  text-align: left;
  cursor: pointer;
  transition: border-color 0.2s;
}
.tiles button:hover {
  border-color: var(--pulse-text-muted);
}
.tiles .on {
  border-color: var(--pulse-accent);
  box-shadow: inset 0 0 0 1px var(--pulse-accent);
}
.t-l {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  padding: 0 14px;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.t-l em {
  font-style: normal;
  font-weight: 700;
  color: var(--pulse-degraded);
}
.tiles b {
  display: block;
  padding: 2px 14px 10px;
  overflow: hidden;
  font-family: var(--pulse-font-display);
  font-size: 24px;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.tiles svg {
  color: var(--pulse-text-muted);
}
.tiles .on svg {
  color: var(--pulse-accent);
}
.tiles .bad svg {
  color: var(--pulse-degraded);
}
section {
  min-width: 0;
  margin-bottom: 14px;
  padding: 20px 22px;
  border: 1px solid var(--pulse-border);
  border-radius: 16px;
  background: var(--pulse-solid);
}
h2 {
  margin: 0 0 6px;
  font-size: 17px;
  font-weight: 700;
}
.focus header {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 14px 32px;
  margin-bottom: 14px;
}
.focus header p,
.note {
  margin: 0;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.note a {
  color: var(--pulse-accent);
}
dl {
  display: flex;
  flex-wrap: wrap;
  gap: 10px 28px;
  margin: 0;
}
dt {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
dd {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}
.pair {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 360px), 1fr));
  gap: 0 14px;
}
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 14px;
}
.head h2 {
  margin: 0;
}
ol {
  display: grid;
  gap: 13px;
  margin: 0 0 16px;
  padding: 0;
  list-style: none;
}
li {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 6px 14px;
  font-size: 13.5px;
}
.n {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.meter {
  grid-column: 1 / -1;
  height: 6px;
  border-radius: 3px;
  background: color-mix(in srgb, var(--pulse-text-muted) 14%, transparent);
}
.meter i {
  display: block;
  height: 100%;
  border-radius: 3px;
  background: var(--pulse-accent);
  transition: width 0.5s cubic-bezier(0.22, 1, 0.36, 1);
}
.big {
  margin: 10px 0 4px;
  font-family: var(--pulse-font-display);
  font-size: 32px;
  font-weight: 700;
  letter-spacing: -0.02em;
}
.big.soon {
  color: var(--pulse-degraded);
}
.outlook {
  height: 96px;
  margin: 18px 0 12px;
  color: var(--pulse-accent);
}
@media (max-width: 1100px) {
  .tiles {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
@media (max-width: 640px) {
  .tiles {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .tiles b {
    font-size: 20px;
  }
  section {
    padding: 16px 14px;
  }
}
</style>
