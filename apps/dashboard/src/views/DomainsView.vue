<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch, type ComponentPublicInstance } from "vue";
import { storeToRefs } from "pinia";
import { useServersStore } from "@/stores/servers";
import { api } from "@/api/client";
import type { DomainView, SiteCheck } from "@/api/types";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import RefreshButton from "@/components/RefreshButton.vue";
import SearchBox from "@/components/SearchBox.vue";
import SegControl from "@/components/SegControl.vue";
import SitePreview from "@/components/domains/SitePreview.vue";
import { framesBlocked } from "@/components/domains/frames";
import { persisted } from "@/lib/persisted";

const { selected } = storeToRefs(useServersStore());
const rows = ref<DomainView[]>([]);
const loading = ref(false);
const loaded = ref(false);
const updatedAt = ref<number | null>(null);
const query = ref("");
const view = persisted("pulse-domains-view", ["cards", "table"] as const);
type Filter = "all" | "online" | "problem";
const filter = ref<Filter>("all");

const checks = reactive<Record<string, SiteCheck>>({});

// A certificate Pulse just saw is better evidence than one found on disk.
const daysLeft = (d: DomainView) => checks[d.fqdn]?.tls?.days_left ?? (d.tls ? d.tls_days_left ?? 0 : undefined);
function problem(d: DomainView): string {
  const c = checks[d.fqdn];
  if (c && !c.reachable) return "Not answering";
  if (c?.status && c.status >= 500) return `Error ${c.status}`;
  const left = daysLeft(d);
  if (left !== undefined && left < 0) return "Expired";
  if (left !== undefined && left < 15) return "Expires soon";
  return "";
}
const online = (d: DomainView) => !!checks[d.fqdn]?.reachable && (checks[d.fqdn].status ?? 0) < 500;
const status = (d: DomainView) => problem(d) || (checks[d.fqdn] ? "Online" : "Checking");
const shown = computed(() => {
  const q = query.value.trim().toLowerCase();
  return rows.value.filter(
    (d) =>
      (!q || [d.fqdn, d.upstream, checks[d.fqdn]?.title].join(" ").toLowerCase().includes(q)) &&
      (filter.value === "all" || (filter.value === "online" ? online(d) : !!problem(d))),
  );
});
const filters = computed(() => [
  { value: "all" as const, label: "All", count: rows.value.length },
  { value: "online" as const, label: "Online", count: rows.value.filter(online).length },
  { value: "problem" as const, label: "Needs attention", count: rows.value.filter((d) => problem(d)).length },
]);

// Checks run a few at a time.
const LIMIT = 4;
let queue: string[] = [];
let active = 0;
let fresh = false;
let run = 0;
function pump() {
  const id = selected.value?.id;
  while (id && active < LIMIT && queue.length) {
    const fqdn = queue.shift()!;
    const mine = run;
    active++;
    api
      .checkDomain(id, fqdn, fresh)
      .then((c) => mine === run && (checks[fqdn] = c))
      .catch(() => undefined)
      .finally(() => {
        active--;
        pump();
      });
  }
}

async function load(again = false) {
  const id = selected.value?.id;
  if (!id) return;
  loading.value = true;
  try {
    const data = (await api.domains(id)).data ?? [];
    if (id !== selected.value?.id) return;
    rows.value = data;
    updatedAt.value = Date.now();
    fresh = again;
    queue = data.map((d) => d.fqdn);
    pump();
  } catch {
    if (id === selected.value?.id && !updatedAt.value) rows.value = [];
  } finally {
    if (id === selected.value?.id) {
      loading.value = false;
      loaded.value = true;
    }
  }
}
onMounted(() => load());
watch(
  () => selected.value?.id,
  () => {
    run++;
    queue = [];
    rows.value = [];
    loaded.value = false;
    updatedAt.value = null;
    for (const k of Object.keys(checks)) delete checks[k];
    load();
  },
);

// Whole sites are heavy: open one only when its card comes near the screen.
const near = reactive(new Set<string>());
const io = new IntersectionObserver(
  (entries) => {
    for (const e of entries) {
      if (!e.isIntersecting) continue;
      near.add((e.target as HTMLElement).dataset.fqdn!);
      io.unobserve(e.target);
    }
  },
  { rootMargin: "300px" },
);
const watchCard = (el: Element | ComponentPublicInstance | null) => {
  if (el instanceof HTMLElement && !near.has(el.dataset.fqdn!)) nextTick(() => el.isConnected && io.observe(el));
};
onBeforeUnmount(() => {
  run++;
  queue = [];
  io.disconnect();
});
</script>

<template>
  <div>
    <PageHeader title="Domains" subtitle="Every site this server publishes, checked live.">
      <template #actions>
        <RefreshButton label="Check again" busy-label="Checking…" :loading="loading" :updated-at="updatedAt" :disabled="!selected" @refresh="load(true)" />
      </template>
    </PageHeader>

    <EmptyState
      v-if="loaded && !rows.length"
      title="No domains discovered"
      message="Domains are read from Nginx, Caddy, Apache, HAProxy and Traefik configuration."
    />
    <template v-else>
      <div class="tools">
        <SearchBox v-model="query" placeholder="Domain, title or target" label="Search domains" />
        <SegControl v-model="filter" label="Filter" :options="filters" />
        <SegControl v-model="view" label="View" :options="[{ value: 'cards', label: 'Cards' }, { value: 'table', label: 'Table' }]" />
      </div>
      <p v-if="framesBlocked && view === 'cards'" class="note">
        A proxy in front of Pulse blocks live previews. Allow them by adding <code>frame-src https:</code> to its Content-Security-Policy.
      </p>
      <p v-if="loaded && !shown.length" class="note">No domains match.</p>

      <div v-if="view === 'cards'" class="sites">
        <article v-for="d in shown" :key="d.fqdn" :ref="watchCard" class="site" :data-fqdn="d.fqdn">
          <a :href="checks[d.fqdn]?.url ?? d.url" target="_blank" rel="noopener noreferrer" :aria-label="`Open ${d.fqdn}`">
            <SitePreview :server-id="selected!.id" :fqdn="d.fqdn" :check="near.has(d.fqdn) ? checks[d.fqdn] : undefined" />
          </a>
          <div class="info">
            <div class="top">
              <a class="fqdn" :href="checks[d.fqdn]?.url ?? d.url" target="_blank" rel="noopener noreferrer">{{ d.fqdn }}</a>
              <span class="state" :class="{ ok: checks[d.fqdn] && !problem(d), bad: problem(d) }">{{ status(d) }}</span>
            </div>
            <p class="title">{{ checks[d.fqdn]?.title || checks[d.fqdn]?.description || "&nbsp;" }}</p>
            <dl>
              <div><dt>Answers in</dt><dd>{{ checks[d.fqdn]?.latency_ms !== undefined ? `${checks[d.fqdn].latency_ms} ms` : "–" }}</dd></div>
              <div><dt>Status</dt><dd>{{ checks[d.fqdn]?.status ?? "–" }}</dd></div>
              <div><dt>Certificate</dt><dd :class="{ warn: (daysLeft(d) ?? 99) < 15 }">{{ daysLeft(d) !== undefined ? `${daysLeft(d)} days` : checks[d.fqdn]?.reachable ? "None" : "–" }}</dd></div>
            </dl>
            <p v-if="d.upstream" class="target" :title="d.upstream">→ {{ d.upstream }}</p>
          </div>
        </article>
      </div>

      <div v-else class="card overflow-x-auto">
        <table class="table">
          <thead>
            <tr><th>Domain</th><th>Status</th><th>HTTP</th><th>Answers in</th><th>Certificate</th><th>Issuer</th><th>Proxies to</th><th>Source</th></tr>
          </thead>
          <tbody>
            <tr v-for="d in shown" :key="d.fqdn">
              <td><a class="fqdn" :href="checks[d.fqdn]?.url ?? d.url" target="_blank" rel="noopener noreferrer">{{ d.fqdn }}</a></td>
              <td class="state whitespace-nowrap" :class="{ ok: checks[d.fqdn] && !problem(d), bad: problem(d) }">{{ status(d) }}</td>
              <td>{{ checks[d.fqdn]?.status ?? "–" }}</td>
              <td class="whitespace-nowrap">{{ checks[d.fqdn]?.latency_ms !== undefined ? `${checks[d.fqdn].latency_ms} ms` : "–" }}</td>
              <td class="whitespace-nowrap">{{ daysLeft(d) !== undefined ? `${daysLeft(d)} days` : "–" }}</td>
              <td class="text-muted">{{ checks[d.fqdn]?.tls?.issuer ?? "–" }}</td>
              <td class="text-muted text-xs">{{ d.upstream || "–" }}</td>
              <td class="text-muted text-xs">{{ d.source }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>

<style scoped>
.tools {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 20px;
}
.note {
  margin: 0 0 16px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.sites {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr));
  gap: 18px;
}
.site {
  min-width: 0;
  border-radius: 13px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-surface);
  transition: border-color 0.2s, transform 0.25s cubic-bezier(0.2, 0.8, 0.2, 1);
}
.site:hover {
  border-color: var(--pulse-accent);
  transform: translateY(-3px);
}
.info {
  padding: 13px 15px 14px;
}
.top {
  display: flex;
  align-items: baseline;
  gap: 10px;
}
.fqdn {
  font-weight: 700;
  color: var(--pulse-text);
}
.fqdn:hover {
  color: var(--pulse-accent);
}
.top .fqdn {
  flex: 1;
  min-width: 0;
  font-size: 15px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.state {
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.ok {
  color: var(--pulse-healthy);
}
.bad {
  color: var(--pulse-down);
}
.warn {
  color: var(--pulse-degraded);
}
.title,
.target {
  margin: 2px 0 12px;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.target {
  margin: 10px 0 0;
}
dl {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  margin: 0;
}
dt {
  font-size: 11.5px;
  color: var(--pulse-text-muted);
}
dd {
  margin: 0;
  font-size: 13.5px;
  font-weight: 700;
}
code {
  color: var(--pulse-text);
}
@media (prefers-reduced-motion: reduce) {
  .site {
    transition: none;
  }
  .site:hover {
    transform: none;
  }
}
</style>
