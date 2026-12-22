<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import { api } from "@/api/client";
import { useRoute, useRouter } from "vue-router";
import type { DetectorResult, InventoryResponse, Resource } from "@/api/types";
import { useServersStore } from "@/stores/servers";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import RefreshButton from "@/components/RefreshButton.vue";
import CustomSelect from "@/components/CustomSelect.vue";
import HealthBadge from "@/components/status/HealthBadge.vue";
import SearchBox from "@/components/SearchBox.vue";
import SegControl from "@/components/SegControl.vue";
import DiscoveryPanel from "@/components/stack/DiscoveryPanel.vue";
import PortBoard from "@/components/stack/PortBoard.vue";
import RuntimeChip from "@/components/stack/RuntimeChip.vue";
import SideDrawer from "@/components/SideDrawer.vue";
import ResourceFacts from "@/components/ResourceFacts.vue";
import CargoContainer from "@/components/services/CargoContainer.vue";
import UnitCard from "@/components/services/UnitCard.vue";
import { bytes } from "@/lib/format";
import { UNGROUPED, useGroups } from "@/lib/groups";
import { listeningPorts } from "@/lib/ports";
import { isRunning, needsAttention, num, ports, str, total } from "@/lib/resources";

const { selected } = storeToRefs(useServersStore());
const rows = ref<Resource[]>([]);
const inventory = ref<InventoryResponse | null>(null);
const detectors = ref<DetectorResult[] | null>(null);

// The tab lives in the address, so it can be linked to and survives a reload.
const VIEWS = ["containers", "host", "runtimes", "ports", "sources"] as const;
type View = (typeof VIEWS)[number];
const route = useRoute();
const router = useRouter();
const view = computed<View>({
  get: () => VIEWS.find((v) => v === route.query.view) ?? "containers",
  set: (v) => router.replace({ query: { ...route.query, view: v === "containers" ? undefined : v } }),
});
const loading = ref(false);
const error = ref("");
const updatedAt = ref<number | null>(null);

const query = ref("");
type State = "all" | "running" | "stopped" | "attention";
const state = ref<State>("all");
const openKey = ref<string | null>(null);
const detail = ref<Resource | null>(null);
const manage = ref(false);
const newGroup = ref("");

const containers = computed(() => rows.value.filter((r) => r.type === "docker_container"));
const { groups, keyOf, nameOf, add, setName, move, remove } = useGroups(containers);

const matches = (r: Resource) => {
  const q = query.value.trim().toLowerCase();
  if (q && ![r.name, r.status, str(r, "image"), str(r, "compose_project"), str(r, "engine"), ...ports(r).map((p) => p.text)].join(" ").toLowerCase().includes(q)) return false;
  if (state.value === "running") return isRunning(r) || r.status === "active";
  if (state.value === "stopped") return !!r.status && !isRunning(r) && r.status !== "active";
  if (state.value === "attention") return needsAttention(r);
  return true;
};
const filtering = computed(() => query.value.trim() !== "" || state.value !== "all");
const found = computed(() => containers.value.filter(matches));
const open = computed(() => groups.value.find((g) => g.key === openKey.value) ?? null);

const counts = computed(() => ({
  all: containers.value.length,
  running: containers.value.filter(isRunning).length,
  stopped: containers.value.filter((r) => !isRunning(r)).length,
  attention: containers.value.filter(needsAttention).length,
}));
const memory = computed(() => total(containers.value, "memory_bytes"));
const moveOptions = computed(() => {
  const list = groups.value.map((g) => ({ value: g.key, label: g.name }));
  return list.some((g) => g.value === UNGROUPED) ? list : [...list, { value: UNGROUPED, label: "Ungrouped" }];
});

// Everything that is not a container, by what it is.
const KINDS: { label: string; types: string[] }[] = [
  { label: "Sites", types: ["nginx_vhost", "apache_vhost", "caddy_site", "traefik_router", "haproxy_frontend"] },
  { label: "Proxies", types: ["reverse_proxy"] },
  { label: "Databases", types: ["database"] },
  { label: "System services", types: ["systemd_unit", "initd_service"] },
];
const kinds = computed(() =>
  KINDS.map((k) => ({ ...k, items: rows.value.filter((r) => k.types.includes(r.type) && matches(r)) })).filter((k) => k.items.length),
);
const hostCount = computed(() => rows.value.filter((r) => KINDS.some((k) => k.types.includes(r.type))).length);
const runtimes = computed(() =>
  rows.value.filter((r) => r.type === "application").sort((a, b) => (num(b, "process_count") ?? 0) - (num(a, "process_count") ?? 0)),
);
const foundRuntimes = computed(() => runtimes.value.filter((r) => r.name.toLowerCase().includes(query.value.trim().toLowerCase())));
const portRows = computed(() => listeningPorts(inventory.value));
const tabs = computed(() => [
  { value: "containers" as const, label: "Containers", count: containers.value.length },
  { value: "host" as const, label: "Host", count: hostCount.value },
  { value: "runtimes" as const, label: "Runtimes", count: runtimes.value.length },
  { value: "ports" as const, label: "Ports", count: inventory.value ? portRows.value.length : undefined },
  { value: "sources" as const, label: "Sources" },
]);
const states = computed(() =>
  (["all", "running", "stopped", "attention"] as const).map((s) => ({
    value: s,
    label: { all: "All", running: "Running", stopped: "Stopped", attention: "Attention" }[s],
    count: view.value === "containers" ? counts.value[s] : undefined,
  })),
);
const kindLabel = ref("");
const kind = computed(() => kinds.value.find((k) => k.label === kindLabel.value) ?? kinds.value[0]);
const PAGE = 24;
const showAll = ref(false);
watch(kindLabel, () => (showAll.value = false));
const hostRows = computed(() => (showAll.value ? kind.value?.items : kind.value?.items.slice(0, PAGE)) ?? []);
const hostDetail = (r: Resource) =>
  str(r, "upstream") || str(r, "engine") || str(r, "description") || str(r, "version") || r.detected_by;

function submitGroup() {
  if (!newGroup.value.trim()) return;
  add(newGroup.value.trim());
  newGroup.value = "";
}

async function load() {
  const id = selected.value?.id;
  if (!id || loading.value) return;
  loading.value = true;
  try {
    const [page, inv] = await Promise.all([api.services(id), api.inventory(id).catch(() => null)]);
    if (id !== selected.value?.id) return;
    rows.value = page.data ?? [];
    inventory.value = inv ?? inventory.value;
    if (view.value === "sources") loadDetectors();
    updatedAt.value = Date.now();
    error.value = "";
    if (detail.value) detail.value = rows.value.find((r) => r.id === detail.value!.id) ?? detail.value;
  } catch (e) {
    error.value = e instanceof Error ? e.message : "Could not load services";
  } finally {
    loading.value = false;
    if (id !== selected.value?.id) load();
  }
}
async function loadDetectors() {
  const id = selected.value?.id;
  if (!id) return;
  const got = await api.discovery(id).catch(() => null);
  if (id === selected.value?.id) detectors.value = got?.detectors ?? detectors.value ?? [];
}
watch(view, (v) => v === "sources" && !detectors.value && loadDetectors());
let poll: number | undefined;
onMounted(() => {
  load();
  poll = window.setInterval(() => document.visibilityState === "visible" && load(), 30_000);
});
onBeforeUnmount(() => clearInterval(poll));
watch(() => selected.value?.id, () => {
  rows.value = [];
  inventory.value = null;
  detectors.value = null;
  updatedAt.value = null;
  openKey.value = null;
  detail.value = null;
  load();
});
</script>

<template>
  <div>
    <PageHeader title="Stack" subtitle="Everything running on this server, and the ports it opens.">
      <template #actions>
        <RefreshButton :loading="loading" :updated-at="updatedAt" :disabled="!selected" @refresh="load" />
      </template>
    </PageHeader>

    <EmptyState v-if="!selected" title="No server selected" message="Connect a server to see this view." />
    <EmptyState v-else-if="!rows.length && error" title="Nothing to show yet" :message="error" />
    <EmptyState
      v-else-if="!rows.length && updatedAt"
      title="No services discovered"
      message="Pulse only shows what it actually found."
    />
    <div v-else-if="!rows.length" class="yard" aria-label="Loading"><div v-for="i in 3" :key="i" class="ghost"></div></div>

    <template v-else>
      <div class="tools">
        <SegControl v-model="view" class="tabs" label="Part of the stack" :options="tabs" />
        <template v-if="view !== 'sources'">
          <SearchBox v-model="query" :placeholder="view === 'ports' ? 'Port or owner' : 'Name, image or port'" label="Search the stack" />
          <SegControl v-if="view === 'containers' || view === 'host'" v-model="state" label="Filter by state" :options="states" />
        </template>
      </div>

      <!-- Containers -->
      <EmptyState v-if="view === 'containers' && !containers.length" title="No containers found" message="Look under Host for what runs directly on the server." />
      <section v-else-if="view === 'containers'">
        <div class="sec">
          <h2>Containers</h2>
          <span>{{ groups.length }} groups<template v-if="memory !== undefined"> · {{ bytes(memory) }} in use</template></span>
          <button type="button" class="line" :class="{ on: manage }" @click="manage = !manage">{{ manage ? "Done" : "Manage groups" }}</button>
        </div>

        <form v-if="manage" class="manage" @submit.prevent="submitGroup">
          <p>Open a container to rename it or move its services. Changes are saved in this browser.</p>
          <input v-model="newGroup" class="input" placeholder="New group name" aria-label="New group name" />
          <button class="line" :disabled="!newGroup.trim()">Add group</button>
        </form>

        <!-- Searching looks inside every container at once. -->
        <div v-if="filtering" class="units">
          <UnitCard v-for="r in found" :key="r.id" :resource="r" :group="nameOf(keyOf(r))" @open="detail = r" />
          <p v-if="!found.length" class="none">No containers match.</p>
        </div>

        <div v-else class="yard">
          <template v-for="g in groups" :key="g.key">
            <CargoContainer :name="g.name" :items="g.items" :open="openKey === g.key" @toggle="openKey = openKey === g.key ? null : g.key" />
            <div v-if="open && openKey === g.key" class="unloaded">
              <div class="u-head">
                <input v-if="manage" class="input" :value="g.name" aria-label="Group name" @change="setName(g.key, ($event.target as HTMLInputElement).value)" />
                <h3 v-else>{{ g.name }}</h3>
                <button v-if="manage && g.key !== UNGROUPED" type="button" class="line danger" @click="remove(g.key); openKey = null">Remove group</button>
                <button type="button" class="line" @click="openKey = null">Close</button>
              </div>
              <div class="units">
                <div v-for="r in g.items" :key="r.id" class="slot">
                  <UnitCard :resource="r" @open="detail = r" />
                  <CustomSelect v-if="manage" :model-value="keyOf(r)" :options="moveOptions" min-width="150px" @update:model-value="(v: string) => move(r, v)" />
                </div>
                <p v-if="!g.items.length" class="none">Empty. Move services here from another group.</p>
              </div>
            </div>
          </template>
        </div>
      </section>

      <!-- Host -->
      <p v-if="view === 'host' && !kind" class="none">{{ hostCount ? "Nothing matches." : "Nothing runs directly on the host." }}</p>
      <section v-else-if="view === 'host' && kind">
        <div class="kinds" role="tablist" aria-label="Service types">
          <button v-for="k in kinds" :key="k.label" type="button" role="tab" :aria-selected="k.label === kind.label" :class="{ on: k.label === kind.label }" @click="kindLabel = k.label">
            {{ k.label }} <b>{{ k.items.length }}</b>
          </button>
        </div>
        <div class="host">
          <button v-for="r in hostRows" :key="r.id" type="button" @click="detail = r">
            <span class="h-name">{{ r.name }}</span>
            <span class="h-sub">{{ hostDetail(r) }}</span>
            <HealthBadge :status="r.health" />
          </button>
        </div>
        <button v-if="!showAll && kind.items.length > PAGE" type="button" class="line more" @click="showAll = true">Show all {{ kind.items.length }}</button>
      </section>

      <section v-if="view === 'runtimes'">
        <div v-if="foundRuntimes.length" class="chips">
          <RuntimeChip v-for="r in foundRuntimes" :key="r.id" :name="r.name" :count="num(r, 'process_count') ?? 0" />
        </div>
        <p v-else class="none">{{ runtimes.length ? "No runtimes match." : "No language runtimes were found among the running processes." }}</p>
      </section>
      <PortBoard v-if="view === 'ports'" :ports="portRows" :query="query" />
      <DiscoveryPanel v-if="view === 'sources'" :detectors="detectors" :resources="rows" />
    </template>

    <SideDrawer v-if="detail" :title="detail.name" @close="detail = null"><ResourceFacts :resource="detail" /></SideDrawer>
  </div>
</template>

<style scoped>
.tools {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 22px;
}
.kinds {
  display: flex;
  gap: 4px;
  max-width: 100%;
  overflow-x: auto;
  scrollbar-width: none;
}
.kinds button {
  flex-shrink: 0;
  height: 32px;
  padding: 0 12px;
  border: 0;
  border-radius: 9px;
  background: transparent;
  color: var(--pulse-text-muted);
  font-size: 13px;
  cursor: pointer;
}
.kinds b {
  font-weight: 500;
  opacity: 0.75;
}
.kinds .on {
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-weight: 700;
}
.kinds {
  margin-bottom: 12px;
}
section {
  margin-bottom: 34px;
}
.sec {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 4px 12px;
  margin-bottom: 14px;
}
.sec h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
}
.sec span {
  flex: 1;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.line {
  height: 34px;
  padding: 0 13px;
  border-radius: 10px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-surface);
  color: var(--pulse-text);
  font-size: 13px;
  cursor: pointer;
  white-space: nowrap;
}
.line:hover:not(:disabled),
.line.on {
  border-color: var(--pulse-accent);
}
.line:disabled {
  opacity: 0.5;
  cursor: default;
}
.line.danger {
  color: var(--pulse-down);
}
.more {
  margin-top: 12px;
}
.manage {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 14px;
}
.manage p {
  flex: 1 1 260px;
  margin: 0;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.manage .input {
  width: 200px;
}
.yard {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 330px), 1fr));
  /* Dense lets the next containers fill the row beside an open one. */
  grid-auto-flow: row dense;
  gap: 16px;
}
.ghost {
  height: 166px;
  border-radius: 6px;
  background: var(--pulse-surface-2);
}
.unloaded {
  grid-column: 1 / -1;
  padding: 16px;
  border-radius: 14px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-surface);
}
.u-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 14px;
}
.u-head h3,
.u-head .input {
  flex: 1;
  min-width: 140px;
}
.u-head h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}
.units {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 250px), 1fr));
  gap: 10px;
}
.slot {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}
.slot .unit {
  flex: 1;
}
.none {
  grid-column: 1 / -1;
  margin: 0;
  padding: 18px 0;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.host {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr));
  gap: 0 20px;
}
.host button {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: center;
  gap: 1px 10px;
  min-width: 0;
  padding: 11px 6px;
  border: 0;
  border-bottom: 1px solid var(--pulse-border);
  background: none;
  color: var(--pulse-text);
  text-align: left;
  cursor: pointer;
}
.host button:hover {
  background: var(--pulse-surface);
}
.host button > :last-child {
  grid-column: 2;
  grid-row: 1 / 3;
}
.h-name,
.h-sub {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.h-name {
  font-size: 13px;
  font-weight: 700;
}
.h-sub {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.tabs {
  flex-shrink: 0;
}
.chips {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 210px), 1fr));
  gap: 16px;
}
@media (max-width: 640px) {
  .tabs {
    width: 100%;
  }
}
</style>
