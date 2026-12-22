<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { api } from "@/api/client";
import type { RoutineRun, UpdateServer } from "@/api/types";
import { useAuthStore } from "@/stores/auth";
import { useServersStore } from "@/stores/servers";
import { useUpdatesStore } from "@/stores/updates";
import { serverName } from "@/lib/servers";
import { timeAgo } from "@/lib/format";
import { errorText } from "@/lib/runs";
import CommandBlock from "@/components/CommandBlock.vue";
import ConnectForm from "@/components/routines/ConnectForm.vue";
import RunPanel from "@/components/routines/RunPanel.vue";

// What is new in Pulse, and one button per server to get it.
const auth = useAuthStore();
const servers = useServersStore();
const updates = useUpdatesStore();

const allowed = computed(() => auth.can("ssh.exec"));
const d = computed(() => updates.data);
const rows = computed(() =>
  (d.value?.servers ?? [])
    .map((u) => ({ u, server: servers.list.find((s) => s.id === u.id) }))
    .filter((r) => r.server)
    // The server Pulse runs on first: the others follow its version.
    .sort((a, b) => Number(b.u.hosts_pulse) - Number(a.u.hosts_pulse)),
);
const isNew = computed(() => !!d.value && d.value.latest !== d.value.current);

const checking = ref(false);
async function check() {
  checking.value = true;
  await updates.load(true);
  checking.value = false;
}

const connecting = ref(""); // the server whose login is being asked for
const starting = ref("");
const error = ref<Record<string, string>>({});
const log = ref(""); // the run shown in full
const logServer = computed(() => {
  const row = rows.value.find((r) => r.u.run?.id === log.value);
  return row ? serverName(row.server!) : "";
});
const progress = ref<Record<string, string>>({});

async function update(u: UpdateServer) {
  if (!u.connected) {
    connecting.value = connecting.value === u.id ? "" : u.id;
    return;
  }
  starting.value = u.id;
  error.value[u.id] = "";
  try {
    await api.updateServer(u.id);
    progress.value[u.id] = "";
    await updates.load();
    follow();
  } catch (e) {
    error.value[u.id] = errorText(e, "Could not start the update.");
  } finally {
    starting.value = "";
  }
}
async function connected(u: UpdateServer) {
  connecting.value = "";
  await updates.load();
  const now = d.value?.servers.find((s) => s.id === u.id);
  if (now?.connected) await update(now);
}

const running = (r: RoutineRun | null) => r?.status === "running";
const label = (u: UpdateServer) => (starting.value === u.id ? "Starting…" : u.run?.status === "failed" ? "Try again" : "Update");
// Only what the update itself says went wrong, without the wrapping around it.
function why(r: RoutineRun) {
  const text = (r.error ?? "").replace(/^.*?error: /, "");
  return text.charAt(0).toUpperCase() + text.slice(1) + (/[.!?]$/.test(text) ? "" : ".");
}
const version = (v: string) => (/^\d/.test(v) && !v.endsWith("-dev") ? `Version ${v}` : "An older version");

// While something runs, keep reading its newest step. Pulse itself goes away for
// a moment when it is the one being replaced, so a failed read only waits.
let timer: number | undefined;
async function tick() {
  for (const s of d.value?.servers ?? []) {
    if (!running(s.run)) continue;
    const full = await api.routineRun(s.run!.id).catch(() => null);
    const steps = full?.steps[0]?.output?.match(/^==> .*$/gm);
    if (steps) progress.value[s.id] = steps[steps.length - 1].slice(4);
  }
  await updates.load();
  if (!updates.running && !updates.failed) void servers.load();
  follow();
}
function follow() {
  clearTimeout(timer);
  if (updates.running || updates.failed) timer = window.setTimeout(tick, 2000);
}
onMounted(async () => {
  await updates.load();
  follow();
});
onBeforeUnmount(() => clearTimeout(timer));

// The API runs on that server, so the address in the browser leads there.
const here = window.location.hostname;
const reload = () => window.location.reload();
</script>

<template>
  <div class="updates">
    <section v-if="updates.replaced" class="block done" role="status">
      <h3>Pulse is now on version {{ d?.current }}</h3>
      <p class="hint">Reload this page to use it.</p>
      <button type="button" class="btn btn-primary" @click="reload">Reload</button>
    </section>

    <section class="block">
      <div class="top">
        <h3>{{ !d ? "Updates" : isNew ? `Version ${d.latest} is available` : `Version ${d.current}` }}</h3>
        <button v-if="d?.checks" type="button" class="btn btn-glass" :disabled="checking" @click="check">{{ checking ? "Checking…" : "Check now" }}</button>
      </div>
      <p v-if="!d" class="hint">{{ updates.failed ? "Could not load updates. Trying again…" : "Loading…" }}</p>
      <template v-else>
        <p class="hint">
          <template v-if="isNew">You have version {{ d.current }}.</template>
          <template v-else-if="updates.pending">Some of your servers still run an older version.</template>
          <template v-else>Everything is up to date.</template>
          <template v-if="d.checked_at"> Checked {{ timeAgo(d.checked_at) }}.</template>
        </p>
        <p v-if="d.check_error" class="err" role="alert">{{ d.check_error }}</p>
        <div v-for="r in d.news" :key="r.version" class="news">
          <b>What's new{{ d.news.length > 1 ? ` in ${r.version}` : "" }}</b>
          <ul><li v-for="c in r.changes" :key="c">{{ c }}</li></ul>
        </div>
      </template>
    </section>

    <section v-if="d" class="block">
      <h3>Your servers</h3>
      <p class="hint">
        Each update saves a backup first and goes back to the version you had if the new one does not start. Your accounts, history and settings stay, and nothing besides Pulse is touched.
      </p>
      <p v-if="!d.available" class="err">{{ d.reason }} You can still update with the command below.</p>
      <p v-if="!rows.length" class="hint">No servers connected yet.</p>
      <ul class="rows">
        <li v-for="{ u, server } in rows" :key="u.id">
          <div class="row">
            <div class="about">
              <b>{{ serverName(server!) }}</b>
              <span v-if="running(u.run)" class="live" role="status">{{ updates.failed ? "Pulse is restarting. The update carries on." : progress[u.id] || "Starting…" }}</span>
              <span v-else>
                {{ version(u.version) }}<template v-if="u.hosts_pulse">, runs Pulse itself</template><template v-if="!u.outdated">. Up to date</template>
              </span>
            </div>
            <button v-if="u.run" type="button" class="btn btn-glass" @click="log = u.run!.id">{{ running(u.run) ? "Details" : "Last update" }}</button>
            <button v-if="u.outdated && allowed && d.available && !running(u.run)" type="button" class="btn btn-primary" :disabled="starting === u.id" :aria-expanded="u.connected ? undefined : connecting === u.id" @click="update(u)">{{ label(u) }}</button>
          </div>
          <p v-if="error[u.id]" class="err" role="alert">{{ error[u.id] }}</p>
          <p v-else-if="u.outdated && u.run && ['failed', 'lost'].includes(u.run.status)" class="err" role="alert">{{ why(u.run) }}</p>
          <div v-if="connecting === u.id" class="connect">
            <p class="hint">Pulse signs in to this server to update it. Do this once; next time it is one click. The user needs to be root, or able to use sudo without a password.</p>
            <ConnectForm :server="server!" :address="u.hosts_pulse ? here : undefined" @connected="connected(u)" />
          </div>
        </li>
      </ul>
      <p v-if="!allowed && updates.pending" class="hint">Only an owner or admin can update servers.</p>
    </section>

    <section v-if="d && updates.pending" class="block">
      <h3>Or do it by hand</h3>
      <p class="hint">Run this on the server. It does the same as the button.</p>
      <CommandBlock title="Your server" :code="d.command" />
    </section>

    <RunPanel v-if="log" :run-id="log" :server="logServer" :can-repeat="false" @close="log = ''" @finished="updates.load()" />
  </div>
</template>

<style scoped>
.updates {
  display: grid;
  gap: 16px;
}
.block {
  min-width: 0;
  padding: 20px;
  border: 1px solid var(--pulse-border);
  border-radius: 16px;
  background: var(--pulse-surface);
}
.done {
  border-color: var(--pulse-healthy);
}
.top,
.row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}
h3 {
  margin: 0 0 6px;
  font-size: 16px;
  font-weight: 700;
}
.top h3,
.about {
  flex: 1 1 220px;
  min-width: 0;
}
.hint,
.err {
  margin: 0 0 12px;
  max-width: 68ch;
  font-size: 13.5px;
  line-height: 1.55;
  color: var(--pulse-text-muted);
}
.err {
  color: var(--pulse-down);
  overflow-wrap: anywhere;
}
.news {
  font-size: 14px;
}
.news ul {
  margin: 6px 0 12px;
  padding-left: 20px;
  list-style: disc;
  line-height: 1.6;
}
.rows {
  margin: 0;
  padding: 0;
  list-style: none;
}
.rows li {
  padding: 14px 0;
  border-top: 1px solid var(--pulse-border);
}
.rows li > .err {
  margin: 8px 0 0;
}
.about b,
.about span {
  display: block;
  overflow-wrap: anywhere;
}
.about span {
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.about .live {
  color: var(--pulse-accent);
}
.connect {
  margin-top: 14px;
}
.btn {
  min-height: 40px;
}
</style>
