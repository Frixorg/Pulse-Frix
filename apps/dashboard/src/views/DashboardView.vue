<script setup lang="ts">
import { ref, watch, computed, onMounted, onBeforeUnmount } from "vue";
import { storeToRefs } from "pinia";
import { useServersStore } from "@/stores/servers";
import { api } from "@/api/client";
import type { ServerSummary, EventItem, MetricSeries, Topology, Resource } from "@/api/types";
import PageHeader from "@/components/PageHeader.vue";
import StatCard from "@/components/cards/StatCard.vue";
import CountCard from "@/components/cards/CountCard.vue";
import MetricChart from "@/components/charts/MetricChart.vue";
import HealthBadge from "@/components/status/HealthBadge.vue";
import TopologyGraph from "@/components/topology/TopologyGraph.vue";
import EmptyState from "@/components/EmptyState.vue";
import OnboardingConnect from "@/components/OnboardingConnect.vue";
import { bytes, uptime, tone, timeAgo } from "@/lib/format";
import { healthTone } from "@/lib/resources";

// The dashboard keeps itself current: there is no refresh button because there
// is nothing to press. A background poll pulls the newest report the agent has
// sent and swaps the numbers in place — no spinners, no flicker.
const POLL_MS = 10_000;

const servers = useServersStore();
const { selected } = storeToRefs(servers);

const summary = ref<ServerSummary | null>(null);
const events = ref<EventItem[]>([]);
const cpu = ref<MetricSeries[]>([]);
const mem = ref<MetricSeries[]>([]);
// Only the very first load shows a placeholder; every later poll is silent.
const firstLoad = ref(true);
const error = ref("");

const c = computed(() => summary.value?.counts);
const healthWord = computed(() => {
  const h = summary.value?.health;
  return h ? h[0] + h.slice(1).toLowerCase() : "Checking…";
});

// Stays until they close it, so the first server's arrival can be seen.
const connecting = ref(false);
watch(() => servers.loaded && !servers.list.length, (none) => none && (connecting.value = true), { immediate: true });

let inFlight = false;
let timer: number | undefined;

async function load() {
  if (!selected.value || inFlight) return;
  inFlight = true;
  const id = selected.value.id;
  try {
    const [s, ev, m] = await Promise.all([
      api.summary(id),
      api.events(8),
      api.metrics(id, "cpu,memory", "1h").catch(() => ({ series: [] as MetricSeries[] })),
    ]);
    summary.value = s;
    events.value = ev.data;
    cpu.value = m.series.filter((x) => x.name === "cpu");
    mem.value = m.series.filter((x) => x.name === "memory");
    error.value = "";
  } catch (e) {
    // A failed poll keeps the last good numbers on screen rather than blanking
    // the page; the message says the view may be behind.
    error.value = e instanceof Error ? e.message : "could not reach the API";
  } finally {
    firstLoad.value = false;
    inFlight = false;
  }
}

// The map only changes when something is deployed or removed, so it refreshes
// far less often than the numbers.
const TOPOLOGY_MS = 60_000;
const topology = ref<Topology | null>(null);
const services = ref<Resource[]>([]);
const topologyLoading = ref(true);
let topologyAt = 0;

async function loadTopology() {
  const id = selected.value?.id;
  if (!id) return;
  topologyAt = Date.now();
  try {
    const [t, s] = await Promise.all([api.topology(id), api.services(id)]);
    if (id !== selected.value?.id) return; // switched servers meanwhile
    topology.value = t;
    services.value = s.data ?? [];
  } catch {
    /* keep the last map; the next refresh tries again */
  } finally {
    if (id === selected.value?.id) topologyLoading.value = false;
  }
}

// A VPS that just enrolled (or went away) should appear without a reload.
async function tick() {
  await servers.load().catch(() => undefined);
  if (Date.now() - topologyAt > TOPOLOGY_MS) loadTopology();
  await load();
}

// Polling a hidden tab is pure waste; catch up the moment it comes back.
function onVisibility() {
  if (document.visibilityState === "visible") tick();
}

onMounted(() => {
  load();
  loadTopology();
  timer = window.setInterval(() => {
    if (document.visibilityState === "visible") tick();
  }, POLL_MS);
  document.addEventListener("visibilitychange", onVisibility);
});

onBeforeUnmount(() => {
  if (timer) window.clearInterval(timer);
  document.removeEventListener("visibilitychange", onVisibility);
});

// The store replaces its server objects on every poll; only a different server
// is a reason to start over.
watch(() => selected.value?.id, () => {
  firstLoad.value = true;
  topology.value = null;
  services.value = [];
  topologyLoading.value = true;
  load();
  loadTopology();
});
</script>

<template>
  <div>
    <!-- Only an account that really has no servers is told to install one. -->
    <OnboardingConnect v-if="connecting" @done="connecting = false" />
    <EmptyState v-else-if="!selected && servers.error" title="Could not load your servers" message="They are still connected to your account. Pulse keeps trying.">
      <button type="button" class="btn btn-glass" :disabled="servers.loading" @click="servers.load()">Try again</button>
    </EmptyState>
    <EmptyState v-else-if="!selected" title="Loading your servers…" />

    <template v-else>
      <PageHeader title="Dashboard">
        <template #actions>
          <span v-if="error" class="head-err">{{ error }} — showing the last values received.</span>
        </template>
      </PageHeader>
      <div class="vitals">
        <div class="card health" :style="{ '--tone': healthTone(summary?.health) }">
          <i class="pulse-dot"></i>
          <div>
            <strong>{{ healthWord }}</strong>
            <span v-if="summary">Up {{ uptime(summary.uptime_sec) }}</span>
          </div>
        </div>
        <StatCard label="CPU" :value="(summary?.cpu_percent ?? 0).toFixed(0)" suffix="%"
          :percent="summary?.cpu_percent ?? 0" :tone="tone(summary?.cpu_percent ?? 0)"
          :note="summary?.cpu_cores ? `${summary.cpu_cores} ${summary.cpu_cores === 1 ? 'core' : 'cores'}` : undefined" />
        <StatCard label="RAM" :value="summary?.mem_used_pct ?? 0" suffix="%"
          :percent="summary?.mem_used_pct ?? 0" :tone="tone(summary?.mem_used_pct ?? 0)"
          :note="summary?.mem_total_bytes ? `of ${bytes(summary.mem_total_bytes)}` : undefined" />
        <StatCard label="Disk" :value="summary?.disk_used_pct ?? 0" suffix="%"
          :percent="summary?.disk_used_pct ?? 0" :tone="tone(summary?.disk_used_pct ?? 0)"
          :note="summary?.disk_total_bytes ? `of ${bytes(summary.disk_total_bytes)}` : undefined" />
        <dl class="card net">
          <div>
            <dt><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M6 13l6 6 6-6" /></svg>Received</dt>
            <dd>{{ bytes(summary?.net_rx_bytes ?? 0) }}</dd>
          </div>
          <div>
            <dt><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 19V5M6 11l6-6 6 6" /></svg>Sent</dt>
            <dd>{{ bytes(summary?.net_tx_bytes ?? 0) }}</dd>
          </div>
        </dl>
      </div>

      <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 mb-3">
        <CountCard label="Services" to="stack" icon="M12 3l9 5-9 5-9-5zM3 12.5l9 5 9-5M3 17l9 5 9-5" :value="c?.services_healthy ?? 0" word="healthy" calm="None down"
          :issues="[{ n: c?.services_down ?? 0, label: 'down', tone: 'down' }, { n: c?.services_degraded ?? 0, label: 'degraded', tone: 'degraded' }]" />
        <CountCard label="Containers" to="stack" icon="M3 7h18v10H3zM7 7v10M12 7v10M17 7v10" :value="c?.containers_running ?? 0" word="running" calm="None unhealthy"
          :issues="[{ n: c?.containers_unhealthy ?? 0, label: 'unhealthy', tone: 'down' }]" />
        <CountCard label="Domains" to="domains" icon="M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM3 12h18M12 3c3.5 3 3.5 15 0 18M12 3c-3.5 3-3.5 15 0 18" :value="c?.domains_online ?? 0" word="online" calm="No SSL expiring"
          :issues="[{ n: c?.domains_ssl_expiring ?? 0, label: 'SSL expiring', tone: 'degraded' }]" />
        <CountCard label="Alerts" to="alerts" icon="M6 9.5a6 6 0 0 1 12 0c0 6 2.5 7 2.5 7h-17S6 15.5 6 9.5M10 20h4" :value="(c?.alerts_critical ?? 0) + (c?.alerts_warning ?? 0)" word="firing" calm="All quiet"
          :issues="[{ n: c?.alerts_critical ?? 0, label: 'critical', tone: 'down' }, { n: c?.alerts_warning ?? 0, label: 'warning', tone: 'degraded' }]" />
      </div>

      <div class="grid grid-cols-1 lg:grid-cols-2 gap-3 mb-3">
        <MetricChart title="CPU (1h)" :series="cpu" unit="%" :loading="firstLoad" loading-label="1h" />
        <MetricChart title="Memory (1h)" :series="mem" unit="%" :loading="firstLoad" loading-label="1h" />
      </div>

      <div class="mb-3"><TopologyGraph :topology="topology" :resources="services" :loading="topologyLoading" /></div>

      <div class="card">
        <div class="card-title">Recent events</div>
        <div v-if="events.length === 0" class="text-sm text-muted py-4">No recent events.</div>
        <table v-else class="table">
          <tbody>
            <tr v-for="e in events" :key="e.id">
              <td class="w-24 text-muted">{{ timeAgo(e.ts) }}</td>
              <td class="w-24">
                <HealthBadge :status="e.severity === 'CRITICAL' ? 'DOWN' : e.severity === 'WARNING' ? 'DEGRADED' : 'HEALTHY'" />
              </td>
              <td class="text-muted">{{ e.source }}</td>
              <td>{{ e.event }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>

<style scoped>
.head-err {
  font-size: 11.5px;
  font-family: var(--pulse-font-mono);
  color: var(--pulse-down);
}
.vitals {
  display: grid;
  grid-template-columns: 1.3fr 1fr 1fr 1fr 1.1fr;
  gap: 12px;
  margin-bottom: 12px;
}
.health {
  display: flex;
  align-items: center;
  gap: 16px;
  border-color: color-mix(in srgb, var(--tone) 32%, transparent);
  background:
    radial-gradient(130% 150% at 0 0, color-mix(in srgb, var(--tone) 22%, transparent), transparent 70%),
    var(--pulse-surface);
}
.health i {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--tone);
  box-shadow: 0 0 0 6px color-mix(in srgb, var(--tone) 20%, transparent);
}
.health strong {
  display: block;
  font-family: var(--pulse-font-display);
  font-size: 28px;
  line-height: 1.1;
  letter-spacing: -0.035em;
}
.health span {
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.net {
  display: grid;
  align-content: center;
  gap: 12px;
  margin: 0;
}
.net dt {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.net svg {
  width: 14px;
  fill: none;
  stroke: var(--pulse-accent);
  stroke-width: 2.2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.net dd {
  margin: 0;
  font-family: var(--pulse-font-display);
  font-size: 21px;
  font-weight: 700;
  letter-spacing: -0.03em;
}
@media (max-width: 1100px) {
  .vitals {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .health,
  .net {
    grid-column: 1 / -1;
  }
  .health {
    padding: 20px;
  }
  .net {
    grid-template-columns: 1fr 1fr;
  }
}
</style>
