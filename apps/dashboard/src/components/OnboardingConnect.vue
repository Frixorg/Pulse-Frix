<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import { api } from "@/api/client";
import type { Server, ServerSummary } from "@/api/types";
import BrandMark from "@/components/BrandMark.vue";
import CommandBlock from "@/components/CommandBlock.vue";
import ConnectScene from "@/components/onboarding/ConnectScene.vue";
import LinkSignIn from "@/components/LinkSignIn.vue";
import { SELF_HOSTED } from "@/lib/mode";
import { serverName } from "@/lib/servers";
import { useServersStore } from "@/stores/servers";

// Connecting a server, one step at a time, from "how do I get in" to the
// server's first report.
const props = defineProps<{ /** Another server, inside a dialog that has its own title. */ more?: boolean }>();
const emit = defineEmits<{ (e: "done", id: string): void }>();

const servers = useServersStore();
const known = new Set(servers.list.map((s) => s.id));
const first = !known.size;

const STEPS = ["Get into your server", "Check that Docker is there", "Run the connect command"];
const step = ref(0);
const furthest = ref(0);
function go(n: number) {
  step.value = n;
  furthest.value = Math.max(furthest.value, n);
}

// ---- 1: the way in ----------------------------------------------------------
const address = ref("");
// People also type "root@1.2.3.4" here.
const host = computed(() => clean(address.value.replace(/^.*@/, "")));
const user = ref("root");
const clean = (v: string) => v.trim().replace(/[^\w.:@-]/g, "").replace(/^-+/, "");
const ssh = computed(() => `ssh ${clean(user.value) || "root"}@${host.value || "<server-address>"}`);
const windows = /windows/i.test(navigator.userAgent);
const phone = /android|iphone|ipad/i.test(navigator.userAgent);
const app = windows ? "PowerShell" : "Terminal";

// ---- 3: the key and the command ---------------------------------------------
const KEY_LIFE = 15 * 60_000;
const token = ref("");
const until = ref(0);
const now = ref(Date.now());
const busy = ref(false);
const failed = ref("");
const left = computed(() => Math.max(0, until.value - now.value));
const clock = computed(() => `${Math.floor(left.value / 60_000)}:${String(Math.floor((left.value % 60_000) / 1000)).padStart(2, "0")}`);
const asked = ref(0);
const slow = computed(() => !!asked.value && now.value - asked.value > 120_000);

// The API is wherever this dashboard is served from. Through `bash`, so it
// works even where the file is not marked executable.
const command = computed(
  () =>
    `git clone https://github.com/Frixorg/Pulse-Frix.git pulse\ncd pulse\nsudo PULSE_API_URL=${window.location.origin} \\\n  bash installer/install.sh --mode cloud \\\n  --enrollment-token ${token.value}`,
);
async function newKey() {
  busy.value = true;
  failed.value = "";
  try {
    const r = await api.createEnrollmentToken();
    token.value = r.enrollment_token;
    // This device's clock may be wrong; a key never lives longer than this.
    const life = Date.parse(r.expires_at) - Date.now();
    until.value = Date.now() + (life > 60_000 && life < KEY_LIFE ? life : KEY_LIFE);
    asked.value = now.value = Date.now();
  } catch (e) {
    failed.value = e instanceof Error ? e.message : "Could not reach Pulse.";
  } finally {
    busy.value = false;
  }
}
watch(step, (n) => {
  if (n === 2 && !token.value && !busy.value) void newKey();
});

// ---- a self-hosted Pulse connects its own server by itself ------------------
const own = ref(SELF_HOSTED && first && !props.more);
const opened = Date.now();
const ownSlow = computed(() => now.value - opened > 45_000);

// ---- the moment it reports --------------------------------------------------
const arrived = ref<Server | null>(null);
const summary = ref<ServerSummary | null>(null);
const name = computed(() => (arrived.value ? serverName(arrived.value) : ""));
const loads = computed(() => summary.value && [summary.value.cpu_percent, summary.value.mem_used_pct, summary.value.disk_used_pct].map(Number));
const found = computed(() => {
  const c = summary.value?.counts;
  if (!c) return [];
  return (
    [
      [c.services_healthy + c.services_degraded + c.services_down, "service", "services"],
      [c.containers_running, "container", "containers"],
      [c.domains_online, "website", "websites"],
    ] as const
  ).filter(([n]) => n > 0);
});
const stage = computed(() => (arrived.value ? 4 : own.value ? 3 : step.value === 2 ? 3 : step.value));

let poll: number | undefined;
let tick: number | undefined;
async function look() {
  if (document.visibilityState !== "visible") return;
  if (!arrived.value) {
    await servers.load();
    arrived.value = servers.list.find((s) => !known.has(s.id)) ?? null;
  }
  // Its first full report follows a few seconds after it signs in.
  if (arrived.value && !found.value.length) summary.value = await api.summary(arrived.value.id).catch(() => summary.value);
}
onMounted(() => {
  void look();
  poll = window.setInterval(look, 4000);
  tick = window.setInterval(() => (now.value = Date.now()), 1000);
  document.addEventListener("visibilitychange", look);
});
onBeforeUnmount(() => {
  clearInterval(poll);
  clearInterval(tick);
  document.removeEventListener("visibilitychange", look);
});
function finish() {
  if (!arrived.value) return;
  servers.select(arrived.value.id);
  emit("done", arrived.value.id);
}

const canLink = ref(false);
</script>

<template>
  <div class="ob" :class="{ more }">
    <header v-if="!more">
      <h1>{{ arrived ? `${name} is connected` : own ? "Finding this server" : "Connect your first server" }}</h1>
      <p v-if="arrived">Everything Pulse found is on your dashboard, and it stays up to date by itself.</p>
      <p v-else-if="own">Pulse watches the server it is installed on by itself. Its first report takes about a minute.</p>
      <p v-else>Three short steps. Pulse only reads: it opens no port and changes none of your services.</p>
    </header>

    <ConnectScene class="pic" :stage="stage" :name="name || host" :loads="loads ?? undefined" />

    <!-- Connected -->
    <section v-if="arrived" class="yes" role="status">
      <h2 v-if="more">{{ name }} is connected</h2>
      <ul v-if="found.length" class="found">
        <li v-for="([n, one, many], i) in found" :key="one" :style="{ '--i': i }"><b>{{ n }}</b> {{ n === 1 ? one : many }}</li>
      </ul>
      <p v-else>It is looking around now. The first results follow in a moment.</p>
      <button type="button" class="go" @click="finish">{{ more ? "Done" : "Open dashboard" }}</button>
    </section>

    <!-- The server Pulse itself runs on -->
    <section v-else-if="own" class="own">
      <p class="wait" role="status"><BrandMark :size="22" motion="loading" /> Waiting for its first report</p>
      <template v-if="ownSlow">
        <p>This takes longer than usual. If you had servers here before, they may be in another account. Run this on the server Pulse is installed on: it joins all accounts into the first one and gives you a new password.</p>
        <CommandBlock title="Pulse's own server" code="docker exec pulse-api pulse-api recover" />
        <p>Otherwise, this shows what its agent is doing:</p>
        <CommandBlock title="Pulse's own server" code="docker logs --tail 20 pulse-agent" />
      </template>
      <button type="button" class="quiet" @click="own = false">Connect a different server</button>
    </section>

    <!-- The steps -->
    <ol v-else class="steps">
      <li v-for="(title, i) in STEPS" :key="title" :class="{ open: step === i, past: i < step }">
        <component :is="more ? 'h3' : 'h2'">
          <button type="button" :aria-expanded="step === i" :aria-controls="`ob-${i}`" @click="go(i)">
            <span class="n" aria-hidden="true">
              <svg v-if="i < furthest && step !== i" viewBox="0 0 24 24"><path d="M5 12.5l4.5 4.5L19 7.5" /></svg>
              <template v-else>{{ i + 1 }}</template>
            </span>
            {{ title }}
          </button>
        </component>
        <div :id="`ob-${i}`" class="fold" :inert="step !== i">
          <div class="in">
            <template v-if="i === 0">
              <p>Type the address your hosting provider gave you, usually an IP address.</p>
              <div class="where">
                <label>Server address<input v-model="address" class="input" placeholder="203.0.113.10" autocomplete="off" autocapitalize="off" spellcheck="false" /></label>
                <label>User<input v-model="user" class="input" placeholder="root" autocomplete="off" autocapitalize="off" spellcheck="false" /></label>
              </div>
              <p v-if="phone">Easiest from a computer. On a phone, open the web console on your provider's site instead.</p>
              <p v-else>Now open <b>{{ app }}</b> on this computer, paste this and enter the server's password. Nothing shows while you type it.</p>
              <CommandBlock :title="app" :code="ssh" />
              <button type="button" class="go" @click="go(1)">I'm in</button>
            </template>

            <template v-else-if="i === 1">
              <p>Paste this in the same window. Two version numbers mean you're ready.</p>
              <CommandBlock title="Your server" :code="'docker compose version\ngit --version'" />
              <details>
                <summary>It says "command not found"</summary>
                <p>This installs both. It takes a minute or two.</p>
                <CommandBlock title="Your server" :code="'curl -fsSL https://get.docker.com | sudo sh\nsudo apt-get install -y git'" />
                <p>On Rocky, Alma or Fedora, write <code>dnf</code> instead of <code>apt-get</code>.</p>
              </details>
              <button type="button" class="go" @click="go(2)">Both are there</button>
            </template>

            <template v-else>
              <p v-if="failed" class="bad" role="alert">{{ failed }} <button type="button" class="quiet" @click="newKey">Try again</button></p>
              <template v-else-if="token">
                <p>Paste all of it. It lists what it is going to do and asks first: type <b>y</b> and press Enter.</p>
                <CommandBlock title="Your server" :code="command" :class="{ gone: !left }" @copied="asked = now" />
                <div class="key">
                  <span v-if="left">Made for you. Works once, for another <b>{{ clock }}</b></span>
                  <span v-else class="bad">This command has expired.</span>
                  <button type="button" class="quiet" :disabled="busy" @click="newKey">{{ busy ? "One moment…" : "New command" }}</button>
                </div>
                <p v-if="left" class="wait" role="status"><BrandMark :size="22" motion="loading" /> Waiting for your server. This page notices by itself.</p>
                <div v-if="slow && left" class="help">
                  <p>Nothing yet? Building it can take a few minutes on a small server. When the command has finished, this shows what went wrong:</p>
                  <CommandBlock title="Your server" code="docker logs --tail 20 pulse-agent" />
                  <p><RouterLink to="/docs/troubleshooting">Common problems and fixes</RouterLink></p>
                </div>
              </template>
              <p v-else class="wait"><BrandMark :size="22" motion="loading" /> Preparing your command</p>
            </template>
          </div>
        </div>
      </li>
    </ol>

    <footer v-if="!arrived && !more">
      <details v-if="!own" v-show="canLink || SELF_HOSTED">
        <summary>Had servers here before?</summary>
        <div v-show="canLink">
          <p>You probably signed in another way then. Add that sign-in to this account and your servers appear here. Nothing has to run on them again.</p>
          <LinkSignIn @available="canLink = $event" />
        </div>
        <template v-if="SELF_HOSTED">
          <p>They may be in another account on this Pulse. Run this on the server Pulse is installed on. It joins all accounts into the first one and gives you a new password.</p>
          <CommandBlock title="Pulse's own server" code="docker exec pulse-api pulse-api recover" />
        </template>
      </details>
      <RouterLink to="/docs/safety-model">How Pulse stays safe</RouterLink>
    </footer>
  </div>
</template>

<style scoped>
.ob {
  max-width: 760px;
  margin: 0 auto;
  padding: clamp(8px, 3vh, 34px) 0 40px;
}
.ob.more {
  padding: 0;
}
h1,
h2,
h3,
p,
ol,
ul {
  margin: 0;
}
header {
  text-align: center;
}
h1 {
  font-size: clamp(28px, 4.4vw, 42px);
  font-weight: 700;
  line-height: 1.1;
  letter-spacing: -0.035em;
  overflow-wrap: anywhere;
}
p {
  font-family: var(--pulse-font-display);
  font-size: 16px;
  line-height: 1.55;
  color: var(--pulse-text-muted);
  text-wrap: pretty;
}
p b {
  color: var(--pulse-text);
}
header p {
  margin-top: 10px;
}
.pic {
  max-width: 640px;
  margin: 30px auto 32px;
}
.more .pic {
  max-width: 460px;
  margin: 6px auto 18px;
}
.steps {
  padding: 0;
  list-style: none;
  border: 1px solid var(--pulse-border);
  border-radius: 20px;
  background: var(--pulse-solid);
}
.steps li + li {
  border-top: 1px solid var(--pulse-border);
}
.steps li button[aria-expanded] {
  display: flex;
  align-items: center;
  gap: 14px;
  width: 100%;
  padding: 17px 20px;
  border: 0;
  border-radius: 20px;
  background: none;
  color: var(--pulse-text-muted);
  font: 600 17px/1.3 var(--pulse-font-display);
  letter-spacing: -0.01em;
  text-align: left;
  cursor: pointer;
  transition: color 0.15s ease;
}
.steps li button[aria-expanded]:hover,
.steps .open button[aria-expanded] {
  color: var(--pulse-text);
}
.n {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  width: 30px;
  height: 30px;
  border: 1.5px solid var(--pulse-border);
  border-radius: 50%;
  font-size: 14px;
  transition: background 0.2s ease, color 0.2s ease;
}
.open .n {
  border-color: var(--pulse-accent);
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
}
.n svg {
  width: 17px;
  fill: none;
  stroke: var(--pulse-accent);
  stroke-width: 2.6;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.fold {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  transition: grid-template-rows 0.28s cubic-bezier(0.23, 1, 0.32, 1), opacity 0.2s ease;
}
.open .fold {
  grid-template-rows: 1fr;
  opacity: 1;
}
.in {
  display: grid;
  gap: 14px;
  justify-items: start;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  padding: 0 20px 0 64px;
}
.in > :first-child {
  margin-top: 2px;
}
.in > :last-child {
  margin-bottom: 22px;
}
.where {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 130px;
  gap: 12px;
  width: 100%;
}
label {
  display: grid;
  gap: 6px;
  font: 500 13.5px var(--pulse-font-display);
  color: var(--pulse-text-muted);
}
.where .input {
  min-height: 44px;
  font-family: var(--pulse-font-mono);
}
.go {
  min-height: 46px;
  padding: 0 24px;
  border: 0;
  border-radius: 23px;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font: 700 15.5px var(--pulse-font-display);
  cursor: pointer;
  transition: transform 0.16s ease-out, background 0.2s ease;
}
.go:hover {
  background: color-mix(in srgb, var(--pulse-accent) 86%, var(--pulse-text));
}
.go:active {
  transform: scale(0.97);
}
.quiet {
  padding: 6px 0;
  border: 0;
  background: none;
  color: var(--pulse-text);
  font: 500 15px var(--pulse-font-display);
  text-decoration: underline;
  text-decoration-color: var(--pulse-text-muted);
  text-underline-offset: 4px;
  cursor: pointer;
}
.quiet:hover {
  text-decoration-color: currentColor;
}
.wait {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--pulse-text);
}
.key {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 2px 18px;
  width: 100%;
  font: 15px var(--pulse-font-display);
  color: var(--pulse-text-muted);
}
.key b {
  color: var(--pulse-text);
  font-variant-numeric: tabular-nums;
}
.gone {
  opacity: 0.4;
}
.bad {
  color: var(--pulse-down);
}
.help,
.own {
  display: grid;
  gap: 14px;
  width: 100%;
}
.own {
  justify-items: center;
  text-align: center;
}
.own p:not(.wait) {
  max-width: 36em;
}
code {
  font-size: 0.9em;
  color: var(--pulse-text);
}
details {
  width: 100%;
}
summary {
  width: fit-content;
  padding: 4px 0;
  font: 500 15px var(--pulse-font-display);
  color: var(--pulse-text);
  cursor: pointer;
}
details p,
details .term {
  margin: 8px 0;
}
.yes {
  display: grid;
  justify-items: center;
  gap: 18px;
  text-align: center;
  animation: rise 0.4s 0.5s cubic-bezier(0.23, 1, 0.32, 1) backwards;
}
.yes h2 {
  font-size: 23px;
  font-weight: 700;
  overflow-wrap: anywhere;
}
.found {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px 26px;
  padding: 0;
  list-style: none;
  font: 16px var(--pulse-font-display);
  color: var(--pulse-text-muted);
}
.found li {
  animation: rise 0.3s calc(var(--i) * 60ms) cubic-bezier(0.23, 1, 0.32, 1) backwards;
}
.found b {
  font-size: 23px;
  color: var(--pulse-text);
}
footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 8px 24px;
  margin-top: 18px;
  padding: 0 4px;
}
footer details {
  width: auto;
}
footer details[open] {
  width: 100%;
}
a {
  padding: 4px 0;
  font: 500 15px var(--pulse-font-display);
  color: var(--pulse-text-muted);
  text-decoration: underline;
  text-decoration-color: var(--pulse-border);
  text-underline-offset: 4px;
}
a:hover {
  color: var(--pulse-text);
}
@keyframes rise {
  from {
    opacity: 0;
    transform: translateY(8px);
  }
}
@media (max-width: 640px) {
  .in {
    padding: 0 16px;
  }
  .steps li button[aria-expanded] {
    padding: 15px 16px;
  }
  .where {
    grid-template-columns: minmax(0, 1fr) 96px;
  }
  .pic {
    margin-block: 22px 24px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .fold {
    transition: none;
  }
  .yes,
  .found li {
    animation: none;
  }
}
</style>
