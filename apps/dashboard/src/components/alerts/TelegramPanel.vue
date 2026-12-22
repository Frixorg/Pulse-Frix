<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { api, ApiError } from "@/api/client";
import type { Severity, TelegramSettings, TelegramState } from "@/api/types";
import { useAuthStore } from "@/stores/auth";
import CustomSelect from "@/components/CustomSelect.vue";
import ToggleSwitch from "@/components/ToggleSwitch.vue";
import { timeAgo } from "@/lib/format";

const props = defineProps<{ rules?: number }>();
defineEmits<{ (e: "define"): void }>();

const auth = useAuthStore();
const canManage = computed(() => auth.can("alert.manage"));

const state = ref<TelegramState | null>(null);
const error = ref("");
const done = ref("");
const busy = ref("");
const copied = ref(false);
const confirmOff = ref(false);

const chat = computed(() => state.value?.chat ?? null);
const pending = computed(() => state.value?.pending ?? null);
const s = computed(() => chat.value?.settings);

let timer: number | undefined;
let doneTimer: number | undefined;
const now = ref(Date.now());

function apply(next: TelegramState) {
  const wasPending = !!pending.value;
  state.value = next;
  now.value = Date.now();
  clearTimeout(timer);
  if (next.pending) timer = window.setTimeout(poll, 3000);
  else if (wasPending) {
    if (next.chat) say(`Connected to ${next.chat.title}.`);
  }
}
function say(text: string) {
  done.value = text;
  clearTimeout(doneTimer);
  doneTimer = window.setTimeout(() => (done.value = ""), 6000);
}
async function poll() {
  try {
    apply(await api.telegram());
  } catch {
    timer = window.setTimeout(poll, 6000);
  }
}
async function run(name: string, fn: () => Promise<TelegramState>, ok = "") {
  if (busy.value) return false;
  busy.value = name;
  error.value = "";
  done.value = "";
  try {
    apply(await fn());
    if (ok) say(ok);
    return true;
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : "Could not reach Pulse. Try again.";
    return false;
  } finally {
    busy.value = "";
  }
}

const start = () => run("link", api.startTelegramLink);
const cancel = () => run("cancel", api.cancelTelegramLink);
const send = (kind: "test" | "status") =>
  run(kind, () => api.sendTelegram(kind), kind === "test" ? "Test message sent." : "Status report sent.");
async function disconnect() {
  await run("off", api.disconnectTelegram, "Telegram disconnected.");
  confirmOff.value = false;
}
async function set(patch: Partial<TelegramSettings>) {
  if (!s.value) return;
  await run("save", () => api.updateTelegram({ ...s.value!, ...patch }), "Saved.");
}
async function copy() {
  if (!pending.value) return;
  try {
    await navigator.clipboard.writeText(pending.value.code);
    copied.value = true;
    setTimeout(() => (copied.value = false), 1800);
  } catch {
    error.value = "The browser blocked copying. Select the code and copy it by hand.";
  }
}
const minutesLeft = computed(() =>
  pending.value ? Math.max(1, Math.ceil((new Date(pending.value.expires_at).getTime() - now.value) / 60000)) : 0,
);

// Reports are anchored in UTC on the server and shown in local time here.
const wrap = (m: number) => ((m % 1440) + 1440) % 1440;
const localTime = computed(() => {
  const m = wrap((s.value?.status_minute_utc ?? 0) - new Date().getTimezoneOffset());
  return `${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`;
});
function setTime(v: string) {
  const [h, m] = v.split(":").map(Number);
  if (Number.isFinite(h) && Number.isFinite(m)) set({ status_minute_utc: wrap(h * 60 + m + new Date().getTimezoneOffset()) });
}
// Every half hour, plus the saved time when it lies between two of them.
const times = computed(() => {
  const all = Array.from({ length: 48 }, (_, i) => `${String(i >> 1).padStart(2, "0")}:${i % 2 ? "30" : "00"}`);
  return all.includes(localTime.value) ? all : [...all, localTime.value].sort();
});
const EVERY = [
  [0, "Off"],
  [1, "Every hour"],
  [6, "Every 6 hours"],
  [12, "Every 12 hours"],
  [24, "Every day"],
] as const;
const LEVELS: [Severity, string][] = [
  ["INFO", "Everything"],
  ["WARNING", "Warning and up"],
  ["CRITICAL", "Critical only"],
];
const KIND: Record<string, string> = { channel: "Channel", supergroup: "Group", group: "Group", private: "Direct chat" };

onMounted(async () => {
  try {
    apply(await api.telegram());
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : "Could not load the Telegram connection.";
  }
});
onBeforeUnmount(() => {
  clearTimeout(timer);
  clearTimeout(doneTimer);
});
</script>

<template>
  <section class="tg" :class="{ live: chat && !chat.last_error }" aria-labelledby="tg-title">
    <header>
      <span class="logo" aria-hidden="true">
        <svg viewBox="0 0 24 24" width="24" height="24"><path fill="#fff" d="M3.4 11.4 20 5c.8-.3 1.5.2 1.2 1.3l-2.8 13.2c-.2.9-.8 1.1-1.5.7l-4.200-3.100-2 2c-.3.2-.5.4-.9.4l.3-4.300 7.800-7.100c.3-.3-.1-.5-.5-.2l-9.700 6.100-4.100-1.300c-.9-.3-.9-.9-.2-1.300z" /></svg>
      </span>
      <div class="t">
        <h2 id="tg-title">{{ chat ? chat.title : "Telegram" }}</h2>
        <p v-if="chat">
          {{ KIND[chat.type] ?? "Chat" }}<template v-if="chat.handle"> · @{{ chat.handle }}</template>
          · {{ chat.last_sent_at ? `last message ${timeAgo(chat.last_sent_at)}` : `connected ${timeAgo(chat.connected_at)}` }}
        </p>
        <p v-else>Get alerts and status reports in a channel, group or direct chat.</p>
      </div>
      <button v-if="state?.configured && !state.bot_error && !chat && !pending && canManage" type="button" class="primary" :disabled="!!busy" @click="start">
        {{ busy === "link" ? "Starting…" : "Connect Telegram" }}
      </button>
      <span v-else-if="chat" class="pill" :class="{ bad: chat.last_error }">{{ chat.last_error ? "Not delivering" : "Connected" }}</span>
    </header>

    <p v-if="!state && !error" class="muted">Checking the connection…</p>
    <p v-if="state && !state.configured" class="muted box">
      No bot is set up on this Pulse server yet. Add <code>TELEGRAM_BOT_TOKEN</code> to the server's <code>.env</code> file and deploy again.
    </p>
    <p v-else-if="state?.bot_error" class="err">The Telegram bot is not answering: {{ state.bot_error }}</p>

    <!-- Linking -->
    <div v-if="pending" class="link">
      <ol>
        <li :class="{ done: pending.started_by }">
          <b>Open the bot and press Start</b>
          <span v-if="pending.started_by">Opened by {{ pending.started_by }}. Now choose where the messages go.</span>
          <span v-else>This tells @{{ state?.bot_username }} that you are the one connecting it.</span>
          <span class="go">
            <a :href="pending.direct_url" target="_blank" rel="noopener" :class="{ quiet: pending.started_by }">{{ pending.started_by ? "Open again" : "Open the bot" }}</a>
          </span>
        </li>
        <li>
          <b>Add it to your channel or group</b>
          <span>The bot offers these buttons too. It connects the moment you add it, and says so in the chat.</span>
          <span class="go">
            <a :href="pending.channel_url" target="_blank" rel="noopener" :class="{ quiet: !pending.started_by }">Add to a channel</a>
            <a :href="pending.group_url" target="_blank" rel="noopener" :class="{ quiet: !pending.started_by }">Add to a group</a>
          </span>
        </li>
        <li class="alt">
          <b>Already added the bot?</b>
          <span>Post this code in that chat instead. In a group, send <code>/start</code> and then the code.</span>
          <span class="code">
            <code>{{ pending.code }}</code>
            <button type="button" @click="copy">{{ copied ? "Copied" : "Copy" }}</button>
          </span>
        </li>
      </ol>
      <div class="wait">
        <i aria-hidden="true"></i>
        <span role="status">{{ pending.started_by ? "Waiting for you to add the bot." : "Waiting for you to open the bot." }} {{ minutesLeft }} {{ minutesLeft === 1 ? "minute" : "minutes" }} left.</span>
        <button type="button" class="ghost" :disabled="!!busy" @click="cancel">Cancel</button>
      </div>
      <p v-if="pending.error" class="err">{{ pending.error }}</p>
    </div>

    <!-- Connected -->
    <template v-if="chat && s && !pending">
      <p v-if="chat.last_error" class="err">{{ chat.last_error }}</p>
      <p v-if="props.rules === 0 && canManage" class="next">
        <span><b>Next: define an alert.</b> The chat is connected, but nothing can fire until there is a rule to watch.</span>
        <button type="button" class="primary" @click="$emit('define')">Define an alert</button>
      </p>
      <div class="cols">
        <fieldset :disabled="!canManage || !!busy">
          <div class="row">
            <div><b>Send alerts</b><span>When a rule starts firing</span></div>
            <ToggleSwitch :model-value="s.alerts_enabled" label="Send alerts" @update:model-value="(v) => set({ alerts_enabled: v })" />
          </div>
          <div class="row" :class="{ dim: !s.alerts_enabled }">
            <div><b>Say when it recovers</b><span>A follow-up once the alert clears</span></div>
            <ToggleSwitch :model-value="s.notify_recovery" label="Send recovery messages" :disabled="!s.alerts_enabled" @update:model-value="(v) => set({ notify_recovery: v })" />
          </div>
          <div class="row" :class="{ dim: !s.alerts_enabled }">
            <div><b>Which alerts</b></div>
            <CustomSelect :model-value="s.min_severity" label="Which alerts" min-width="190px" :options="LEVELS.map(([value, label]) => ({ value, label }))" :disabled="!s.alerts_enabled" @update:model-value="(v) => set({ min_severity: v as Severity })" />
          </div>
          <div class="row">
            <div><b>Status report</b></div>
            <CustomSelect :model-value="String(s.status_every_hours)" label="Status report" min-width="190px" :options="EVERY.map(([value, label]) => ({ value: String(value), label }))" @update:model-value="(v) => set({ status_every_hours: Number(v) })" />
          </div>
          <div v-if="s.status_every_hours > 1" class="row">
            <div><b>{{ s.status_every_hours === 24 ? "Send at" : "Starting from" }}</b><span>Your local time</span></div>
            <CustomSelect :model-value="localTime" label="Time of day" min-width="190px" :options="times" @update:model-value="setTime" />
          </div>
        </fieldset>

        <div class="phone" aria-hidden="true">
          <div class="bubble" :class="{ off: !s.alerts_enabled }"><b>🟠 High CPU</b>Warning on your server, what happened and since when<small>Example alert</small></div>
          <div class="bubble" :class="{ off: !s.alerts_enabled || !s.notify_recovery }"><b>🟢 High CPU</b>Back to normal, and how long it lasted<small>Example recovery</small></div>
          <div class="bubble" :class="{ off: !s.status_every_hours }"><b>📊 Server status</b>CPU, RAM, disk, containers and firing alerts for each server<small>Example report</small></div>
        </div>
      </div>

      <footer v-if="canManage">
        <button type="button" class="ghost" :disabled="!!busy" @click="send('test')">{{ busy === "test" ? "Sending…" : "Send a test" }}</button>
        <button type="button" class="ghost" :disabled="!!busy" @click="send('status')">{{ busy === "status" ? "Sending…" : "Send status now" }}</button>
        <button type="button" class="ghost" :disabled="!!busy" @click="start">Use another chat</button>
        <button v-if="!confirmOff" type="button" class="ghost danger" @click="confirmOff = true">Disconnect</button>
        <template v-else>
          <button type="button" class="ghost danger solid" :disabled="!!busy" @click="disconnect">Stop sending to {{ chat.title }}</button>
          <button type="button" class="ghost" @click="confirmOff = false">Keep</button>
        </template>
      </footer>
    </template>

    <p v-if="error" class="err" role="alert">{{ error }}</p>
    <p v-if="done" class="ok" role="status">{{ done }}</p>
  </section>
</template>

<style scoped>
.tg {
  --tg: #2aa1e0;
  margin-bottom: 28px;
  padding: 18px;
  border-radius: 18px;
  border: 1px solid color-mix(in srgb, var(--tg) 38%, var(--pulse-border));
  background:
    radial-gradient(circle at 0 0, color-mix(in srgb, var(--tg) 20%, transparent), transparent 340px),
    var(--pulse-surface);
}
header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px 14px;
}
.logo {
  display: grid;
  place-items: center;
  width: 46px;
  height: 46px;
  flex-shrink: 0;
  border-radius: 50%;
  background: linear-gradient(#37b3f0, #1f8fce);
}
.t {
  flex: 1 1 180px;
  min-width: 0;
}
h2 {
  margin: 0;
  font-size: 17px;
  font-weight: 700;
  overflow-wrap: anywhere;
}
.t p {
  margin: 2px 0 0;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.primary,
.ghost {
  height: 40px;
  padding: 0 16px;
  border-radius: 11px;
  font-size: 13px;
  cursor: pointer;
}
.primary {
  border: 0;
  background: #1c84c0;
  color: #fff;
  font-weight: 700;
}
.primary:hover {
  background: #1a78af;
}
.ghost {
  border: 1px solid var(--pulse-border);
  background: var(--pulse-surface);
  color: var(--pulse-text);
}
.ghost:hover:not(:disabled) {
  border-color: var(--tg);
}
.danger {
  color: var(--pulse-down);
}
.danger.solid {
  border-color: var(--pulse-down);
}
button:disabled {
  opacity: 0.55;
  cursor: default;
}
.pill {
  padding: 5px 11px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--pulse-healthy) 16%, transparent);
  color: var(--pulse-healthy);
  font-size: 12px;
  font-weight: 700;
}
.pill.bad {
  background: color-mix(in srgb, var(--pulse-down) 16%, transparent);
  color: var(--pulse-down);
}
.muted,
.err,
.ok {
  margin: 14px 0 0;
  font-size: 13px;
  line-height: 1.55;
}
.muted {
  color: var(--pulse-text-muted);
}
.err {
  color: var(--pulse-down);
}
.ok {
  color: var(--pulse-healthy);
}
code {
  padding: 1px 6px;
  border-radius: 5px;
  background: var(--pulse-solid-2);
  color: var(--pulse-text);
}
.link ol {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr));
  gap: 14px;
  margin: 18px 0 14px;
  padding: 0;
  list-style: none;
  counter-reset: step;
}
.link li {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 15px;
  border-radius: 14px;
  background: var(--pulse-solid);
  border: 1px solid var(--pulse-border);
  counter-increment: step;
  font-size: 13px;
}
.link li.done {
  border-color: var(--pulse-healthy);
}
.link li.done b::before {
  content: "✓ ";
  color: var(--pulse-healthy);
}
.link li.alt {
  background: none;
  border-style: dashed;
}
.link .alt b::before {
  content: "";
}
.go a.quiet {
  background: transparent;
  box-shadow: inset 0 0 0 1px var(--pulse-border);
  color: var(--pulse-text);
}
.next {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 16px;
  margin: 16px 0 0;
  padding: 13px 15px;
  border-radius: 13px;
  background: color-mix(in srgb, var(--tg) 13%, var(--pulse-solid));
  font-size: 13.5px;
}
.next span {
  flex: 1 1 260px;
}
.link li b::before {
  content: counter(step) ". ";
  color: var(--tg);
}
.link li > span:not(.go):not(.code) {
  color: var(--pulse-text-muted);
}
.go {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
  margin-top: auto;
  padding-top: 9px;
}
.go a,
.code button {
  display: inline-flex;
  align-items: center;
  height: 38px;
  padding: 0 14px;
  border: 0;
  border-radius: 10px;
  background: #1c84c0;
  color: #fff;
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
}
.code {
  display: flex;
  gap: 7px;
  margin-top: auto;
  padding-top: 9px;
}
.code code {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  padding: 6px 11px;
  border-radius: 10px;
  overflow-wrap: anywhere;
  user-select: all;
}
.wait {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.wait span {
  flex: 1 1 200px;
}
.wait i {
  width: 16px;
  height: 16px;
  border-radius: 50%;
  border: 2px solid var(--pulse-border);
  border-top-color: var(--tg);
  animation: spin 0.8s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(1turn);
  }
}
.cols {
  display: grid;
  grid-template-columns: 1.35fr 1fr;
  gap: 24px;
  margin-top: 16px;
}
fieldset {
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  min-height: 54px;
  padding: 7px 0;
  border-bottom: 1px solid var(--pulse-border);
  font-size: 13.5px;
}
.row:last-child {
  border-bottom: 0;
}
.row.dim > :first-child {
  opacity: 0.55;
}
.row span:not(.sw) {
  display: block;
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.phone {
  align-self: center;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 16px;
  border-radius: 16px;
  background: color-mix(in srgb, var(--tg) 13%, var(--pulse-solid));
}
.bubble {
  max-width: 92%;
  padding: 9px 12px;
  border-radius: 14px 14px 14px 4px;
  background: var(--pulse-solid);
  font-size: 12.5px;
  line-height: 1.45;
  transition: opacity 0.2s;
}
.bubble b,
.bubble small {
  display: block;
}
.bubble small {
  color: var(--pulse-text-muted);
  font-size: 11px;
}
.bubble.off {
  opacity: 0.28;
  text-decoration: line-through;
}
footer {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 16px;
}
footer .danger {
  margin-left: auto;
}
@media (max-width: 760px) {
  .cols {
    grid-template-columns: 1fr;
  }
  .primary {
    width: 100%;
  }
  footer .ghost {
    flex: 1 1 44%;
    margin: 0;
  }
}
@media (prefers-reduced-motion: reduce) {
  .wait i {
    animation-duration: 2.5s;
  }
}
</style>
