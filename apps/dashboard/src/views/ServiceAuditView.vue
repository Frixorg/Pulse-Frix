<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import { RouterLink } from "vue-router";
import { useServersStore } from "@/stores/servers";
import { api } from "@/api/client";
import type { AuditCategory, AuditFinding, ServiceAuditResponse, ServiceNode } from "@/api/types";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import RefreshButton from "@/components/RefreshButton.vue";
import SearchBox from "@/components/SearchBox.vue";
import { bytes } from "@/lib/format";

// Cleanup: what on this server looks unused, and what removing it would give
// back. These are leads, never verdicts, and Pulse removes nothing itself.
const { selected } = storeToRefs(useServersStore());
const data = ref<ServiceAuditResponse | null>(null);
const loading = ref(false);
const loaded = ref(false);
const updatedAt = ref<number | null>(null);
const open = ref("");
const q = ref("");

async function load() {
  const id = selected.value?.id;
  if (!id) return;
  loading.value = true;
  try {
    const got = await api.serviceAudit(id);
    if (id !== selected.value?.id) return;
    data.value = got;
    updatedAt.value = Date.now();
  } catch {
    if (id === selected.value?.id && !updatedAt.value) data.value = null;
  } finally {
    if (id === selected.value?.id) {
      loading.value = false;
      loaded.value = true;
    }
  }
}
onMounted(() => {
  recall();
  load();
});
watch(
  () => selected.value?.id,
  () => {
    data.value = null;
    updatedAt.value = null;
    loaded.value = false;
    open.value = "";
    recall();
    load();
  },
);

// Things the operator said they need, remembered per server in this browser.
const kept = ref<string[]>([]);
const key = () => `pulse-cleanup-keep-${selected.value?.id}`;
function recall() {
  try {
    const got = JSON.parse(localStorage.getItem(key()) ?? "[]");
    kept.value = Array.isArray(got) ? got.map(String) : [];
  } catch {
    kept.value = [];
  }
}
function keep(name: string, on: boolean) {
  kept.value = on ? [...kept.value, name] : kept.value.filter((k) => k !== name);
  open.value = "";
  try {
    localStorage.setItem(key(), JSON.stringify(kept.value));
  } catch {
    /* lasts until reload */
  }
}

const GROUPS = [
  { id: "stopped", title: "Turned off", text: "Not running, but still taking up disk.", of: ["stopped"] },
  { id: "left", title: "Left behind", text: "Data whose containers are all gone.", of: ["orphaned"] },
  { id: "unused", title: "Running, but maybe unused", text: "Nothing was seen using these.", of: ["unrouted", "idle", "unreferenced"] },
  { id: "twice", title: "More than one of the same", text: "Often left over from a move. Check which one is in use.", of: ["duplicate"] },
] as const;
const WHY: Record<AuditCategory, string> = {
  stopped: "It is stopped",
  orphaned: "No container uses this data any more",
  unrouted: "No site or service leads to it",
  idle: "It has done almost nothing since it started",
  unreferenced: "No service was seen connecting to it",
  duplicate: "The same software runs more than once",
};
const SURE = { high: "Certain", medium: "Likely", low: "Just a hint" } as const;
const rank = { low: 0, medium: 1, high: 2 };

interface Item {
  id: string;
  name: string;
  group: string;
  why: string;
  sure: AuditFinding["confidence"];
  disk: number;
  memory: number;
  findings: AuditFinding[];
}
// One service can be flagged for several reasons: show it once.
const items = computed<Item[]>(() => {
  const found = new Map<string, Item>();
  for (const f of data.value?.findings ?? []) {
    const group = GROUPS.find((g) => (g.of as readonly string[]).includes(f.category))?.id ?? "unused";
    const id = `${group}:${f.subject}`;
    const it = found.get(id);
    if (!it) {
      found.set(id, { id, name: f.subject_name, group, why: WHY[f.category] ?? f.title, sure: f.confidence, disk: f.reclaimable.disk_bytes, memory: f.reclaimable.memory_bytes, findings: [f] });
      continue;
    }
    it.findings.push(f);
    it.disk = Math.max(it.disk, f.reclaimable.disk_bytes);
    it.memory = Math.max(it.memory, f.reclaimable.memory_bytes);
    if (rank[f.confidence] > rank[it.sure]) {
      it.sure = f.confidence;
      it.why = WHY[f.category] ?? f.title;
    }
  }
  return [...found.values()].sort((a, b) => b.disk + b.memory - a.disk - a.memory);
});
const waiting = computed(() => items.value.filter((i) => !kept.value.includes(i.id)));
const needed = computed(() => items.value.filter((i) => kept.value.includes(i.id)));
const groups = computed(() => GROUPS.map((g) => ({ ...g, items: waiting.value.filter((i) => i.group === g.id) })).filter((g) => g.items.length));

// A pair of duplicates reports the size of both, so it is left out of the sum.
const sum = (k: "disk" | "memory") => waiting.value.filter((i) => i.group !== "twice").reduce((s, i) => s + i[k], 0);
const disk = computed(() => sum("disk"));
const memory = computed(() => sum("memory"));
const gain = (i: Item) => [i.disk > 0 && `${bytes(i.disk)} disk`, i.memory > 0 && `${bytes(i.memory)} memory`].filter(Boolean).join(" + ");

const nodes = computed(() => new Map((data.value?.nodes ?? []).map((n) => [n.id, n])));
function links(n: ServiceNode): string {
  const sites = n.inbound_routes ?? [];
  const peers = (n.peers ?? []).map((p) => nodes.value.get(p)?.name ?? p);
  const few = (l: string[]) => (l.length > 3 ? `${l.slice(0, 3).join(", ")} and ${l.length - 3} more` : l.join(", "));
  return [sites.length && `Serves ${few(sites)}`, peers.length && `Connected to ${few(peers)}`].filter(Boolean).join(". ");
}
const used = computed(() => (data.value?.nodes ?? []).map((n) => ({ id: n.id, name: n.name, links: links(n) })).filter((n) => n.links));
const shown = computed(() => {
  const s = q.value.trim().toLowerCase();
  return s ? used.value.filter((n) => `${n.name} ${n.links}`.toLowerCase().includes(s)) : used.value;
});
</script>

<template>
  <div>
    <PageHeader title="Cleanup" subtitle="Things on this server that look unused, so you can free the space.">
      <template #actions><RefreshButton :loading="loading" :updated-at="updatedAt" :disabled="!selected" @refresh="load" /></template>
    </PageHeader>
    <EmptyState v-if="loaded && !data" title="Nothing to show yet" message="This fills in after the first scan of the server." />

    <template v-else-if="data">
      <section class="sum">
        <template v-if="waiting.length">
          <p v-if="disk || memory" class="lead">
            Up to <template v-if="disk"><strong>{{ bytes(disk) }}</strong> of disk</template><template v-if="disk && memory"> and </template><template v-if="memory"><strong>{{ bytes(memory) }}</strong> of memory</template> could be freed
          </p>
          <p v-else class="lead">{{ waiting.length }} {{ waiting.length === 1 ? "thing" : "things" }} to look at</p>
          <p class="how">Go through the list. Mark what you need, and remove the rest yourself. Pulse only points; it never deletes anything.</p>
        </template>
        <template v-else>
          <p class="lead">Nothing to clean up</p>
          <p class="how">{{ needed.length ? "Everything flagged is something you said you need." : "Everything found on this server is running and in use." }}</p>
        </template>
      </section>

      <section v-for="g in groups" :key="g.id" class="group">
        <h2>{{ g.title }}</h2>
        <p class="sub">{{ g.text }}</p>
        <article v-for="i in g.items" :key="i.id" :class="{ open: open === i.id }">
          <div class="row">
            <button type="button" class="hit" :aria-expanded="open === i.id" @click="open = open === i.id ? '' : i.id">
              <span class="n"><b>{{ i.name }}</b><small>{{ i.why }}</small></span>
              <span class="gain">{{ gain(i) || "No space to gain" }}</span>
              <span class="sure" :class="i.sure"><i></i><i></i><i></i>{{ SURE[i.sure] }}</span>
              <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M4 6l4 4 4-4" /></svg>
            </button>
            <button type="button" class="keep" @click="keep(i.id, true)">I need this</button>
          </div>
          <div v-if="open === i.id" class="more">
            <div>
              <h3>What Pulse saw</h3>
              <ul><li v-for="e in [...new Set(i.findings.flatMap((f) => f.evidence))]" :key="e">{{ e }}</li></ul>
            </div>
            <div>
              <h3>Before you remove it</h3>
              <p v-for="f in i.findings" :key="f.id">{{ f.recommendation }}</p>
              <p class="go"><RouterLink :to="{ name: i.group === 'left' ? 'storage' : 'stack' }">{{ i.group === "left" ? "Open Storage" : "Open Stack" }}</RouterLink><RouterLink v-if="i.group !== 'left'" :to="{ name: 'logs' }">Read its logs</RouterLink></p>
            </div>
          </div>
        </article>
      </section>

      <details v-if="needed.length">
        <summary>Marked as needed <span>{{ needed.length }}</span></summary>
        <ul class="list">
          <li v-for="i in needed" :key="i.id"><b>{{ i.name }}</b><small>{{ i.why }}</small><button type="button" class="keep" @click="keep(i.id, false)">Undo</button></li>
        </ul>
      </details>
      <details v-if="used.length">
        <summary>In use, and by what <span>{{ used.length }}</span></summary>
        <SearchBox v-if="used.length > 8" v-model="q" class="find" placeholder="Find a service or site" label="Find a service or site" />
        <ul class="list">
          <li v-for="n in shown" :key="n.id"><b>{{ n.name }}</b><small>{{ n.links }}</small></li>
          <li v-if="!shown.length"><small>No match.</small></li>
        </ul>
      </details>
      <details>
        <summary>What Pulse cannot see</summary>
        <ul class="blind"><li v-for="l in data.limitations" :key="l">{{ l }}</li></ul>
      </details>
    </template>
  </div>
</template>

<style scoped>
p {
  margin: 0;
}
.sum {
  margin: 6px 0 38px;
}
.lead {
  max-width: 24ch;
  font-family: var(--pulse-font-display);
  font-size: clamp(26px, 4vw, 42px);
  font-weight: 500;
  line-height: 1.15;
  letter-spacing: -0.02em;
}
.lead strong {
  font-weight: 700;
  color: var(--pulse-accent);
}
.how,
.sub,
small {
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.how {
  max-width: 62ch;
  margin-top: 12px;
  line-height: 1.6;
}
.group {
  margin-bottom: 34px;
}
h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
}
.sub {
  margin: 2px 0 12px;
}
article {
  margin-bottom: 8px;
  border: 1px solid var(--pulse-border);
  border-radius: 14px;
  background: var(--pulse-solid);
}
.row {
  display: flex;
  align-items: center;
  padding-right: 14px;
}
.hit {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto 118px 16px;
  align-items: center;
  gap: 20px;
  flex: 1;
  min-width: 0;
  padding: 14px 16px;
  border: 0;
  border-radius: 14px;
  background: none;
  color: var(--pulse-text);
  font-size: 13.5px;
  text-align: left;
  cursor: pointer;
}
.n b {
  display: block;
  overflow-wrap: anywhere;
  font-size: 14.5px;
}
.gain {
  font-weight: 700;
}
.sure {
  display: flex;
  align-items: center;
  gap: 3px;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.sure i {
  width: 5px;
  height: 12px;
  border-radius: 2px;
  background: color-mix(in srgb, var(--pulse-text-muted) 28%, transparent);
}
.sure i:nth-child(3) {
  margin-right: 6px;
}
.sure i:first-child,
.medium i:nth-child(2),
.high i {
  background: var(--pulse-accent);
}
.hit svg {
  width: 16px;
  fill: none;
  stroke: var(--pulse-text-muted);
  stroke-width: 1.8;
  stroke-linecap: round;
  stroke-linejoin: round;
  transition: transform 0.2s;
}
.open .hit svg {
  transform: rotate(180deg);
}
.keep {
  flex-shrink: 0;
  height: 34px;
  padding: 0 13px;
  border: 1px solid var(--pulse-border);
  border-radius: 9px;
  background: transparent;
  color: var(--pulse-text);
  font-size: 12.5px;
  cursor: pointer;
}
.keep:hover {
  border-color: var(--pulse-text-muted);
}
.more {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr));
  gap: 18px 32px;
  padding: 4px 16px 18px;
  font-size: 13px;
  line-height: 1.6;
  color: var(--pulse-text-muted);
}
.more h3 {
  margin: 0 0 6px;
  font-size: 13.5px;
  color: var(--pulse-text);
}
.more ul,
.blind {
  margin: 0;
  padding-left: 17px;
  list-style: disc;
}
.more p + p {
  margin-top: 8px;
}
.go {
  display: flex;
  gap: 18px;
}
.go a {
  color: var(--pulse-accent);
}
details {
  border-top: 1px solid var(--pulse-border);
}
summary {
  padding: 16px 2px;
  font-size: 14.5px;
  font-weight: 700;
  cursor: pointer;
}
summary span {
  margin-left: 6px;
  font-weight: 400;
  color: var(--pulse-text-muted);
}
.find {
  max-width: 340px;
  margin-bottom: 8px;
}
.list {
  margin: 0 0 18px;
  padding: 0;
  list-style: none;
}
.list li {
  display: grid;
  grid-template-columns: minmax(0, 220px) minmax(0, 1fr) auto;
  align-items: center;
  gap: 4px 20px;
  padding: 9px 2px;
  font-size: 13.5px;
  overflow-wrap: anywhere;
}
.blind {
  max-width: 80ch;
  padding-bottom: 18px;
  font-size: 13px;
  line-height: 1.7;
  color: var(--pulse-text-muted);
}
@media (max-width: 760px) {
  .row {
    display: block;
    padding: 0 0 14px;
  }
  .hit {
    width: 100%;
    grid-template-columns: minmax(0, 1fr) 16px;
    gap: 8px 12px;
  }
  .hit svg {
    grid-area: 1 / 2;
  }
  .gain,
  .sure {
    grid-column: 1 / -1;
  }
  .row .keep {
    margin-left: 16px;
  }
  .list li {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .list small {
    grid-area: 2 / 1;
  }
}
</style>
