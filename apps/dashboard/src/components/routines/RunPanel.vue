<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { api, ApiError } from "@/api/client";
import type { RoutineRun, RunStep } from "@/api/types";
import { clock, errorText, lasted, STATUS_TEXT, statusColor } from "@/lib/runs";
import StepMark from "./StepMark.vue";

// One run, live: its steps as a timeline, with the log of the step that is
// running open below it. Also how a finished run is read back.
const props = defineProps<{ runId: string; server: string; canRepeat: boolean }>();
const emit = defineEmits<{ (e: "close"): void; (e: "again", routineId: string): void; (e: "finished"): void }>();

const POLL = 700;
const MAX_LINES = 1500;

const run = ref<RoutineRun | null>(null);
const logs = ref<string[]>([]);
const opened = ref<number | null>(null); // null: follow the running step
const problem = ref("");
const stopping = ref(false);
const copied = ref(false);
const now = ref(Date.now());
const live = ref(false); // seen while it was running, so its end is news

const running = computed(() => run.value?.status === "running");
const doneCount = computed(() => run.value?.steps.filter((s) => s.status === "success").length ?? 0);
// The step worth reading: the running one, else the one that went wrong, else
// the last.
const current = computed(() => {
  const steps = run.value?.steps ?? [];
  const i = steps.findIndex((s) => !["success", "pending", "skipped"].includes(s.status));
  return i >= 0 ? i : steps.length - 1;
});
const shown = computed(() => opened.value ?? current.value);

let timer: number | undefined;
let ticker: number | undefined;
let have = { step: 0, to: 0 };

function take(next: RoutineRun) {
  next.steps.forEach((s, i) => {
    if (s.output === undefined) return;
    // `from` past the start of what is kept means it continues what we have.
    logs.value[i] = i === have.step && have.to > 0 && s.from === have.to ? (logs.value[i] ?? "") + s.output : s.output;
  });
  const at = next.steps.reduce((acc, s, i) => (s.started_at ? i : acc), 0);
  have = { step: at, to: next.steps[at]?.to ?? 0 };
  const was = run.value?.status;
  run.value = next;
  if (next.status === "running") live.value = true;
  else if (was === "running") emit("finished");
}
async function poll() {
  clearTimeout(timer);
  const id = props.runId;
  try {
    const next = await api.routineRun(id, have.step, have.to);
    if (id !== props.runId) return;
    take(next);
    problem.value = "";
  } catch (e) {
    if (id !== props.runId) return;
    if (e instanceof ApiError && e.status === 404) {
      problem.value = "This run is no longer in the history.";
      return;
    }
    // Pulse itself may be restarting, for example because this routine
    // redeploys it. The commands carry on meanwhile.
    problem.value = "Waiting for Pulse to answer. The routine keeps running on the server.";
    timer = window.setTimeout(poll, 2500);
    return;
  }
  if (run.value?.status === "running") timer = window.setTimeout(poll, POLL);
}
watch(
  () => props.runId,
  () => {
    run.value = null;
    logs.value = [];
    opened.value = null;
    stopping.value = false;
    live.value = false;
    have = { step: 0, to: 0 };
    void poll();
  },
);

async function stop() {
  if (!run.value || stopping.value) return;
  stopping.value = true;
  try {
    await api.stopRun(run.value.id);
  } catch (e) {
    stopping.value = false;
    problem.value = errorText(e, "Could not stop it.");
  }
}

function toggle(i: number) {
  opened.value = shown.value === i ? -1 : i === current.value && running.value ? null : i;
}
const lines = computed(() => {
  const all = (logs.value[shown.value] ?? "").replace(/\n$/, "").split("\n");
  const first = Math.max(0, all.length - MAX_LINES);
  return { first, list: all.slice(first), empty: !logs.value[shown.value] };
});
function quiet(s: RunStep) {
  if (s.status === "pending") return "Waiting for the steps before it.";
  if (s.status === "skipped") return "Not run, because the routine ended before it.";
  return s.status === "running" ? "No output yet." : "This step printed nothing.";
}
async function copyLog() {
  try {
    await navigator.clipboard.writeText(logs.value[shown.value] ?? "");
    copied.value = true;
    setTimeout(() => (copied.value = false), 1500);
  } catch {
    problem.value = "Your browser did not allow copying.";
  }
}

// Stay at the newest line unless the reader scrolled up.
const logEl = ref<HTMLElement[] | null>(null);
let pinned = true;
const box = () => logEl.value?.[0];
function onScroll() {
  const el = box();
  if (el) pinned = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
}
watch(shown, () => (pinned = true));
watch([lines, shown], async () => {
  await nextTick();
  const el = box();
  if (el && pinned) el.scrollTop = el.scrollHeight;
});

const panel = ref<HTMLElement | null>(null);
let opener: HTMLElement | null = null;
function onKey(e: KeyboardEvent) {
  if (e.key === "Escape") emit("close");
  if (e.key !== "Tab" || !panel.value) return;
  const items = [...panel.value.querySelectorAll<HTMLElement>("button:not(:disabled), [tabindex='0']")];
  const [first, last] = [items[0], items[items.length - 1]];
  if (e.shiftKey && (document.activeElement === first || document.activeElement === panel.value)) {
    e.preventDefault();
    last?.focus();
  } else if (!e.shiftKey && document.activeElement === last) {
    e.preventDefault();
    first?.focus();
  }
}
onMounted(() => {
  opener = document.activeElement as HTMLElement | null;
  window.addEventListener("keydown", onKey);
  ticker = window.setInterval(() => (now.value = Date.now()), 250);
  void nextTick(() => panel.value?.focus());
  void poll();
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKey);
  clearInterval(ticker);
  clearTimeout(timer);
  opener?.focus?.();
});
</script>

<template>
  <Teleport to="body">
    <div class="veil" @click.self="emit('close')">
      <section ref="panel" class="run" :class="[run?.status, { live }]" role="dialog" aria-modal="true" :aria-label="run?.name ?? 'Run'" tabindex="-1" :style="{ '--c': statusColor(run?.status ?? 'pending') }">
        <header>
          <StepMark :status="run?.status ?? 'pending'" :size="44" class="big" />
          <div class="who">
            <h2>{{ run?.name ?? "Loading…" }}</h2>
            <p v-if="run" role="status">
              <b>{{ stopping && running ? "Stopping…" : STATUS_TEXT[run.status] }}</b>
              <span>{{ server }}</span>
              <span>{{ run.source === "telegram" ? "from Telegram" : "from the dashboard" }}</span>
            </p>
          </div>
          <time v-if="run" class="clock">{{ clock(lasted(run, now)) }}</time>
          <button type="button" class="x" aria-label="Close" @click="emit('close')">
            <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18" /></svg>
          </button>
        </header>

        <div v-if="run" class="rail" role="progressbar" :aria-valuenow="doneCount" aria-valuemin="0" :aria-valuemax="run.steps.length" aria-label="Steps done">
          <i v-for="(s, i) in run.steps" :key="i" :class="s.status" :style="{ '--s': statusColor(s.status) }"></i>
        </div>

        <p v-if="problem" class="note" role="alert">{{ problem }}</p>
        <p v-else-if="run?.error" class="note bad">{{ run.error }}</p>

        <ol v-if="run" class="steps">
          <li v-for="(s, i) in run.steps" :key="i" :class="[s.status, { open: shown === i }]" :style="{ '--s': statusColor(s.status) }">
            <button type="button" class="step" :aria-expanded="shown === i" @click="toggle(i)">
              <StepMark :key="s.status" :status="s.status" />
              <span class="name">{{ s.name }}</span>
              <span v-if="s.exit_code" class="exit">exit {{ s.exit_code }}</span>
              <time v-if="s.started_at">{{ clock(lasted(s, now)) }}</time>
              <svg class="chev" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m9 6 6 6-6 6" /></svg>
            </button>
            <div v-if="shown === i" class="term">
              <div class="bar">
                <code>{{ s.run.split("\n")[0] }}{{ s.run.includes("\n") ? " …" : "" }}</code>
                <button v-if="!lines.empty" type="button" @click="copyLog">{{ copied ? "Copied" : "Copy" }}</button>
              </div>
              <div ref="logEl" class="log" tabindex="0" role="log" aria-live="off" :aria-label="`Output of ${s.name}`" @scroll="onScroll">
                <p v-if="lines.empty" class="quiet">{{ quiet(s) }}</p>
                <template v-else>
                  <p v-if="s.dropped || lines.first" class="quiet">Earlier output is not shown.</p>
                  <div v-for="(l, n) in lines.list" :key="lines.first + n">{{ l || " " }}</div>
                </template>
                <span v-if="s.status === 'running'" class="caret"></span>
              </div>
            </div>
          </li>
        </ol>

        <footer v-if="run">
          <p v-if="running">You can close this. It keeps running on the server.</p>
          <p v-else>Started by {{ run.actor || "someone" }}, {{ new Date(run.started_at).toLocaleString() }}</p>
          <button v-if="running && !run.routine_id.startsWith('pulse-update:')" type="button" class="btn btn-danger" :disabled="stopping" @click="stop">{{ stopping ? "Stopping…" : "Stop" }}</button>
          <template v-if="!running">
            <button v-if="canRepeat" type="button" class="btn btn-glass" @click="emit('again', run.routine_id)">Run again</button>
            <button type="button" class="btn btn-primary" @click="emit('close')">Close</button>
          </template>
        </footer>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.veil {
  position: fixed;
  inset: 0;
  z-index: 80;
  display: grid;
  place-items: center;
  padding: 24px;
  background: rgba(3, 4, 6, 0.6);
  animation: fade 0.16s ease;
}
.run {
  position: relative;
  display: flex;
  flex-direction: column;
  width: min(860px, 100%);
  max-height: min(820px, 100%);
  overflow: hidden;
  border: 1px solid var(--pulse-border);
  border-radius: 20px;
  background: var(--pulse-solid);
  color: var(--pulse-text);
  outline: none;
  animation: rise 0.28s cubic-bezier(0.2, 0.8, 0.2, 1);
}
/* The result washes over the panel once. */
.run.live:not(.running)::before {
  content: "";
  position: absolute;
  inset: 0;
  background: radial-gradient(circle at 44px 46px, color-mix(in srgb, var(--c) 34%, transparent), transparent 62%);
  animation: wash 1.3s ease-out forwards;
  pointer-events: none;
}
header {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 20px 20px 16px;
}
.who {
  flex: 1;
  min-width: 0;
}
h2 {
  margin: 0;
  font-size: 19px;
  font-weight: 700;
  overflow-wrap: anywhere;
}
.who p {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 12px;
  margin: 3px 0 0;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.who b {
  color: var(--c);
}
.clock {
  font-size: 22px;
  font-variant-numeric: tabular-nums;
}
.x {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  border: 0;
  border-radius: 10px;
  background: var(--pulse-surface-2);
  color: var(--pulse-text);
  cursor: pointer;
}
.rail {
  display: flex;
  gap: 4px;
  padding: 0 20px;
}
.rail i {
  position: relative;
  flex: 1;
  height: 4px;
  overflow: hidden;
  border-radius: 2px;
  background: color-mix(in srgb, var(--pulse-text-muted) 22%, transparent);
}
.rail i::after {
  content: "";
  position: absolute;
  inset: 0;
  border-radius: 2px;
  background: var(--s);
  transform: scaleX(0);
  transform-origin: left;
  transition: transform 0.5s cubic-bezier(0.2, 0.8, 0.2, 1);
}
.rail i:not(.pending):not(.skipped):not(.running)::after {
  transform: none;
}
.rail i.running::after {
  width: 40%;
  transform: none;
  animation: glide 1.4s ease-in-out infinite;
}
.note {
  margin: 14px 20px 0;
  padding: 10px 14px;
  border-radius: 10px;
  background: color-mix(in srgb, var(--pulse-degraded) 12%, transparent);
  font-size: 13px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.note.bad {
  background: color-mix(in srgb, var(--c) 12%, transparent);
}
.steps {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 12px 20px 8px;
  overflow-y: auto;
  overscroll-behavior: contain;
  list-style: none;
}
.steps li {
  position: relative;
  padding-left: 0;
}
/* The line from one step to the next fills as the run moves on. */
.steps li:not(:last-child)::before,
.steps li:not(:last-child)::after {
  content: "";
  position: absolute;
  left: 11px;
  top: 38px;
  bottom: -8px;
  width: 2px;
  border-radius: 1px;
  background: color-mix(in srgb, var(--pulse-text-muted) 22%, transparent);
}
.steps li:not(:last-child)::after {
  background: var(--s);
  transform: scaleY(0);
  transform-origin: top;
  transition: transform 0.5s ease;
}
.steps li.success:not(:last-child)::after {
  transform: none;
}
.step {
  display: flex;
  align-items: center;
  gap: 14px;
  width: 100%;
  min-height: 46px;
  padding: 6px 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  font-size: 14px;
  text-align: left;
  cursor: pointer;
}
.name {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
li.pending .name,
li.skipped .name {
  color: var(--pulse-text-muted);
}
li.running .name {
  font-weight: 700;
}
.exit {
  padding: 2px 8px;
  border-radius: 6px;
  background: color-mix(in srgb, var(--s) 14%, transparent);
  color: var(--s);
  font-size: 12px;
  white-space: nowrap;
}
.step time {
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  color: var(--pulse-text-muted);
}
.chev {
  flex-shrink: 0;
  color: var(--pulse-text-muted);
  transition: transform 0.2s;
}
.open .chev {
  transform: rotate(90deg);
}
.term {
  margin: 2px 0 12px 38px;
  overflow: hidden;
  border: 1px solid var(--pulse-border);
  border-radius: 12px;
  background: var(--pulse-bg);
  animation: unfold 0.24s ease;
}
.bar {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 36px;
  padding: 0 6px 0 14px;
  border-bottom: 1px solid var(--pulse-border);
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.bar code {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.bar button {
  padding: 6px 10px;
  border: 0;
  border-radius: 7px;
  background: none;
  color: var(--pulse-text);
  font: inherit;
  cursor: pointer;
}
.bar button:hover {
  background: var(--pulse-surface-2);
}
.log {
  max-height: 340px;
  min-height: 84px;
  padding: 12px 14px;
  overflow-y: auto;
  overscroll-behavior: contain;
  font-size: 12.5px;
  line-height: 1.6;
  font-variant-ligatures: none; /* show what was printed, not "==>" as an arrow */
}
.log div {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
/* Only lines that arrive while watching move; a finished log just appears. */
.running .log div {
  animation: line 0.25s ease-out;
}
.quiet {
  margin: 0;
  color: var(--pulse-text-muted);
}
.caret {
  display: inline-block;
  width: 8px;
  height: 15px;
  margin-top: 3px;
  background: var(--s);
  animation: blink 1.1s steps(1) infinite;
}
footer {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 14px 20px calc(14px + env(safe-area-inset-bottom));
  border-top: 1px solid var(--pulse-border);
}
footer p {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
  overflow-wrap: anywhere;
}
footer .btn {
  flex-shrink: 0;
}
:root.light .btn-danger {
  color: var(--pulse-down);
}
@keyframes fade {
  from {
    opacity: 0;
  }
}
@keyframes rise {
  from {
    transform: translateY(24px) scale(0.985);
    opacity: 0;
  }
}
@keyframes wash {
  from {
    opacity: 1;
    transform: scale(0.6);
    transform-origin: 44px 46px;
  }
  to {
    opacity: 0.35;
    transform-origin: 44px 46px;
  }
}
@keyframes glide {
  from {
    transform: translateX(-100%);
  }
  to {
    transform: translateX(250%);
  }
}
@keyframes unfold {
  from {
    opacity: 0;
    transform: translateY(-6px);
  }
}
@keyframes line {
  from {
    opacity: 0;
    transform: translateX(-6px);
  }
}
@keyframes blink {
  50% {
    opacity: 0;
  }
}
@media (max-width: 640px) {
  .veil {
    place-items: end stretch;
    padding: 0;
  }
  .run {
    height: 94dvh;
    max-height: none;
    border-width: 1px 0 0;
    border-radius: 20px 20px 0 0;
  }
  header {
    gap: 12px;
    padding: 16px 14px 14px;
  }
  .rail {
    padding: 0 14px;
  }
  .steps {
    padding: 10px 14px 8px;
  }
  .note {
    margin: 12px 14px 0;
  }
  .big {
    width: 36px;
    height: 36px;
  }
  .clock {
    font-size: 17px;
  }
  .term {
    margin-left: 0;
    position: relative;
    z-index: 1;
  }
  .log {
    max-height: 46dvh;
  }
  footer {
    flex-wrap: wrap;
    padding: 12px 14px calc(12px + env(safe-area-inset-bottom));
  }
  footer p {
    flex-basis: 100%;
  }
  footer .btn {
    flex: 1;
    justify-content: center;
    min-height: 44px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .veil,
  .run,
  .term,
  .caret,
  .running .log div,
  .rail i::after,
  .run.live:not(.running)::before {
    animation: none !important;
  }
}
</style>
