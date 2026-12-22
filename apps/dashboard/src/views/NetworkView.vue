<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import { RouterLink } from "vue-router";
import { useServersStore } from "@/stores/servers";
import { api } from "@/api/client";
import type { MetricSeries, Resource } from "@/api/types";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import MetricChart from "@/components/charts/MetricChart.vue";
import RefreshButton from "@/components/RefreshButton.vue";
import SegControl from "@/components/SegControl.vue";
import SideDrawer from "@/components/SideDrawer.vue";
import TrafficFlow from "@/components/network/TrafficFlow.vue";
import PortJack from "@/components/network/PortJack.vue";
import { bytes } from "@/lib/format";
import { healthTone, isRunning, num as maybe, str } from "@/lib/resources";
import { serverName } from "@/lib/servers";
import { choice } from "@/lib/prefs";
import { tintOf } from "@/lib/tint";

const { selected } = storeToRefs(useServersStore());
const all = ref<Resource[]>([]);
const series = ref<MetricSeries[]>([]);
const now = ref(Date.now());
const loading = ref(false);
const loaded = ref(false);
const updatedAt = ref<number | null>(null);
const detail = ref<Resource | null>(null);

const num = (r: Resource, k: string) => maybe(r, k) ?? 0;
type Kind = "physical" | "docker" | "tunnel" | "virtual";
const KIND: Record<Kind, { label: string; color: string }> = {
  physical: { label: "Network card", color: "var(--pulse-accent)" },
  docker: { label: "Docker bridge", color: "#5b9df5" },
  tunnel: { label: "Tunnel or other", color: "#9a86f0" },
  virtual: { label: "Container link", color: "#8b9bb0" },
};
function kindOf(name: string): Kind {
  if (/^(en|eth|wl|ww|bond|venet)/.test(name)) return "physical";
  if (/^(docker|br-)/.test(name)) return "docker";
  if (name.startsWith("veth")) return "virtual";
  return "tunnel";
}
const ORDER: Kind[] = ["physical", "docker", "tunnel", "virtual"];
const interfaces = computed(() =>
  all.value
    .filter((r) => r.type === "network_interface")
    .sort((a, b) => ORDER.indexOf(kindOf(a.name)) - ORDER.indexOf(kindOf(b.name)) || num(b, "rx_bytes") - num(a, "rx_bytes")),
);
const virtual = computed(() => interfaces.value.filter((r) => kindOf(r.name) === "virtual").length);
const scope = choice("network-scope", ["main", "all"] as const);
const shown = computed(() => (scope.value === "all" ? interfaces.value : interfaces.value.filter((r) => kindOf(r.name) !== "virtual")));
// "unknown" is what the kernel says for tunnels that are working.
const isUp = (r: Resource) => str(r, "operstate") !== "down";
const traffic = (r: Resource) => num(r, "rx_bytes") + num(r, "tx_bytes");

const cards = computed(() => interfaces.value.filter((r) => kindOf(r.name) === "physical"));
const counted = computed(() => (cards.value.length ? cards.value : interfaces.value));
const sum = (k: string) => counted.value.reduce((s, r) => s + num(r, k), 0);
const lost = computed(() => sum("rx_errors") + sum("tx_errors") + sum("rx_drops") + sum("tx_drops"));

const last = (name: string) => series.value.find((s) => s.name === name)?.points.slice(-1)[0]?.v;
const rateIn = computed(() => last("net_in"));
const rateOut = computed(() => last("net_out"));

const networks = computed(() => {
  const map = new Map<string, Resource[]>();
  for (const c of all.value.filter((r) => r.type === "docker_container"))
    for (const n of new Set(c.networks ?? [])) map.set(n, [...(map.get(n) ?? []), c]);
  return [...map]
    .map(([name, items]) => ({ name, items: items.sort((a, b) => a.name.localeCompare(b.name)) }))
    .sort((a, b) => b.items.length - a.items.length || a.name.localeCompare(b.name));
});
const facts = computed<[string, string][]>(() => {
  const r = detail.value;
  if (!r) return [];
  const n = (k: string) => num(r, k).toLocaleString();
  return [
    ["Type", KIND[kindOf(r.name)].label],
    ["State", str(r, "operstate") || "unknown"],
    ["Received", bytes(num(r, "rx_bytes"))],
    ["Sent", bytes(num(r, "tx_bytes"))],
    ["Packets in", n("rx_packets")],
    ["Packets out", n("tx_packets")],
    ["Errors in / out", `${n("rx_errors")} / ${n("tx_errors")}`],
    ["Dropped in / out", `${n("rx_drops")} / ${n("tx_drops")}`],
  ];
});

async function load() {
  const id = selected.value?.id;
  if (!id || loading.value) return;
  loading.value = true;
  const [snap, met] = await Promise.allSettled([api.discovery(id), api.metrics(id, "net_in,net_out", "1h")]);
  loading.value = false;
  if (id !== selected.value?.id) return load();
  now.value = Date.now();
  if (snap.status === "fulfilled") {
    all.value = snap.value.resources ?? [];
    updatedAt.value = Date.now();
  }
  if (met.status === "fulfilled") series.value = met.value.series ?? [];
  loaded.value = true;
}
let poll: number | undefined;
onMounted(() => {
  load();
  poll = window.setInterval(() => document.visibilityState === "visible" && load(), 30_000);
});
onBeforeUnmount(() => clearInterval(poll));
watch(
  () => selected.value?.id,
  () => {
    all.value = [];
    series.value = [];
    detail.value = null;
    loaded.value = false;
    updatedAt.value = null;
    load();
  },
);
</script>

<template>
  <div>
    <PageHeader title="Network" subtitle="Traffic in and out, and what is plugged into what.">
      <template #actions><RefreshButton :loading="loading" :updated-at="updatedAt" :disabled="!selected" @refresh="load" /></template>
    </PageHeader>
    <EmptyState v-if="loaded && !interfaces.length && !networks.length" title="No interfaces discovered" />
    <template v-else-if="loaded">
      <!-- Traffic right now -->
      <TrafficFlow :rate-in="rateIn" :rate-out="rateOut" :name="serverName(selected)" />
      <dl class="totals">
        <div><dt>Received since boot</dt><dd>{{ bytes(sum("rx_bytes")) }}</dd></div>
        <div><dt>Sent since boot</dt><dd>{{ bytes(sum("tx_bytes")) }}</dd></div>
        <div><dt>Errors and drops</dt><dd :class="{ warn: lost > 0 }">{{ lost.toLocaleString() }}</dd></div>
        <div><dt>Docker networks</dt><dd>{{ networks.length }}</dd></div>
      </dl>
      <div class="block">
        <MetricChart title="Last hour" :series="series" :names="['in', 'out']" unit="B/s" :min="now - 3600000" :max="now" :loading="loading && !series.length" loading-label="1h" />
      </div>

      <!-- Interfaces as a switch -->
      <section v-if="interfaces.length" class="block">
        <div class="head">
          <h2>Interfaces</h2>
          <SegControl v-if="virtual" v-model="scope" label="Which interfaces" :options="[{ value: 'main', label: 'Main', count: interfaces.length - virtual }, { value: 'all', label: 'All', count: interfaces.length }]" />
        </div>
        <div class="switch">
          <button v-for="r in shown" :key="r.id" type="button" class="port" :class="{ down: !isUp(r) }" @click="detail = r">
            <PortJack :color="KIND[kindOf(r.name)].color" :up="isUp(r)" :active="isUp(r) && traffic(r) > 0" />
            <span class="p-t">
              <b>{{ r.name }}</b>
              <small>{{ KIND[kindOf(r.name)].label }}{{ isUp(r) ? "" : ", down" }}</small>
              <small>↓ {{ bytes(num(r, "rx_bytes")) }} ↑ {{ bytes(num(r, "tx_bytes")) }}</small>
            </span>
          </button>
        </div>
      </section>

      <!-- Docker networks as cables with containers plugged in -->
      <section v-if="networks.length" class="block">
        <h2>Docker networks</h2>
        <p class="sub">Containers on the same cable can reach each other. <RouterLink :to="{ name: 'stack', query: { view: 'ports' } }">See open ports</RouterLink></p>
        <div class="nets">
          <article v-for="n in networks" :key="n.name" :style="{ '--c': tintOf(n.name) }">
            <header><b>{{ n.name }}</b><span>{{ n.items.length }} {{ n.items.length === 1 ? "container" : "containers" }}</span></header>
            <div class="cable">
              <span v-for="c in n.items" :key="c.id" class="plug" :class="{ off: !isRunning(c) }"><i :style="{ background: healthTone(c.health) }"></i>{{ c.name }}</span>
            </div>
          </article>
        </div>
      </section>
    </template>

    <SideDrawer v-if="detail" :title="detail.name" @close="detail = null">
      <dl class="facts"><div v-for="[k, v] in facts" :key="k"><dt>{{ k }}</dt><dd>{{ v }}</dd></div></dl>
    </SideDrawer>
  </div>
</template>

<style scoped>
.block {
  margin-bottom: 34px;
}
h2 {
  margin: 0 0 12px;
  font-size: 18px;
  font-weight: 700;
}
.sub {
  margin: -8px 0 14px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.sub a {
  color: var(--pulse-accent);
}
.totals {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 14px 20px;
  margin: 20px 4px 24px;
}
dt {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
dd {
  margin: 0;
}
.totals dd {
  font-size: 18px;
  font-weight: 700;
}
.warn {
  color: var(--pulse-degraded);
}
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}
.head h2 {
  margin: 0;
}
.switch {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 230px), 1fr));
  gap: 4px;
  padding: 12px;
  border-radius: 14px;
  border: 1.5px solid var(--pulse-border);
  background: var(--pulse-solid);
}
.port {
  display: flex;
  align-items: center;
  gap: 13px;
  min-width: 0;
  padding: 10px;
  border: 0;
  border-radius: 10px;
  background: none;
  color: var(--pulse-text);
  text-align: left;
  cursor: pointer;
}
.port:hover {
  background: var(--pulse-surface-2);
}
.p-t {
  min-width: 0;
}
.p-t b,
.p-t small {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.p-t b {
  font-size: 13.5px;
}
.p-t small {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.down {
  opacity: 0.6;
}
.nets {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 420px), 1fr));
  gap: 22px 32px;
}
.nets article {
  min-width: 0;
}
.nets header {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  font-size: 13.5px;
}
.nets header b {
  overflow-wrap: anywhere;
}
.nets header span {
  flex-shrink: 0;
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.cable {
  position: relative;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 9px;
  padding-top: 18px;
  border-top: 4px solid var(--c);
}
.cable::before,
.cable::after {
  content: "";
  position: absolute;
  top: -9px;
  width: 7px;
  height: 14px;
  border-radius: 3px;
  background: var(--c);
}
.cable::before {
  left: 0;
}
.cable::after {
  right: 0;
}
.plug {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  max-width: 100%;
  padding: 6px 11px;
  border-radius: 8px;
  border: 1px solid color-mix(in srgb, var(--c) 45%, var(--pulse-solid));
  background: color-mix(in srgb, var(--c) 10%, var(--pulse-solid));
  font-size: 12.5px;
  overflow-wrap: anywhere;
}
/* The stub that plugs a container into the cable. */
.plug::before {
  content: "";
  position: absolute;
  left: 16px;
  bottom: 100%;
  width: 2px;
  height: 7px;
  background: var(--c);
}
.plug i {
  width: 7px;
  height: 7px;
  flex-shrink: 0;
  border-radius: 50%;
}
.plug.off {
  opacity: 0.6;
}
.facts {
  margin: 0;
}
.facts div {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  padding: 11px 0;
  border-bottom: 1px solid var(--pulse-border);
  font-size: 13.5px;
}
</style>
