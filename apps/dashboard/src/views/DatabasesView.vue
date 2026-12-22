<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import { api } from "@/api/client";
import type { Resource } from "@/api/types";
import { useServersStore } from "@/stores/servers";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import RefreshButton from "@/components/RefreshButton.vue";
import SideDrawer from "@/components/SideDrawer.vue";
import ResourceFacts from "@/components/ResourceFacts.vue";
import DbCylinder from "@/components/databases/DbCylinder.vue";
import { bytes } from "@/lib/format";
import { flag, healthTone, image, needsAttention, num, pct, ports, str, total, upFor } from "@/lib/resources";

const { selected } = storeToRefs(useServersStore());
const rows = ref<Resource[]>([]);
const loading = ref(false);
const error = ref("");
const updatedAt = ref<number | null>(null);
const detail = ref<Resource | null>(null);
const engine = ref("");

const ENGINES: Record<string, { label: string; color: string }> = {
  postgresql: { label: "PostgreSQL", color: "#4a8fd4" },
  mysql: { label: "MySQL", color: "#e08a2c" },
  mariadb: { label: "MariaDB", color: "#b5763f" },
  redis: { label: "Redis", color: "#e0483e" },
  mongodb: { label: "MongoDB", color: "#43a860" },
  sqlite: { label: "SQLite", color: "#5b9fb8" },
  memcached: { label: "Memcached", color: "#3fa596" },
  elasticsearch: { label: "Elasticsearch", color: "#d9b13b" },
  clickhouse: { label: "ClickHouse", color: "#e8cf2e" },
  cockroachdb: { label: "CockroachDB", color: "#7a63e0" },
  cassandra: { label: "Cassandra", color: "#6d8fc9" },
  influxdb: { label: "InfluxDB", color: "#c0499b" },
  rabbitmq: { label: "RabbitMQ", color: "#f07b38" },
  neo4j: { label: "Neo4j", color: "#3d8fe0" },
  couchdb: { label: "CouchDB", color: "#d8463c" },
  surrealdb: { label: "SurrealDB", color: "#e0359a" },
};
const engineOf = (r: Resource) => str(r, "engine").toLowerCase();
const look = (e: string) => ENGINES[e] ?? { label: e || "Database", color: "#7d8a9c" };

const engines = computed(() => {
  const m = new Map<string, number>();
  for (const r of rows.value) m.set(engineOf(r), (m.get(engineOf(r)) ?? 0) + 1);
  return [...m].sort((a, b) => b[1] - a[1]);
});
const cards = computed(() =>
  rows.value
    .filter((r) => !engine.value || engineOf(r) === engine.value)
    .sort((a, b) => Number(needsAttention(b)) - Number(needsAttention(a)) || a.name.localeCompare(b.name))
    .map((r) => {
      const mem = num(r, "memory_bytes");
      const limit = num(r, "memory_limit");
      const size = num(r, "size_bytes");
      const img = str(r, "image") ? image(str(r, "image")) : null;
      const risks = [
        str(r, "exposure") === "public" && "Listens on a public address",
        flag(r, "blank_password") && "Allows a blank password",
        flag(r, "weak_credentials") && "Default or weak password",
      ].filter(Boolean) as string[];
      return {
        r,
        ...look(engineOf(r)),
        version: img?.tag && img.tag !== "latest" ? img.tag : "",
        fill: mem !== undefined && limit ? (mem / limit) * 100 : undefined,
        off: r.health === "DOWN",
        risks,
        stats: [
          ["CPU", num(r, "cpu_percent") === undefined ? "" : pct(num(r, "cpu_percent"))],
          ["Memory", mem === undefined ? "" : bytes(mem)],
          ["Size", size === undefined ? "" : bytes(size)],
          ["Port", ports(r)[0]?.text ?? ""],
          ["Up for", upFor(str(r, "container_status"))],
          ["Runs in", str(r, "compose_project") || (str(r, "container") ? "container" : str(r, "workload") || "host")],
        ].filter(([, v]) => v).slice(0, 4),
      };
    }),
);
const risky = computed(() => cards.value.filter((c) => c.risks.length).length);
const memory = computed(() => total(rows.value, "memory_bytes"));

async function load() {
  const id = selected.value?.id;
  if (!id || loading.value) return;
  loading.value = true;
  try {
    const page = await api.databases(id);
    if (id !== selected.value?.id) return;
    rows.value = page.data ?? [];
    updatedAt.value = Date.now();
    error.value = "";
    if (engine.value && !rows.value.some((r) => engineOf(r) === engine.value)) engine.value = "";
  } catch (e) {
    error.value = e instanceof Error ? e.message : "Could not load databases";
  } finally {
    loading.value = false;
    if (id !== selected.value?.id) load();
  }
}
let poll: number | undefined;
onMounted(() => {
  load();
  poll = window.setInterval(() => document.visibilityState === "visible" && load(), 30_000);
});
onBeforeUnmount(() => clearInterval(poll));
watch(() => selected.value?.id, () => {
  rows.value = [];
  updatedAt.value = null;
  detail.value = null;
  load();
});
</script>

<template>
  <div>
    <PageHeader title="Databases" subtitle="Found by their ports, images and files. The level in each cylinder is its share of available memory.">
      <template #actions>
        <RefreshButton :loading="loading" :updated-at="updatedAt" :disabled="!selected" @refresh="load" />
      </template>
    </PageHeader>

    <EmptyState v-if="!selected" title="No server selected" message="Connect a server to see this view." />
    <EmptyState v-else-if="!rows.length && error" title="Nothing to show yet" :message="error" />
    <EmptyState v-else-if="!rows.length && updatedAt" title="No databases discovered" message="Pulse only shows what it actually found." />
    <div v-else-if="!rows.length" class="grid" aria-label="Loading"><div v-for="i in 3" :key="i" class="ghost"></div></div>

    <template v-else>
      <div class="top">
        <div class="chips" role="group" aria-label="Filter by engine">
          <button type="button" :class="{ on: !engine }" :aria-pressed="!engine" @click="engine = ''">All <b>{{ rows.length }}</b></button>
          <button v-for="[e, n] in engines" :key="e" type="button" :class="{ on: engine === e }" :aria-pressed="engine === e" @click="engine = engine === e ? '' : e">
            <i :style="{ background: look(e).color }"></i>{{ look(e).label }} <b>{{ n }}</b>
          </button>
        </div>
        <span class="sum">
          <template v-if="memory !== undefined">{{ bytes(memory) }} memory in use</template>
          <em v-if="risky">{{ risky }} with a security warning</em>
        </span>
      </div>

      <div class="grid">
        <button v-for="c in cards" :key="c.r.id" type="button" class="db" :style="{ '--c': c.color }" @click="detail = c.r">
          <span class="vessel">
            <DbCylinder :color="c.color" :led="healthTone(c.r.health)" :fill="c.fill" :off="c.off" />
            <span v-if="c.fill !== undefined" class="lvl">{{ pct(c.fill) }} of memory</span>
          </span>
          <span class="info">
            <span class="name">{{ c.r.name }}</span>
            <span class="eng">{{ c.label }} {{ c.version }}</span>
            <span class="state"><i :style="{ background: healthTone(c.r.health) }"></i>{{ c.off ? "Down" : c.r.health === "DEGRADED" ? "Degraded" : c.r.status || "Detected" }}</span>
            <span class="stats">
              <span v-for="[k, v] in c.stats" :key="k"><small>{{ k }}</small>{{ v }}</span>
            </span>
            <span v-for="x in c.risks" :key="x" class="risk">{{ x }}</span>
          </span>
        </button>
      </div>
    </template>

    <SideDrawer v-if="detail" :title="detail.name" @close="detail = null"><ResourceFacts :resource="detail" /></SideDrawer>
  </div>
</template>

<style scoped>
.top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px 20px;
  margin-bottom: 18px;
}
.chips {
  display: flex;
  gap: 6px;
  max-width: 100%;
  overflow-x: auto;
  scrollbar-width: none;
}
.chips button {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  flex-shrink: 0;
  height: 34px;
  padding: 0 13px;
  border-radius: 999px;
  border: 1px solid var(--pulse-border);
  background: transparent;
  color: var(--pulse-text);
  font-size: 13px;
  cursor: pointer;
}
.chips .on {
  background: var(--pulse-accent);
  border-color: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-weight: 700;
}
.chips b {
  font-weight: 500;
  opacity: 0.7;
}
.chips i,
.state i {
  width: 9px;
  height: 9px;
  border-radius: 50%;
}
.sum {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.sum em {
  font-style: normal;
  color: var(--pulse-degraded);
}
.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 370px), 1fr));
  gap: 14px;
}
.ghost {
  height: 200px;
  border-radius: 18px;
  background: var(--pulse-surface-2);
}
.db {
  display: flex;
  align-items: center;
  gap: 18px;
  min-width: 0;
  padding: 18px;
  border-radius: 18px;
  border: 1px solid var(--pulse-border);
  background:
    radial-gradient(circle at 70px 60%, color-mix(in srgb, var(--c) 20%, transparent), transparent 170px),
    var(--pulse-surface);
  color: var(--pulse-text);
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s;
}
.db:hover {
  border-color: var(--c);
}
.vessel {
  width: 104px;
  flex-shrink: 0;
  text-align: center;
}
.lvl {
  display: block;
  margin-top: 5px;
  font-size: 11px;
  color: var(--pulse-text-muted);
}
.info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.name {
  font-family: var(--pulse-font-display);
  font-size: 17px;
  font-weight: 700;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.eng,
.state {
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.state {
  display: flex;
  align-items: center;
  gap: 7px;
}
.stats {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px 12px;
  margin-top: 10px;
  font-size: 13px;
  font-weight: 700;
}
.stats > span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.stats small {
  display: block;
  font-size: 11px;
  font-weight: 400;
  color: var(--pulse-text-muted);
}
.risk {
  margin-top: 6px;
  font-size: 12px;
  color: var(--pulse-degraded);
}
@media (max-width: 420px) {
  .db {
    gap: 14px;
    padding: 14px;
  }
  .vessel {
    width: 84px;
  }
}
</style>
