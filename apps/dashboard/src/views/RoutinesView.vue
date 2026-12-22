<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import { useRoute, useRouter } from "vue-router";
import { api, ApiError } from "@/api/client";
import type { Routine, RoutineFolder, RoutineInput, RoutineRun, RoutinesState } from "@/api/types";
import { useAuthStore } from "@/stores/auth";
import { useServersStore } from "@/stores/servers";
import { serverName } from "@/lib/servers";
import { timeAgo } from "@/lib/format";
import { clock, errorText, lasted, STATUS_TEXT, statusColor } from "@/lib/runs";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import RoutineCard from "@/components/routines/RoutineCard.vue";
import RoutineEditor from "@/components/routines/RoutineEditor.vue";
import ConnectForm from "@/components/routines/ConnectForm.vue";
import RunPanel from "@/components/routines/RunPanel.vue";
import StepMark from "@/components/routines/StepMark.vue";
import TelegramLink from "@/components/routines/TelegramLink.vue";

const route = useRoute();
const router = useRouter();
const auth = useAuthStore();
const store = useServersStore();
const { selected } = storeToRefs(store);

const allowed = computed(() => auth.can("ssh.exec"));
const state = ref<RoutinesState | null>(null);
const folders = ref<RoutineFolder[]>([]);
const looking = ref(false);
const error = ref("");
const notice = ref("");
const starting = ref("");
const telegram = ref(false);
const moving = ref(false); // connecting again with another login
const forget = ref(false);
const editor = ref<{ routine?: Routine; draft?: Partial<RoutineInput> } | null>(null);
const now = ref(Date.now());

const access = computed(() => state.value?.access ?? null);
const active = computed(() => state.value?.runs.some((r) => r.status === "running") ?? false);
const lastRun = (id: string) => state.value?.runs.find((r) => r.routine_id === id);
const runId = computed(() => (typeof route.query.run === "string" ? route.query.run : ""));
const canRepeat = (r?: string) => !!access.value && !!state.value?.routines.some((x) => x.id === r);
const repeatable = computed(() => canRepeat(state.value?.runs.find((r) => r.id === runId.value)?.routine_id));

const base = (p: string) => p.split("/").filter(Boolean).slice(-1)[0] ?? p;
// Projects on the server that have a way to deploy them and no routine yet.
const ideas = computed(() =>
  folders.value
    .filter((f) => (f.deploy || f.compose) && !state.value?.routines.some((r) => r.dir.replace(/^~\/|\/$/g, "") === f.path))
    .slice(0, 6)
    .map((f) => ({ path: f.path, title: base(f.path), draft: redeploy(f) })),
);
function redeploy(f: RoutineFolder): Partial<RoutineInput> {
  return {
    name: `Redeploy ${base(f.path)}`.slice(0, 60),
    dir: f.path,
    steps: [
      { name: "Pull the latest code", run: "git pull" },
      f.deploy ? { name: "Deploy", run: "./deploy.sh" } : { name: "Rebuild and restart", run: "docker compose up -d --build" },
    ],
  };
}

let timer: number | undefined;
let ticker: number | undefined;
let noticeTimer: number | undefined;

function say(text: string) {
  notice.value = text;
  clearTimeout(noticeTimer);
  noticeTimer = window.setTimeout(() => (notice.value = ""), 8000);
}
async function load() {
  clearTimeout(timer);
  const id = selected.value?.id;
  if (!id || !allowed.value) return;
  try {
    const next = await api.routines(id);
    if (id !== selected.value?.id) return;
    // A run that ended while its panel was closed still deserves a word.
    for (const old of state.value?.runs ?? []) {
      const r = next.runs.find((x) => x.id === old.id);
      if (old.status === "running" && r && r.status !== "running" && r.id !== runId.value) say(`${r.name}: ${STATUS_TEXT[r.status].toLowerCase()}.`);
    }
    state.value = next;
    error.value = "";
  } catch (e) {
    if (id !== selected.value?.id) return;
    if (!state.value) error.value = errorText(e, "Could not load the routines.");
  }
  timer = window.setTimeout(load, active.value ? 2000 : 15000);
}
async function look() {
  const id = selected.value?.id;
  if (!id || !access.value) return;
  looking.value = true;
  try {
    const { data } = await api.routineFolders(id);
    if (id === selected.value?.id) folders.value = data;
  } catch {
    /* only suggestions; running a routine reports a connection problem */
  } finally {
    looking.value = false;
  }
}
watch(
  () => selected.value?.id,
  async () => {
    state.value = null;
    folders.value = [];
    moving.value = forget.value = false;
    error.value = "";
    await load();
    void look();
  },
  { immediate: true },
);

function show(id: string) {
  void router.replace({ query: { ...route.query, run: id || undefined } });
}
async function start(routineId: string) {
  if (starting.value) return;
  starting.value = routineId;
  error.value = "";
  try {
    const run: RoutineRun = await api.runRoutine(routineId);
    show(run.id);
  } catch (e) {
    error.value = errorText(e, "Could not start the routine.");
    if (e instanceof ApiError && e.code === "ROUTINE_BUSY") show(lastRun(routineId)?.id ?? "");
    else show("");
  } finally {
    starting.value = "";
    void load();
  }
}
async function connected() {
  moving.value = false;
  say(`${serverName(selected.value)} is ready for routines.`);
  await load();
  void look();
}
async function disconnect() {
  const id = selected.value?.id;
  if (!id) return;
  try {
    const { key_removed } = await api.disconnectRoutines(id);
    say(key_removed ? "Disconnected. Pulse's key is gone from the server too." : "Disconnected. The server did not answer, so remove the pulse-routines line from its authorized_keys yourself.");
    folders.value = [];
  } catch (e) {
    error.value = errorText(e, "Could not disconnect.");
  }
  forget.value = false;
  await load();
}
async function saved() {
  editor.value = null;
  await load();
}

onMounted(() => (ticker = window.setInterval(() => (now.value = Date.now()), 1000)));
onBeforeUnmount(() => {
  clearTimeout(timer);
  clearTimeout(noticeTimer);
  clearInterval(ticker);
});
</script>

<template>
  <div>
    <PageHeader title="Routines" subtitle="Commands you save once and run on your server with one click.">
      <template v-if="allowed && state?.available" #actions>
        <div class="acts">
          <button v-if="access" type="button" class="btn btn-primary" @click="editor = {}">New routine</button>
          <button type="button" class="btn btn-glass" @click="telegram = true">Use from Telegram</button>
        </div>
      </template>
    </PageHeader>

    <p v-if="notice" class="say" role="status">{{ notice }}</p>
    <p v-if="error" class="say bad" role="alert">{{ error }}</p>

    <EmptyState v-if="!allowed" title="Only owners and admins can use routines" message="A routine runs commands on a server, so it needs the same permission as the SSH console." />
    <EmptyState v-else-if="state && !state.available" title="Routines are not available on this Pulse server" :message="state.reason" />

    <template v-else-if="state && selected">
      <section v-if="!access || moving" class="setup">
        <h2>{{ access ? "Connect with another login" : `Connect ${serverName(selected)}` }}</h2>
        <p class="sub">Pulse needs its own way in to run commands for you. You do this once per server.</p>
        <ConnectForm :key="selected.id" :server="selected" @connected="connected" />
        <button v-if="moving" type="button" class="btn btn-ghost" @click="moving = false">Cancel</button>
      </section>

      <div v-else class="login">
        <i></i>
        <span>Runs as <b>{{ access.username }}@{{ access.host }}</b></span>
        <template v-if="!forget">
          <button type="button" @click="moving = true">Change login</button>
          <button type="button" @click="forget = true">Disconnect</button>
        </template>
        <template v-else>
          <span class="ask">Remove Pulse's key? Your routines stay saved.</span>
          <button type="button" class="yes" @click="disconnect">Disconnect</button>
          <button type="button" @click="forget = false">Keep it</button>
        </template>
      </div>

      <div v-if="state.routines.length" class="cards">
        <RoutineCard
          v-for="r in state.routines"
          :key="r.id"
          :routine="r"
          :last="lastRun(r.id)"
          :busy="starting === r.id"
          :ready="!!access"
          :now="now"
          @run="start(r.id)"
          @edit="editor = { routine: r }"
          @open="show"
        />
      </div>

      <section v-if="access && !moving && (ideas.length || !state.routines.length)" class="block">
        <h2>{{ ideas.length ? "Found on this server" : "Your first routine" }}</h2>
        <p class="sub">{{ ideas.length ? "Projects that can be redeployed. Pick one to turn it into a routine." : looking ? "Looking for projects on this server…" : "Pulse found no git projects to suggest, so start from an example." }}</p>
        <div class="ideas">
          <button v-for="i in ideas" :key="i.path" type="button" @click="editor = { draft: i.draft }">
            <b>Redeploy {{ i.title }}</b><small>{{ i.path }}</small><code>{{ i.draft.steps?.map((s) => s.run).join("  →  ") }}</code>
          </button>
          <button v-if="!ideas.length && !looking" type="button" @click="editor = { draft: { ...redeploy({ path: '', deploy: true, compose: false }), name: 'Redeploy my site' } }">
            <b>Redeploy a site</b><small>Pull the latest code, then deploy</small><code>git pull  →  ./deploy.sh</code>
          </button>
        </div>
      </section>

      <section v-if="state.runs.length" class="block">
        <h2>Recent runs</h2>
        <ul class="runs">
          <li v-for="r in state.runs" :key="r.id">
            <button type="button" @click="show(r.id)">
              <StepMark :key="r.status" :status="r.status" :size="20" />
              <span class="n"><b>{{ r.name }}</b><small>{{ r.source === "telegram" ? "Telegram" : "Dashboard" }} · {{ r.actor }}</small></span>
              <span class="st" :style="{ color: statusColor(r.status) }">{{ STATUS_TEXT[r.status] }}</span>
              <time>{{ clock(lasted(r, now)) }}</time>
              <time class="ago">{{ timeAgo(r.started_at) }}</time>
            </button>
          </li>
        </ul>
      </section>
    </template>

    <RoutineEditor v-if="editor && selected" :server-id="selected.id" :routine="editor.routine" :draft="editor.draft" :folders="folders" :user="access?.username" @close="editor = null" @saved="saved" />
    <TelegramLink v-if="telegram" :count="state?.routines.filter((r) => r.telegram).length ?? 0" @close="telegram = false" />
    <RunPanel v-if="runId && allowed" :run-id="runId" :server="serverName(selected)" :can-repeat="repeatable" @close="show('')" @again="start" @finished="load" />
  </div>
</template>

<style scoped>
.acts {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
.say {
  margin: 0 0 16px;
  padding: 11px 14px;
  border-radius: 10px;
  background: color-mix(in srgb, var(--pulse-healthy) 13%, transparent);
  font-size: 13px;
  line-height: 1.5;
}
.say.bad {
  background: color-mix(in srgb, var(--pulse-down) 13%, transparent);
}
h2 {
  margin: 0 0 4px;
  font-size: 18px;
  font-weight: 700;
}
.sub {
  margin: 0 0 16px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--pulse-text-muted);
}
.setup {
  margin-bottom: 32px;
  padding: 22px;
  border: 1px solid var(--pulse-border);
  border-radius: 16px;
  background: var(--pulse-solid);
}
.login {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 14px;
  margin-bottom: 18px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.login i {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--pulse-healthy);
}
.login b {
  color: var(--pulse-text);
  overflow-wrap: anywhere;
}
.login button {
  min-height: 32px;
  padding: 0;
  border: 0;
  background: none;
  color: var(--pulse-text-muted);
  font: inherit;
  text-decoration: underline;
  text-decoration-color: var(--pulse-border);
  text-underline-offset: 4px;
  cursor: pointer;
}
.login button:hover {
  color: var(--pulse-text);
}
.login .yes {
  color: var(--pulse-down);
}
.ask {
  color: var(--pulse-text);
}
.cards,
.ideas {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr));
  gap: 14px;
}
.cards {
  margin-bottom: 36px;
}
.block {
  margin-bottom: 36px;
}
.ideas button {
  display: block;
  min-width: 0;
  padding: 16px 18px;
  border: 1px dashed color-mix(in srgb, var(--pulse-text-muted) 45%, transparent);
  border-radius: 14px;
  background: none;
  color: var(--pulse-text);
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.2s, background 0.2s;
}
.ideas button:hover {
  border-color: var(--pulse-accent);
  background: var(--pulse-surface);
}
.ideas b,
.ideas small,
.ideas code {
  display: block;
  overflow-wrap: anywhere;
}
.ideas b {
  font-size: 14.5px;
}
.ideas small {
  margin: 4px 0 10px;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.ideas code {
  font-size: 12px;
}
.runs {
  margin: 10px 0 0;
  padding: 0;
  list-style: none;
}
.runs li + li {
  border-top: 1px solid var(--pulse-border);
}
.runs button {
  display: grid;
  grid-template-columns: 20px minmax(0, 1fr) 110px 70px 80px;
  align-items: center;
  gap: 14px;
  width: 100%;
  padding: 11px 8px;
  border: 0;
  border-radius: 8px;
  background: none;
  color: inherit;
  font: inherit;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}
.runs button:hover {
  background: var(--pulse-surface);
}
.n b,
.n small {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.n small,
.runs time {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.runs time {
  text-align: right;
  font-variant-numeric: tabular-nums;
}
@media (max-width: 640px) {
  .setup {
    padding: 16px 14px;
  }
  .acts .btn {
    min-height: 42px;
  }
  .runs button {
    grid-template-columns: 20px minmax(0, 1fr) auto;
    gap: 12px;
    padding: 11px 0;
  }
  .st,
  .runs time:not(.ago) {
    display: none;
  }
}
</style>
