<script setup lang="ts">
import { ref, watch, computed, onMounted, onBeforeUnmount, nextTick } from "vue";
import { storeToRefs } from "pinia";
import { useServersStore } from "@/stores/servers";
import { api } from "@/api/client";
import type { LogEntry, LogsResponse } from "@/api/types";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import CustomSelect from "@/components/CustomSelect.vue";
import { choice } from "@/lib/prefs";
import { calm } from "@/lib/theme";

const servers = useServersStore();
const { selected } = storeToRefs(servers);

const sources = ref<string[]>([]);
const source = ref("");
const q = ref("");
const RANGES = ["1h", "6h", "24h", "7d", "30d"] as const;
const range = choice<string>("logs-range", RANGES);
const rangeOptions = RANGES.map((r) => ({ value: r, label: `Last ${r}` }));
const truncated = ref(false);
const entries = ref<LogEntry[]>([]);
const live = ref(true);
const loading = ref(false);
const copied = ref(false);
const sourceOptions = computed(() => [
  { value: "", label: "All containers" },
  ...sources.value.map((s) => ({ value: s, label: s })),
]);
const logEl = ref<HTMLElement | null>(null);
let poll: number | undefined;
let searchTimer: number | undefined;

// Newer logs that wait until the reader is done with the ones on screen.
const waiting = ref<LogsResponse | null>(null);
const fresh = ref(0);
let latest = 0;

async function scrollToBottom(behavior: ScrollBehavior = "instant") {
  await nextTick();
  logEl.value?.scrollTo({ top: logEl.value.scrollHeight, behavior });
}
function atBottom() {
  const el = logEl.value;
  return !el || el.scrollHeight - el.scrollTop - el.clientHeight < 40;
}
/** Scrolled up, or selecting text: new lines must not move what is on screen. */
function reading() {
  const picked = getSelection();
  return !atBottom() || (!!picked && !picked.isCollapsed && !!logEl.value?.contains(picked.anchorNode));
}
function put(resp: LogsResponse) {
  entries.value = resp.entries ?? [];
  truncated.value = !!resp.truncated;
  waiting.value = null;
}
const lineKey = (e: LogEntry) => `${e.time}|${e.source}|${e.message}`;
function hold(resp: LogsResponse) {
  const seen = new Set(entries.value.map(lineKey));
  fresh.value = (resp.entries ?? []).filter((e) => !seen.has(lineKey(e))).length;
  waiting.value = fresh.value ? resp : null;
}
function showNewest() {
  if (waiting.value) put(waiting.value);
  logEl.value?.focus({ preventScroll: true });
  void scrollToBottom(calm() ? "instant" : "smooth");
}
function onScroll() {
  if (!waiting.value || reading()) return;
  put(waiting.value);
  void scrollToBottom();
}

/** `background` is the live refresh: it never takes the reader away from what they look at. */
async function load(background = false) {
  if (!selected.value || (background && loading.value)) return;
  const mine = ++latest;
  loading.value = true;
  try {
    const resp = await api.logs(selected.value.id, source.value, q.value, range.value);
    if (mine !== latest) return;
    sources.value = resp.sources ?? [];
    if (background && entries.value.length && reading()) return hold(resp);
    put(resp);
    if (live.value) await scrollToBottom();
  } catch {
    // One failed refresh is no reason to clear the screen.
    if (mine === latest && !background) put({ sources: sources.value, entries: [] });
  } finally {
    if (mine === latest) loading.value = false;
  }
}

function setupPoll() {
  if (poll) {
    clearInterval(poll);
    poll = undefined;
  }
  if (live.value) poll = window.setInterval(() => load(true), 4000);
}
function toggleLive() {
  live.value = !live.value;
  setupPoll();
  if (live.value) load();
}

function fmtTime(t: string) {
  if (!t) return "";
  const d = new Date(t);
  if (isNaN(d.getTime())) return t;
  return d.toDateString() === new Date().toDateString() ? d.toLocaleTimeString() : d.toLocaleString();
}

const asText = computed(() => entries.value.map((e) => `${e.time} [${e.source}] ${e.message}`).join("\n"));
function copy() {
  navigator.clipboard?.writeText(asText.value).then(() => {
    copied.value = true;
    setTimeout(() => (copied.value = false), 1500);
  });
}
function exportLogs() {
  const blob = new Blob([asText.value], { type: "text/plain;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `pulse-logs-${source.value || "all"}-${new Date().toISOString().replace(/[:.]/g, "-")}.log`;
  a.click();
  URL.revokeObjectURL(url);
}

onMounted(() => {
  load();
  setupPoll();
});
onBeforeUnmount(() => {
  if (poll) clearInterval(poll);
});
watch([() => selected.value?.id, source, range], () => load());
watch(q, () => {
  if (searchTimer) clearTimeout(searchTimer);
  searchTimer = window.setTimeout(() => load(), 300);
});
</script>

<template>
  <div>
    <PageHeader title="Logs" />
    <EmptyState v-if="!selected" title="No server selected" />
    <template v-else>
      <div class="controls">
        <CustomSelect v-model="source" :options="sourceOptions" min-width="180px" />
        <CustomSelect v-model="range" :options="rangeOptions" min-width="120px" />
        <input v-model="q" class="ctl search" placeholder="Filter…" spellcheck="false" />
        <button class="ctl live" :class="{ on: live }" @click="toggleLive">
          <span class="live-dot" :class="{ on: live }"></span>
          {{ live ? "Live" : "Paused" }}
        </button>
        <div class="spacer"></div>
        <button class="ctl" :disabled="entries.length === 0" @click="copy">{{ copied ? "Copied" : "Copy" }}</button>
        <button class="ctl" :disabled="entries.length === 0" @click="exportLogs">Export</button>
      </div>

      <p v-if="truncated" class="trunc">Showing the newest 2000 lines — narrow the range or filter to see older ones.</p>
      <div class="screen">
        <div ref="logEl" class="term" tabindex="0" role="region" aria-label="Log lines" @scroll.passive="onScroll">
          <div v-if="entries.length === 0" class="term-empty">
            {{ loading ? "Loading…" : "No logs yet — the agent ships container logs every ~20s." }}
          </div>
          <div v-for="(e, i) in entries" :key="i" class="line" :class="{ err: e.stream === 'stderr' }">
            <span class="ts">{{ fmtTime(e.time) }}</span>
            <span v-if="!source" class="src">{{ e.source }}</span>
            <span class="msg">{{ e.message }}</span>
          </div>
        </div>
        <Transition name="fresh">
          <button v-if="waiting" class="fresh" type="button" @click="showNewest">
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M6 13l6 6 6-6" /></svg>
            {{ fresh.toLocaleString() }} new {{ fresh === 1 ? "line" : "lines" }}
          </button>
        </Transition>
      </div>
    </template>
  </div>
</template>

<style scoped>
.controls {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
  flex-wrap: wrap;
}
.ctl {
  background: var(--pulse-solid-2);
  border: 1px solid var(--pulse-border);
  color: var(--pulse-text);
  border-radius: 10px;
  padding: 7px 12px;
  font-size: 13px;
  font-family: var(--pulse-font-mono);
  cursor: pointer;
}
.ctl:disabled {
  opacity: 0.5;
  cursor: default;
}
.search {
  min-width: 160px;
  flex: 1 1 160px;
  cursor: text;
}
.trunc {
  font-size: 11px;
  font-family: var(--pulse-font-mono);
  color: var(--pulse-text-muted);
  margin: 0 0 8px;
}
.live {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}
.live.on {
  border-color: rgba(199, 245, 66, 0.4);
  color: var(--pulse-accent);
}
.live-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--pulse-text-muted);
}
.live-dot.on {
  background: var(--pulse-accent);
  box-shadow: 0 0 8px var(--pulse-accent);
  animation: pulse-dot 1.6s ease-in-out infinite;
}
.spacer {
  flex: 1;
}
.term {
  height: 62vh;
  height: 62dvh;
  overflow-y: auto;
  border-radius: 14px;
  background: var(--pulse-solid);
  border: 1px solid var(--pulse-border);
  padding: 12px 14px;
  font-family: var(--pulse-font-mono);
  font-size: 12.5px;
  line-height: 1.55;
}
.term:focus-visible {
  outline: 2px solid var(--pulse-accent);
  outline-offset: 2px;
}
.screen {
  position: relative;
}
.fresh {
  position: absolute;
  bottom: 16px;
  left: 50%;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 40px;
  padding: 0 18px 0 14px;
  border: 0;
  border-radius: 20px;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  box-shadow: 0 8px 28px rgba(0, 0, 0, 0.35);
  font: 700 13.5px var(--pulse-font-display);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  cursor: pointer;
  transform: translateX(-50%);
}
.fresh svg {
  width: 17px;
  height: 17px;
  fill: none;
  stroke: currentColor;
  stroke-width: 2.4;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.fresh:active {
  transform: translateX(-50%) scale(0.97);
}
.fresh:focus-visible {
  outline: 2px solid var(--pulse-text);
  outline-offset: 2px;
}
.fresh-enter-active {
  transition: opacity 0.2s, transform 0.25s cubic-bezier(0.23, 1, 0.32, 1);
}
.fresh-leave-active {
  transition: opacity 0.12s;
}
.fresh-enter-from {
  opacity: 0;
  transform: translateX(-50%) translateY(12px);
}
.fresh-leave-to {
  opacity: 0;
}
@media (prefers-reduced-motion: reduce) {
  .fresh-enter-from { transform: translateX(-50%); }
}
.term-empty {
  color: var(--pulse-text-muted);
  padding: 20px 4px;
}
.line {
  display: flex;
  gap: 10px;
  white-space: pre-wrap;
  word-break: break-word;
  padding: 1px 0;
}
.line.err .msg {
  color: #fca5a5;
}
.ts {
  color: var(--pulse-text-muted);
  flex-shrink: 0;
  opacity: 0.7;
}
.src {
  color: var(--pulse-accent);
  flex-shrink: 0;
  opacity: 0.85;
}
.msg {
  color: var(--pulse-text);
  flex: 1;
}

@media (max-width: 640px) {
  .ctl {
    padding: 6px 10px;
    font-size: 12px;
  }
  .term {
    padding: 10px;
    font-size: 11px;
  }
  .line {
    flex-wrap: wrap;
    gap: 2px 8px;
  }
  .msg {
    flex-basis: 100%;
  }
  .spacer {
    display: none;
  }
}
</style>
