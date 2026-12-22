<script setup lang="ts">
import { ref, watch, computed, onMounted, onBeforeUnmount } from "vue";
import { storeToRefs } from "pinia";
import { useServersStore } from "@/stores/servers";
import { api } from "@/api/client";
import type { ServerSummary, EventItem, MetricSeries, Topology, Resource } from "@/api/types";
import PageHeader from "@/components/PageHeader.vue";
import StatCard from "@/components/cards/StatCard.vue";
import MetricChart from "@/components/charts/MetricChart.vue";
import HealthBadge from "@/components/status/HealthBadge.vue";
import TopologyGraph from "@/components/topology/TopologyGraph.vue";
import EmptyState from "@/components/EmptyState.vue";
import OnboardingConnect from "@/components/OnboardingConnect.vue";
import { bytes, uptime, tone, timeAgo } from "@/lib/format";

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
      <PageHeader title="Dashboard" subtitle="Is my infrastructure healthy?">
        <template #actions>
          <span v-if="error" class="head-err">{{ error }} — showing the last values received.</span>
        </template>
      </PageHeader>
      <div class="grid grid-cols-2 md:grid-cols-3 xl:grid-cols-6 gap-3 mb-3">
        <div class="card">
          <div class="card-title">VPS Health</div>
          <HealthBadge :status="summary?.health" />
        </div>
        <StatCard label="CPU" :value="(summary?.cpu_percent ?? 0).toFixed(0)" suffix="%"
          :percent="summary?.cpu_percent ?? 0" :tone="tone(summary?.cpu_percent ?? 0)" />
        <StatCard label="RAM" :value="summary?.mem_used_pct ?? 0" suffix="%"
          :percent="summary?.mem_used_pct ?? 0" :tone="tone(summary?.mem_used_pct ?? 0)" />
        <StatCard label="Disk" :value="summary?.disk_used_pct ?? 0" suffix="%"
          :percent="summary?.disk_used_pct ?? 0" :tone="tone(summary?.disk_used_pct ?? 0)" />
        <StatCard label="Network RX" :value="bytes(summary?.net_rx_bytes ?? 0)" />
        <StatCard label="Uptime" :value="uptime(summary?.uptime_sec ?? 0)" />
      </div>

      <div class="grid grid-cols-1 md:grid-cols-4 gap-3 mb-3">
        <div class="card">
          <div class="card-title">Services</div>
          <div class="text-sm space-y-0.5">
            <div><span class="text-healthy font-medium">{{ c?.services_healthy ?? 0 }}</span> healthy</div>
            <div><span class="text-degraded font-medium">{{ c?.services_degraded ?? 0 }}</span> degraded</div>
            <div><span class="text-down font-medium">{{ c?.services_down ?? 0 }}</span> down</div>
          </div>
        </div>
        <div class="card">
          <div class="card-title">Containers</div>
          <div class="text-sm space-y-0.5">
            <div><span class="text-healthy font-medium">{{ c?.containers_running ?? 0 }}</span> running</div>
            <div><span class="text-down font-medium">{{ c?.containers_unhealthy ?? 0 }}</span> unhealthy</div>
          </div>
        </div>
        <div class="card">
          <div class="card-title">Domains</div>
          <div class="text-sm space-y-0.5">
            <div><span class="text-healthy font-medium">{{ c?.domains_online ?? 0 }}</span> online</div>
            <div><span class="text-degraded font-medium">{{ c?.domains_ssl_expiring ?? 0 }}</span> SSL expiring</div>
          </div>
        </div>
        <div class="card">
          <div class="card-title">Alerts</div>
          <div class="text-sm space-y-0.5">
            <div><span class="text-down font-medium">{{ c?.alerts_critical ?? 0 }}</span> critical</div>
            <div><span class="text-degraded font-medium">{{ c?.alerts_warning ?? 0 }}</span> warning</div>
          </div>
        </div>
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
</style>
