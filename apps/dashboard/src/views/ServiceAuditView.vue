<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import { RouterLink } from "vue-router";
import { useServersStore } from "@/stores/servers";
import { api } from "@/api/client";
import type { ServiceAuditResponse, ServiceNode } from "@/api/types";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import RefreshButton from "@/components/RefreshButton.vue";
import CommandBlock from "@/components/CommandBlock.vue";
import SideDrawer from "@/components/SideDrawer.vue";
import BubblePool from "@/components/cleanup/BubblePool.vue";
import { KINDS, type Item } from "@/components/cleanup/kinds";
import { bytes } from "@/lib/format";
import { adopt, pref } from "@/lib/prefs";

// Cleanup: what on this server looks unused, and what removing it would give
// back. These are leads, never verdicts, and Pulse removes nothing itself.
const { selected } = storeToRefs(useServersStore());
const data = ref<ServiceAuditResponse | null>(null);
const loading = ref(false);
const loaded = ref(false);
const updatedAt = ref<number | null>(null);
const open = ref("");
const only = ref("");
const count = ref(0); // the figure on screen, counting up to the real one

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
    open.value = only.value = "";
    recall();
    load();
  },
);

// Things the operator said they need, remembered per server.
const kept = pref<string[]>(() => `cleanup-keep:${selected.value?.id}`, [], Array.isArray);
function recall() {
  const id = selected.value?.id;
  if (id) adopt(`cleanup-keep:${id}`, `pulse-cleanup-keep-${id}`);
}
function keep(name: string, on: boolean) {
  kept.value = on ? [...kept.value, name] : kept.value.filter((k) => k !== name);
  open.value = "";
}

const nodes = computed(() => new Map((data.value?.nodes ?? []).map((n) => [n.id, n])));
const RANK = { low: 1, medium: 2, high: 3 } as const;
const SURE = { 1: "A hint", 2: "Likely", 3: "Certain" } as const;

// One service can be flagged for several reasons: show it once.
const items = computed<Item[]>(() => {
  const found = new Map<string, Item>();
  for (const f of data.value?.findings ?? []) {
    const k = KINDS.find((x) => x.of.includes(f.category)) ?? KINDS[2];
    const id = `${k.id}:${f.subject}`;
    const it = found.get(id);
    if (!it) {
      const node = nodes.value.get(f.subject);
      found.set(id, {
        id, name: f.subject_name, kind: k.id, tone: k.tone, icon: k.icon, sure: RANK[f.confidence],
        disk: f.reclaimable.disk_bytes, memory: f.reclaimable.memory_bytes, evidence: [...f.evidence], advice: f.recommendation,
        container: node?.placement === "container",
      });
      continue;
    }
    it.evidence.push(...f.evidence.filter((e) => !it.evidence.includes(e)));
    it.disk = Math.max(it.disk, f.reclaimable.disk_bytes);
    it.memory = Math.max(it.memory, f.reclaimable.memory_bytes);
    if (RANK[f.confidence] > it.sure) {
      it.sure = RANK[f.confidence];
      it.advice = f.recommendation;
    }
  }
  return [...found.values()].sort((a, b) => b.disk + b.memory - a.disk - a.memory);
});
const waiting = computed(() => items.value.filter((i) => !kept.value.includes(i.id)));
const needed = computed(() => items.value.filter((i) => kept.value.includes(i.id)));
const kinds = computed(() => KINDS.map((k) => ({ ...k, n: waiting.value.filter((i) => i.kind === k.id).length })).filter((k) => k.n));
const listed = computed(() => waiting.value.filter((i) => !only.value || i.kind === only.value));
const detail = computed(() => items.value.find((i) => i.id === open.value));
watch(kinds, (l) => !l.some((k) => k.id === only.value) && (only.value = ""));

// A pair of duplicates reports the size of both, so it is left out of the sum.
const sum = (k: "disk" | "memory") => waiting.value.filter((i) => i.kind !== "twice").reduce((s, i) => s + i[k], 0);
const disk = computed(() => sum("disk"));
const memory = computed(() => sum("memory"));
const main = computed(() => disk.value || memory.value);
const biggest = computed(() => Math.max(1, ...waiting.value.map((i) => i.disk + i.memory)));

let frame = 0;
watch(main, (to) => {
  cancelAnimationFrame(frame);
  const from = count.value;
  const start = performance.now();
  if (matchMedia("(prefers-reduced-motion: reduce)").matches || document.documentElement.classList.contains("reduce-motion")) {
    count.value = to;
    return;
  }
  const step = (t: number) => {
    const p = Math.min(1, (t - start) / 900);
    count.value = from + (to - from) * (1 - (1 - p) ** 4);
    if (p < 1) frame = requestAnimationFrame(step);
  };
  frame = requestAnimationFrame(step);
});
onBeforeUnmount(() => cancelAnimationFrame(frame));

// How to take a look, and how to remove it. Pulse never runs these.
const safe = (n: string) => /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/.test(n);
const commands = (i: Item) => {
  if (i.kind === "stopped" && i.container && safe(i.name)) return `docker logs --tail 20 ${i.name}\ndocker rm ${i.name}`;
  if (i.kind === "unused" && i.container && safe(i.name)) return `docker logs --tail 20 ${i.name}\ndocker stop ${i.name}`;
  if (i.kind === "left") return "docker volume ls --filter dangling=true";
  return "";
};

function links(n: ServiceNode): string {
  const peers = (n.peers ?? []).map((p) => nodes.value.get(p)?.name ?? p);
  return [...(n.inbound_routes ?? []), ...peers].join(", ");
}
const used = computed(() => (data.value?.nodes ?? []).map((n) => ({ id: n.id, name: n.name, links: links(n) })).filter((n) => n.links));
</script>

<template>
  <div>
    <PageHeader title="Cleanup">
      <template #actions><RefreshButton :loading="loading" :updated-at="updatedAt" :disabled="!selected" @refresh="load" /></template>
    </PageHeader>
    <EmptyState v-if="loaded && !data" title="Nothing to show yet" message="This fills in after the first scan of the server." />

    <template v-else-if="data">
      <section class="stage" :class="{ calm: !waiting.length }">
        <div class="lead">
          <template v-if="waiting.length">
            <strong v-if="main">{{ bytes(Math.round(count)) }}</strong>
            <strong v-else>{{ waiting.length }}</strong>
            <span>{{ main ? (disk ? "of disk to win back" : "of memory to win back") : waiting.length === 1 ? "thing to look at" : "things to look at" }}</span>
            <span v-if="disk && memory" class="plus">and {{ bytes(memory) }} of memory</span>
          </template>
          <template v-else>
            <svg class="done" viewBox="0 0 64 64" aria-hidden="true"><circle cx="32" cy="32" r="27" /><path d="M20 33l8.5 8.5L45 25" /></svg>
            <span class="big">All clean</span>
          </template>
        </div>
        <BubblePool v-if="waiting.length" class="pool" :items="waiting" :dim="only" @open="open = $event" />
      </section>

      <template v-if="waiting.length">
        <div class="kinds" role="group" aria-label="Show only">
          <button v-for="k in kinds" :key="k.id" type="button" :class="[`tone-${k.tone}`, { on: only === k.id }]" :aria-pressed="only === k.id" @click="only = only === k.id ? '' : k.id">
            <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="k.icon" /></svg>{{ k.label }}<b>{{ k.n }}</b>
          </button>
        </div>
        <TransitionGroup name="row" tag="ul" class="rows">
          <li v-for="i in listed" :key="i.id" :class="`tone-${i.tone}`">
            <button type="button" class="hit" @click="open = i.id">
              <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="i.icon" /></svg>
              <b>{{ i.name }}</b>
              <span class="bar" aria-hidden="true"><i :style="{ width: `${Math.max(i.disk + i.memory ? 1.5 : 0, ((i.disk + i.memory) / biggest) * 100)}%` }"></i></span>
              <span class="size">{{ i.disk + i.memory ? bytes(i.disk + i.memory) : "–" }}</span>
            </button>
            <button type="button" class="keep" :aria-label="`Keep ${i.name}`" @click="keep(i.id, true)">Keep</button>
          </li>
        </TransitionGroup>
      </template>

      <section v-if="needed.length" class="shelf">
        <h2>Keeping <span>{{ needed.length }}</span></h2>
        <div class="chips">
          <button v-for="i in needed" :key="i.id" type="button" :title="`Stop keeping ${i.name}`" :aria-label="`Stop keeping ${i.name}`" @click="keep(i.id, false)">
            {{ i.name }}<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M5 5l6 6M11 5l-6 6" /></svg>
          </button>
        </div>
      </section>
      <section v-if="used.length" class="shelf">
        <h2>In use <span>{{ used.length }}</span></h2>
        <div class="chips calm"><span v-for="n in used" :key="n.id" :title="`Used by ${n.links}`">{{ n.name }}</span></div>
      </section>
      <details class="blind">
        <summary>What this can miss</summary>
        <ul><li v-for="l in data.limitations" :key="l">{{ l }}</li></ul>
      </details>
    </template>

    <SideDrawer v-if="detail" :title="detail.name" @close="open = ''">
      <div class="sheet" :class="`tone-${detail.tone}`">
        <div class="facts">
          <span v-if="detail.disk"><b>{{ bytes(detail.disk) }}</b>disk</span>
          <span v-if="detail.memory"><b>{{ bytes(detail.memory) }}</b>memory</span>
          <span><b class="sure"><i v-for="n in 3" :key="n" :class="{ on: n <= detail.sure }"></i></b>{{ SURE[detail.sure] }}</span>
        </div>
        <ul class="saw"><li v-for="e in detail.evidence" :key="e">{{ e }}</li></ul>
        <CommandBlock v-if="commands(detail)" :title="detail.kind === 'left' ? 'Find it' : detail.kind === 'stopped' ? 'Look, then remove' : 'Look, then stop'" :code="commands(detail)" />
        <p>{{ detail.advice }}</p>
        <div class="do">
          <button type="button" class="yes" @click="keep(detail.id, !kept.includes(detail.id))">{{ kept.includes(detail.id) ? "Stop keeping it" : "Keep it" }}</button>
          <RouterLink :to="{ name: detail.kind === 'left' ? 'storage' : 'stack' }">{{ detail.kind === "left" ? "Open Storage" : "Open Stack" }}</RouterLink>
        </div>
      </div>
    </SideDrawer>
  </div>
</template>

<style scoped>
svg {
  fill: none;
  stroke: currentColor;
  stroke-width: 1.8;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.stage {
  display: grid;
  grid-template-columns: minmax(210px, 1fr) minmax(0, 2.6fr);
  align-items: center;
  gap: 20px;
  min-height: 300px;
  margin-bottom: 22px;
}
.stage.calm {
  grid-template-columns: 1fr;
  justify-items: center;
}
.lead {
  display: flex;
  flex-direction: column;
  font-family: var(--pulse-font-display);
}
.lead strong {
  font-size: clamp(46px, 6.4vw, 82px);
  font-weight: 700;
  line-height: 1;
  letter-spacing: -0.045em;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.lead span {
  margin-top: 8px;
  font-size: 17px;
  color: var(--pulse-text-muted);
}
.lead .plus {
  margin-top: 2px;
}
.done {
  width: 92px;
  align-self: center;
  stroke: var(--pulse-healthy);
  stroke-width: 3;
}
.done path {
  stroke-dasharray: 40;
  animation: draw 0.7s 0.2s cubic-bezier(0.22, 1, 0.36, 1) backwards;
}
@keyframes draw {
  from { stroke-dashoffset: 40; }
}
.lead .big {
  font-size: 30px;
  font-weight: 700;
  color: var(--pulse-text);
}
.kinds {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 12px;
}
.kinds button {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 38px;
  padding: 0 15px 0 11px;
  border: 1px solid var(--pulse-border);
  border-radius: 19px;
  background: var(--pulse-solid);
  color: var(--pulse-text);
  font-size: 13.5px;
  cursor: pointer;
  transition: border-color 0.2s, background 0.2s;
}
.kinds button:hover,
.kinds .on {
  border-color: var(--tone);
}
.kinds .on {
  background: color-mix(in srgb, var(--tone) 16%, var(--pulse-solid));
}
.kinds svg,
.hit svg {
  width: 20px;
  flex-shrink: 0;
  stroke: var(--tone);
}
.kinds b {
  color: var(--pulse-text-muted);
}
.rows {
  position: relative;
  margin: 0 0 36px;
  padding: 0;
  list-style: none;
}
.rows li {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  border-radius: 13px;
  transition: background 0.15s;
}
.rows li:hover {
  background: var(--pulse-surface);
}
.hit {
  display: grid;
  grid-template-columns: 20px minmax(0, 1.1fr) minmax(0, 1.5fr) 78px;
  align-items: center;
  gap: 14px;
  flex: 1;
  min-width: 0;
  height: 50px;
  padding: 0 0 0 11px;
  border: 0;
  border-radius: 13px;
  background: none;
  color: var(--pulse-text);
  font-size: 14px;
  text-align: left;
  cursor: pointer;
}
.hit b {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.bar {
  height: 8px;
  overflow: hidden;
  border-radius: 4px;
  background: color-mix(in srgb, var(--tone) 13%, transparent);
}
.bar i {
  display: block;
  height: 100%;
  border-radius: 4px;
  background: var(--tone);
  transition: width 0.7s cubic-bezier(0.22, 1, 0.36, 1);
}
.size {
  font-weight: 700;
  text-align: right;
  font-variant-numeric: tabular-nums;
}
.keep {
  height: 34px;
  margin-right: 9px;
  padding: 0 14px;
  border: 1px solid var(--pulse-border);
  border-radius: 17px;
  background: transparent;
  color: var(--pulse-text);
  font-size: 13px;
  cursor: pointer;
}
.keep:hover {
  border-color: var(--pulse-healthy);
  color: var(--pulse-healthy);
}
.row-move,
.row-enter-active {
  transition: transform 0.4s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.25s;
}
.row-leave-active {
  position: absolute;
  transition: transform 0.3s ease-in, opacity 0.25s;
}
.row-enter-from {
  opacity: 0;
}
.row-leave-to {
  opacity: 0;
  transform: translateX(50px);
}
.shelf {
  margin-bottom: 26px;
}
h2 {
  margin: 0 0 10px;
  font-size: 15px;
  font-weight: 700;
}
h2 span {
  font-weight: 400;
  color: var(--pulse-text-muted);
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.chips > * {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
  height: 30px;
  padding: 0 12px;
  border: 1px solid var(--pulse-border);
  border-radius: 15px;
  background: var(--pulse-solid);
  color: var(--pulse-text);
  font-size: 12.5px;
}
.chips button {
  cursor: pointer;
}
.chips button:hover {
  border-color: var(--pulse-text-muted);
}
.chips svg {
  width: 14px;
}
.calm > span {
  display: block;
  line-height: 28px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  border-color: transparent;
  background: var(--pulse-surface);
  color: var(--pulse-text-muted);
}
.blind {
  font-size: 13px;
  line-height: 1.7;
  color: var(--pulse-text-muted);
}
.blind summary {
  width: fit-content;
  padding: 8px 0;
  cursor: pointer;
}
.blind ul {
  max-width: 80ch;
  margin: 0;
  padding-left: 17px;
  list-style: disc;
}
.sheet {
  display: grid;
  gap: 20px;
  font-size: 13.5px;
  line-height: 1.6;
}
.facts {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 30px;
  color: var(--pulse-text-muted);
}
.facts b {
  display: flex;
  align-items: center;
  height: 36px;
  font-family: var(--pulse-font-display);
  font-size: 27px;
  letter-spacing: -0.02em;
  color: var(--pulse-text);
}
.sure {
  gap: 4px;
}
.sure i {
  width: 9px;
  height: 22px;
  border-radius: 4px;
  background: color-mix(in srgb, var(--tone) 22%, transparent);
}
.sure .on {
  background: var(--tone);
}
.saw {
  display: grid;
  gap: 7px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.saw li {
  padding-left: 13px;
  border-left: 3px solid var(--tone);
}
.sheet p {
  margin: 0;
  color: var(--pulse-text-muted);
}
.do {
  display: flex;
  align-items: center;
  gap: 18px;
}
.yes {
  height: 42px;
  padding: 0 22px;
  border: 0;
  border-radius: 21px;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-size: 14px;
  font-weight: 700;
  cursor: pointer;
}
.do a:hover {
  color: var(--pulse-accent);
}
@media (max-width: 760px) {
  .stage {
    grid-template-columns: 1fr;
    gap: 6px;
  }
  .lead {
    align-items: center;
    text-align: center;
  }
  .hit {
    grid-template-columns: 20px minmax(0, 1fr) auto;
    gap: 2px 12px;
    height: 58px;
  }
  .hit svg {
    grid-row: 1 / 3;
  }
  .bar {
    grid-area: 2 / 2 / 3 / 4;
    height: 5px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .done path {
    animation: none;
  }
  .row-move,
  .row-enter-active,
  .row-leave-active,
  .bar i {
    transition: none;
  }
}
</style>
