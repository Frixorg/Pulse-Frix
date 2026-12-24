<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import { useServersStore } from "@/stores/servers";
import { api } from "@/api/client";
import type { ScanState, SecurityAudit, SecurityFinding } from "@/api/types";
import { serverName } from "@/lib/servers";
import { pref } from "@/lib/prefs";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import SideDrawer from "@/components/SideDrawer.vue";
import CommandBlock from "@/components/CommandBlock.vue";
import RiskRadar from "@/components/security/RiskRadar.vue";
import { LEVELS, levelOf, markOf, scoreOf } from "@/components/security/levels";

const { selected } = storeToRefs(useServersStore());

const audit = ref<SecurityAudit | null>(null);
const scan = ref<ScanState | null>(null);
const loaded = ref(false);
const starting = ref(false);
const trouble = ref("");
const area = ref("");
const level = ref("");
const open = ref("");
const step = ref<"fix" | "about">("fix");
let timer: number | undefined;

const running = computed(() => scan.value?.status === "queued" || scan.value?.status === "running");
const busy = computed(() => starting.value || running.value);

async function load() {
  clearTimeout(timer);
  const id = selected.value?.id;
  audit.value = scan.value = null;
  loaded.value = starting.value = false;
  open.value = area.value = level.value = trouble.value = "";
  if (!id) return;
  try {
    const a = await api.security(id);
    if (id !== selected.value?.id) return;
    audit.value = a;
    scan.value = a.latest ?? null;
    if (running.value) follow(id, scan.value!.id);
  } catch {
    // Nothing to show yet; the empty state says so.
  } finally {
    if (id === selected.value?.id) loaded.value = true;
  }
}
onMounted(load);
watch(() => selected.value?.id, load);

async function start() {
  const id = selected.value?.id;
  if (!id || busy.value) return;
  starting.value = true;
  open.value = trouble.value = "";
  try {
    const { scan_id } = await api.startSecurityScan(id, { mode: "full" });
    if (id === selected.value?.id) await follow(id, scan_id);
  } catch {
    if (id === selected.value?.id) trouble.value = "The check could not start. Try again in a moment.";
  } finally {
    starting.value = false;
  }
}
async function follow(id: string, scanId: string, misses = 0) {
  try {
    const got = await api.securityScan(id, scanId);
    if (id !== selected.value?.id) return;
    scan.value = got;
    misses = 0;
  } catch {
    if (id !== selected.value?.id) return;
    if (++misses > 4) {
      trouble.value = "Lost track of the check. Reload the page to see how it ended.";
      scan.value = null;
      return;
    }
  }
  if (running.value || misses) timer = window.setTimeout(() => follow(id, scanId, misses), 600);
}
onBeforeUnmount(() => clearTimeout(timer));

// Things the operator looked at and is fine with, remembered per server.
const accepted = pref<string[]>(() => `security-ok:${selected.value?.id}`, [], Array.isArray);
function accept(f: SecurityFinding, on: boolean) {
  const m = markOf(f);
  accepted.value = on ? [...accepted.value, m] : accepted.value.filter((x) => x !== m);
  open.value = "";
}
const isOk = (f: SecurityFinding) => accepted.value.includes(markOf(f));

const RANK = new Map(LEVELS.map((l, i) => [l.id, i]));
const all = computed(() => [...(scan.value?.findings ?? [])].sort((a, b) => RANK.get(a.severity)! - RANK.get(b.severity)!));
const todo = computed(() => all.value.filter((f) => !isOk(f)));
const fine = computed(() => all.value.filter(isOk));
const shown = computed(() => todo.value.filter((f) => (!area.value || f.category === area.value) && (!level.value || f.severity === level.value)));
const levels = computed(() => LEVELS.map((l) => ({ ...l, n: todo.value.filter((f) => f.severity === l.id).length })).filter((l) => l.n));
const score = computed(() => scoreOf(todo.value));
const detail = computed(() => all.value.find((f) => f.id === open.value));
watch(open, () => (step.value = "fix"));

const areas = computed(() => audit.value?.categories ?? []);
const areaName = (id: string) => areas.value.find((a) => a.id === id)?.name ?? id;
// A scan of this server alone leaves the site checks out: show those as not run.
const checks = computed(() => (audit.value?.checks ?? []).map((c) => scan.value?.checks.find((x) => x.id === c.id) ?? c));
const looked = computed(() => checks.value.filter((c) => c.status === "pass" || c.status === "issues").length);
const partial = computed(() => scan.value?.mode === "passive" && !busy.value);

const headline = computed(() => {
  if (busy.value) return scan.value?.current && running.value ? scan.value.current : "Starting";
  const now = todo.value.filter((f) => f.severity === "CRITICAL").length;
  const serious = todo.value.filter((f) => f.severity === "HIGH").length;
  if (now) return now === 1 ? "One thing to fix now" : `${now} things to fix now`;
  if (serious) return serious === 1 ? "One serious problem" : `${serious} serious problems`;
  if (todo.value.some((f) => f.severity === "MEDIUM")) return "A few things worth fixing";
  if (!looked.value) return "Not checked yet";
  return todo.value.length ? "In good shape" : "Nothing to fix";
});
const when = computed(() => {
  const t = scan.value?.finished_at;
  return t ? new Date(t).toLocaleString([], { dateStyle: "medium", timeStyle: "short" }) : "";
});

const STATUS = { pass: "Fine", issues: "Needs a look", skipped: "Not checked", error: "Did not finish", not_run: "Not checked" } as const;

const logBox = ref<HTMLElement | null>(null);
watch(
  () => scan.value?.logs.length,
  () => nextTick(() => logBox.value && (logBox.value.scrollTop = logBox.value.scrollHeight)),
);
const clock = (t: string) => new Date(t).toLocaleTimeString([], { hour12: false });
const host = (url: string) => new URL(url).hostname.replace(/^www\./, "");

// --- export: exactly what is on screen, so a filtered page gives a filtered report
const exporting = ref(false);
function away(e: MouseEvent | KeyboardEvent) {
  if (e instanceof KeyboardEvent ? e.key === "Escape" : !(e.target as HTMLElement).closest(".export")) exporting.value = false;
}
watch(exporting, (on) => {
  const act = on ? "addEventListener" : "removeEventListener";
  document[act]("click", away as EventListener);
  document[act]("keydown", away as EventListener);
});
onBeforeUnmount(() => (exporting.value = false));

function save(ext: string, mime: string, body: string) {
  const name = serverName(selected.value).replace(/[^a-zA-Z0-9._-]/g, "-");
  const url = URL.createObjectURL(new Blob([body], { type: `${mime};charset=utf-8` }));
  const a = document.createElement("a");
  a.href = url;
  a.download = `pulse-security-${name}-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-")}.${ext}`;
  a.click();
  URL.revokeObjectURL(url);
  exporting.value = false;
}
function exportJSON() {
  save("json", "application/json", JSON.stringify({
    server: serverName(selected.value),
    checked_at: scan.value?.finished_at ?? null,
    score: score.value,
    filter: { area: area.value || null, severity: level.value || null },
    findings: shown.value,
    accepted: fine.value,
    checks: checks.value,
  }, null, 2));
}
function exportCSV() {
  // A leading =, +, - or @ would run as a formula in a spreadsheet.
  const cell = (v: unknown) => `"${String(v ?? "").replace(/^[=+\-@]/, "'$&").replace(/"/g, '""')}"`;
  const rows = shown.value.map((f) => [
    areaName(f.category), f.severity, f.title, (f.affected ?? []).join("\n"), f.detail, f.evidence, f.recommendation,
    f.fix && `${f.fix.where}\n${f.fix.code}`, f.owasp, f.cwe, (f.references ?? []).join(" "),
  ]);
  const head = ["area", "severity", "title", "affected", "detail", "evidence", "recommendation", "fix", "owasp", "cwe", "references"];
  save("csv", "text/csv", "\uFEFF" + [head, ...rows].map((r) => r.map(cell).join(",")).join("\r\n"));
}
function exportMarkdown() {
  const out = [`# Security of ${serverName(selected.value)}`, "", `Score ${score.value} of 100. ${looked.value} of ${checks.value.length} checks done${when.value ? `, ${when.value}` : ""}.`, ""];
  if (area.value || level.value) out.push(`Showing ${shown.value.length} of ${todo.value.length} findings.`, "");
  for (const f of shown.value) {
    out.push(`## ${levelOf(f).label}: ${f.title}`, "", ...(f.affected ?? []).map((a) => `- ${a}`), "", f.detail, "", `**What to do.** ${f.recommendation}`, "");
    if (f.fix) out.push(`${f.fix.where}:`, "", "```", f.fix.code, "```", "");
    if (f.references?.length) out.push(...f.references.map((r) => `- ${r}`), "");
  }
  save("md", "text/markdown", out.join("\n"));
}
</script>

<template>
  <div>
    <PageHeader title="Security">
      <template #actions>
        <div v-if="all.length" class="export">
          <button type="button" class="quiet" aria-haspopup="menu" :aria-expanded="exporting" @click="exporting = !exporting">Export</button>
          <div v-if="exporting" class="menu" role="menu">
            <button type="button" role="menuitem" @click="exportMarkdown">Report <span>.md</span></button>
            <button type="button" role="menuitem" @click="exportCSV">Spreadsheet <span>.csv</span></button>
            <button type="button" role="menuitem" @click="exportJSON">Data <span>.json</span></button>
          </div>
        </div>
      </template>
    </PageHeader>
    <EmptyState v-if="loaded && !audit" title="Nothing to show yet" message="This fills in after the first scan of the server." />

    <template v-else-if="audit">
      <section class="stage">
        <RiskRadar :areas="areas" :findings="todo" :score="score" :scanning="busy" :area="area" @open="open = $event" @area="area = area === $event ? '' : $event" />
        <div class="lead">
          <h2 aria-live="polite">{{ headline }}</h2>
          <div v-if="busy" class="progress" role="progressbar" aria-label="Check progress" :aria-valuenow="Math.round((scan?.progress ?? 0) * 100)" aria-valuemin="0" aria-valuemax="100">
            <i :style="{ transform: `scaleX(${running ? scan?.progress : 0})` }"></i>
          </div>
          <p v-else-if="partial">So far only the server itself was checked, not your websites.</p>
          <p v-else>{{ looked }} of {{ checks.length }} checks done<template v-if="when">, {{ when }}</template></p>
          <p v-if="trouble" class="trouble" role="alert">{{ trouble }}</p>
          <button type="button" class="go" :disabled="busy" @click="start">{{ busy ? "Checking…" : partial ? "Check everything" : "Check again" }}</button>
          <div v-if="levels.length" class="levels" role="group" aria-label="Show only">
            <button v-for="l in levels" :key="l.id" type="button" :class="{ on: level === l.id }" :style="{ '--tone': l.tone }" :aria-pressed="level === l.id" @click="level = level === l.id ? '' : l.id">
              <i :style="{ width: `${l.r * 1.6}px`, height: `${l.r * 1.6}px` }"></i>{{ l.label }}<b>{{ l.n }}</b>
            </button>
          </div>
        </div>
      </section>

      <section v-if="todo.length">
        <div class="title">
          <h2>{{ area ? areaName(area) : "What to fix" }}</h2>
          <button v-if="area || level" type="button" class="clear" @click="area = level = ''">Show all {{ todo.length }}</button>
        </div>
        <TransitionGroup name="row" tag="ul" class="rows">
          <li v-for="f in shown" :key="f.id" :style="{ '--tone': levelOf(f).tone }">
            <button type="button" @click="open = f.id">
              <i class="mark" aria-hidden="true"></i>
              <span class="what"><b>{{ f.title }}</b><small>{{ f.affected?.length ? f.affected.slice(0, 3).join(", ") + (f.affected.length > 3 ? ` and ${f.affected.length - 3} more` : "") : areaName(f.category) }}</small></span>
              <span class="lvl">{{ levelOf(f).label }}</span>
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
            </button>
          </li>
          <li v-if="!shown.length" key="none" class="none">Nothing here.</li>
        </TransitionGroup>
      </section>

      <section v-if="fine.length" class="fine">
        <h2>Fine with me <span>{{ fine.length }}</span></h2>
        <div class="chips">
          <button v-for="f in fine" :key="f.id" type="button" :aria-label="`Bring back: ${f.title}`" title="Bring back" @click="accept(f, false)">
            {{ f.title }}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M7 7l10 10M17 7L7 17" /></svg>
          </button>
        </div>
      </section>

      <section class="all">
        <h2>Everything checked</h2>
        <div class="grid">
          <div v-for="a in areas" :key="a.id">
            <h3>{{ a.name }}</h3>
            <ul>
              <li v-for="c in checks.filter((c) => c.category === a.id)" :key="c.id" :class="[c.status, { now: running && scan?.current === c.name }]" :title="c.description">
                <svg viewBox="0 0 20 20" aria-hidden="true">
                  <path v-if="c.status === 'pass'" d="M5 10.5l3.4 3.4L15 7" />
                  <circle v-else-if="c.status === 'issues'" cx="10" cy="10" r="4" />
                  <path v-else d="M6 10h8" />
                </svg>
                <span>{{ c.name }}<small>{{ c.note || c.scope || STATUS[c.status] }}</small></span>
                <span class="sr">{{ STATUS[c.status] }}</span>
              </li>
            </ul>
          </div>
        </div>
        <details v-if="scan?.logs.length" class="log">
          <summary>Log</summary>
          <ol ref="logBox" tabindex="0"><li v-for="(l, i) in scan.logs" :key="i" :class="l.level"><time>{{ clock(l.t) }}</time>{{ l.msg }}</li></ol>
        </details>
      </section>
    </template>

    <SideDrawer v-if="detail" :title="detail.title" @close="open = ''">
      <div class="sheet" :style="{ '--tone': levelOf(detail).tone }">
        <div class="tags"><b><i></i>{{ levelOf(detail).label }}</b><span>{{ areaName(detail.category) }}</span><span v-if="!detail.certain">Not certain</span></div>
        <p class="why">{{ detail.detail }}</p>
        <ul v-if="detail.affected?.length" class="where"><li v-for="x in detail.affected" :key="x">{{ x }}</li></ul>
        <div class="tabs" role="tablist">
          <button type="button" role="tab" :aria-selected="step === 'fix'" @click="step = 'fix'">How to fix</button>
          <button type="button" role="tab" :aria-selected="step === 'about'" @click="step = 'about'">How Pulse knows</button>
        </div>
        <div v-if="step === 'fix'" class="steps" role="tabpanel">
          <p>{{ detail.recommendation }}</p>
          <CommandBlock v-if="detail.fix" :title="detail.fix.where" :code="detail.fix.code" :file="!detail.fix.shell" />
          <CommandBlock v-if="detail.fix?.check" title="See if it worked" :code="detail.fix.check" />
        </div>
        <div v-else class="steps" role="tabpanel">
          <p>{{ checks.find((c) => c.id === detail!.check_id)?.description }}.</p>
          <pre v-if="detail.evidence">{{ detail.evidence }}</pre>
          <p class="refs">
            <span v-if="detail.owasp">{{ detail.owasp }}</span><span v-if="detail.cwe">{{ detail.cwe }}</span>
            <a v-for="r in detail.references" :key="r" :href="r" target="_blank" rel="noopener noreferrer">Read more at {{ host(r) }}</a>
          </p>
        </div>
        <button type="button" class="quiet accept" @click="accept(detail, !isOk(detail))">{{ isOk(detail) ? "Bring it back" : "I'm fine with this" }}</button>
      </div>
    </SideDrawer>
  </div>
</template>

<style scoped>
svg {
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.stage {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
  align-items: center;
  gap: clamp(20px, 5vw, 64px);
  margin-bottom: 44px;
}
.lead h2 {
  margin: 0;
  font-family: var(--pulse-font-display);
  font-size: clamp(27px, 3.4vw, 42px);
  font-weight: 700;
  line-height: 1.1;
  letter-spacing: -0.03em;
  text-wrap: balance;
}
.lead p {
  margin: 12px 0 0;
  font-size: 15px;
  color: var(--pulse-text-muted);
}
.lead .trouble {
  color: var(--pulse-down);
}
.progress {
  height: 8px;
  margin-top: 20px;
  overflow: hidden;
  border-radius: 4px;
  background: var(--pulse-surface-2);
}
.progress i {
  display: block;
  height: 100%;
  border-radius: 4px;
  background: var(--pulse-accent);
  transform-origin: left;
  transition: transform 0.6s cubic-bezier(0.22, 1, 0.36, 1);
}
.go {
  height: 46px;
  margin: 24px 0 28px;
  padding: 0 26px;
  border: 0;
  border-radius: 23px;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-size: 15px;
  font-weight: 700;
  cursor: pointer;
  transition: transform 0.15s, opacity 0.2s;
}
.go:active {
  transform: scale(0.97);
}
.go:disabled {
  opacity: 0.55;
  cursor: default;
}
.levels {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.levels button {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  padding: 0 14px;
  border: 1px solid var(--pulse-border);
  border-radius: 18px;
  background: var(--pulse-solid);
  color: var(--pulse-text);
  font-size: 13.5px;
  cursor: pointer;
  transition: border-color 0.2s, background 0.2s;
}
.levels button:hover,
.levels .on {
  border-color: var(--tone);
}
.levels .on {
  background: color-mix(in srgb, var(--tone) 14%, var(--pulse-solid));
}
.levels i {
  border-radius: 50%;
  background: var(--tone);
}
.levels b {
  color: var(--pulse-text-muted);
}
.quiet {
  height: 36px;
  padding: 0 16px;
  border: 1px solid var(--pulse-border);
  border-radius: 18px;
  background: var(--pulse-solid);
  color: var(--pulse-text);
  font-size: 13.5px;
  cursor: pointer;
}
.quiet:hover {
  border-color: var(--pulse-text-muted);
}
.export {
  position: relative;
  margin-left: auto;
}
.menu {
  position: absolute;
  z-index: 20;
  top: 42px;
  right: 0;
  width: 190px;
  padding: 6px;
  border: 1px solid var(--pulse-border);
  border-radius: 16px;
  background: var(--pulse-solid);
  box-shadow: var(--pulse-shadow);
}
.menu button {
  display: flex;
  justify-content: space-between;
  width: 100%;
  padding: 10px 12px;
  border: 0;
  border-radius: 11px;
  background: none;
  color: var(--pulse-text);
  font-size: 13.5px;
  cursor: pointer;
}
.menu button:hover {
  background: var(--pulse-surface-2);
}
.menu span {
  color: var(--pulse-text-muted);
}
.title {
  display: flex;
  align-items: center;
  gap: 14px;
  min-height: 32px;
  margin-bottom: 8px;
}
section > h2,
.title h2 {
  margin: 0;
  font-size: 17px;
  font-weight: 700;
}
h2 span {
  font-weight: 400;
  color: var(--pulse-text-muted);
}
.clear {
  border: 0;
  background: none;
  color: var(--pulse-accent);
  font-size: 13.5px;
  cursor: pointer;
}
.rows {
  position: relative;
  margin: 0 0 44px;
  padding: 0;
  list-style: none;
}
.rows li {
  width: 100%;
}
.rows button {
  display: grid;
  grid-template-columns: 12px minmax(0, 1fr) auto 18px;
  align-items: center;
  gap: 16px;
  width: 100%;
  min-height: 66px;
  padding: 11px 14px;
  border: 0;
  border-radius: 16px;
  background: none;
  color: var(--pulse-text);
  text-align: left;
  cursor: pointer;
  transition: background 0.15s;
}
.rows button:hover {
  background: var(--pulse-surface);
}
.rows svg {
  width: 18px;
  color: var(--pulse-text-muted);
  transition: transform 0.25s cubic-bezier(0.22, 1, 0.36, 1);
}
.rows button:hover svg {
  transform: translateX(4px);
}
.mark {
  width: 12px;
  height: 12px;
  border-radius: 50%;
  background: var(--tone);
}
.what b {
  display: block;
  font-size: 15px;
}
.what small {
  display: block;
  margin-top: 2px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.lvl {
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.none {
  padding: 18px 14px;
  color: var(--pulse-text-muted);
}
.row-move,
.row-enter-active {
  transition: transform 0.4s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.25s;
}
.row-leave-active {
  position: absolute;
  transition: opacity 0.15s;
}
.row-enter-from,
.row-leave-to {
  opacity: 0;
}
.fine {
  margin-bottom: 44px;
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 12px;
}
.chips button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 32px;
  padding: 4px 12px;
  border: 1px solid var(--pulse-border);
  border-radius: 16px;
  background: var(--pulse-solid);
  color: var(--pulse-text-muted);
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}
.chips button:hover {
  color: var(--pulse-text);
}
.chips svg {
  width: 13px;
  flex-shrink: 0;
}
.grid {
  columns: 215px;
  column-gap: 28px;
  margin-top: 20px;
}
.grid > div {
  break-inside: avoid;
  padding-bottom: 26px;
}
h3 {
  margin: 0 0 9px;
  font-size: 13.5px;
  font-weight: 700;
}
.grid ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.grid li {
  position: relative;
  display: flex;
  gap: 10px;
  padding: 6px 0;
  font-size: 13.5px;
  line-height: 1.4;
}
.grid small {
  display: block;
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.grid svg {
  width: 20px;
  height: 20px;
  flex-shrink: 0;
  border-radius: 50%;
  color: var(--pulse-text-muted);
  background: var(--pulse-surface-2);
}
.grid .pass svg {
  color: var(--pulse-healthy);
  background: color-mix(in srgb, var(--pulse-healthy) 16%, transparent);
}
.grid .issues svg {
  color: var(--pulse-degraded);
  background: color-mix(in srgb, var(--pulse-degraded) 18%, transparent);
}
.grid .issues circle {
  fill: currentColor;
  stroke: none;
}
.now svg {
  animation: now 1s ease-in-out infinite alternate;
}
@keyframes now {
  to { background: var(--pulse-accent); }
}
.sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
.log {
  margin-top: 30px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.log summary {
  width: fit-content;
  padding: 6px 0;
  cursor: pointer;
}
.log ol {
  max-height: 260px;
  margin: 8px 0 0;
  padding: 14px 16px;
  overflow: auto;
  border-radius: 16px;
  list-style: none;
  background: var(--pulse-surface);
  font-family: var(--pulse-font-mono);
  font-size: 12px;
  line-height: 1.8;
}
.log time {
  margin-right: 14px;
  opacity: 0.7;
}
.log .warn,
.log .error {
  color: var(--pulse-text);
}
.sheet {
  display: grid;
  gap: 18px;
  font-size: 14px;
  line-height: 1.6;
}
.sheet p {
  margin: 0;
}
.tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 18px;
  color: var(--pulse-text-muted);
}
.tags b {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  color: var(--pulse-text);
}
.tags i {
  width: 11px;
  height: 11px;
  border-radius: 50%;
  background: var(--tone);
}
.why {
  font-size: 15.5px;
}
.where {
  max-height: 190px;
  margin: 0;
  padding: 10px 14px;
  overflow: auto;
  border-radius: 14px;
  list-style: none;
  background: var(--pulse-surface);
  font-size: 13px;
  line-height: 1.9;
  overflow-wrap: anywhere;
}
.tabs {
  display: flex;
  gap: 4px;
  padding: 4px;
  border-radius: 20px;
  background: var(--pulse-surface-2);
}
.tabs button {
  flex: 1;
  height: 34px;
  border: 0;
  border-radius: 17px;
  background: none;
  color: var(--pulse-text-muted);
  font-size: 13.5px;
  cursor: pointer;
}
.tabs [aria-selected="true"] {
  background: var(--pulse-solid);
  color: var(--pulse-text);
  font-weight: 700;
}
.steps {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
}
.steps pre {
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-family: var(--pulse-font-mono);
  font-size: 12.5px;
}
.refs {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.refs a {
  color: var(--pulse-accent);
}
.accept {
  justify-self: start;
  height: 42px;
  border-radius: 21px;
}
@media (max-width: 860px) {
  .stage {
    grid-template-columns: 1fr;
    justify-items: center;
    text-align: center;
  }
  .lead {
    width: 100%;
  }
  .lead h2 {
    font-size: 32px;
  }
  .go {
    width: min(100%, 340px);
    height: 54px;
    border-radius: 27px;
    font-size: 17px;
  }
  .levels {
    justify-content: center;
  }
  .levels button {
    height: 42px;
    border-radius: 21px;
  }
}
@media (max-width: 560px) {
  .rows button {
    grid-template-columns: 12px minmax(0, 1fr) 18px;
    padding: 11px 4px;
  }
  .lvl {
    display: none;
  }
}
@media (prefers-reduced-motion: reduce) {
  .now svg {
    animation: none;
  }
  .row-move,
  .row-enter-active,
  .row-leave-active,
  .progress i {
    transition: none;
  }
}
</style>
