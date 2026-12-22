<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { useAuthStore } from "@/stores/auth";
import { useServersStore } from "@/stores/servers";
import { api, ApiError } from "@/api/client";
import type { AccountSession, AuditEntry, Profile, TelegramState } from "@/api/types";
import LinkSignIn from "@/components/LinkSignIn.vue";
import PageHeader from "@/components/PageHeader.vue";
import PasswordField from "@/components/PasswordField.vue";
import ServerName from "@/components/ServerName.vue";
import ToggleSwitch from "@/components/ToggleSwitch.vue";
import UpdatesPanel from "@/components/UpdatesPanel.vue";
import UserAvatar from "@/components/UserAvatar.vue";
import { timeAgo } from "@/lib/format";
import { reduceMotion, setReduceMotion, setThemePref, themePref, type ThemePref } from "@/lib/theme";

const auth = useAuthStore();
const servers = useServersStore();
const route = useRoute();
const router = useRouter();

// --- tabs ---

const TABS = [
  { id: "profile", label: "Profile" },
  { id: "security", label: "Security" },
  { id: "servers", label: "Servers" },
  { id: "notifications", label: "Notifications" },
  { id: "appearance", label: "Appearance" },
  { id: "activity", label: "Activity", perm: "audit.read" },
  { id: "updates", label: "Updates" },
  { id: "about", label: "About" },
];
const tabs = computed(() => TABS.filter((t) => !t.perm || auth.can(t.perm)));
const tab = computed(() => tabs.value.find((t) => t.id === route.query.tab)?.id ?? "profile");

const message = (e: unknown, fallback: string) => (e instanceof ApiError ? e.message : fallback);
const date = (iso?: string) =>
  iso ? new Date(iso).toLocaleDateString(undefined, { year: "numeric", month: "long", day: "numeric" }) : "";

// --- profile ---

const profile = ref<Profile | null>(null);
const profileError = ref("");
const name = ref("");
const nameBusy = ref(false);
const nameNote = ref("");
const PROVIDERS: Record<string, string> = { google: "Google", telegram: "Telegram" };
const provider = (p: string) => PROVIDERS[p] ?? p.charAt(0).toUpperCase() + p.slice(1);

async function loadProfile() {
  try {
    profile.value = await api.profile();
    name.value = profile.value.name;
  } catch (e) {
    profileError.value = message(e, "Could not load your profile");
  }
}
async function saveName() {
  nameBusy.value = true;
  nameNote.value = profileError.value = "";
  try {
    auth.session = await api.updateProfile(name.value.trim());
    name.value = auth.session.name;
    if (profile.value) profile.value.name = auth.session.name;
    nameNote.value = "Name saved.";
  } catch (e) {
    profileError.value = message(e, "Could not save your name");
  } finally {
    nameBusy.value = false;
  }
}

// Back from adding a sign-in method: say how it went, then clean the address.
const canLink = ref(false);
const linkNote = ref("");
const linkError = ref("");
const LINK_ERRORS: Record<string, string> = {
  cancelled: "Nothing was added.",
  shared: "That sign-in belongs to an account other people use too, so the two cannot be combined.",
  password: "That sign-in belongs to an account with its own email and password. Sign in to that account and add this one from there.",
  busy: "A routine is running on one of that account's servers. Try again when it has finished.",
};
function readLinkResult() {
  const { linked, link_error: failed, provider: by } = route.query;
  if (linked === undefined && failed === undefined) return;
  const who = provider(String(by ?? ""));
  if (failed !== undefined) linkError.value = LINK_ERRORS[String(failed)] ?? `${who} could not be added. Try again.`;
  else {
    const n = Number(linked) || 0;
    linkNote.value = `${who} now opens this account.` + (n ? ` ${n} ${n === 1 ? "server" : "servers"} moved here with it.` : "");
  }
  router.replace({ query: { tab: "profile" } });
}
onMounted(readLinkResult);

// --- sessions ---

const sessions = ref<AccountSession[]>([]);
const sessionsError = ref("");
const revoking = ref("");

// Enough of the user agent to tell "my phone" from "the office PC".
function device(ua: string): string {
  if (!ua) return "Unknown device";
  const os = /iPhone/.test(ua) ? "iPhone" : /iPad/.test(ua) ? "iPad" : /Android/.test(ua) ? "Android" : /Windows/.test(ua) ? "Windows" : /Mac OS X/.test(ua) ? "Mac" : /CrOS/.test(ua) ? "ChromeOS" : /Linux/.test(ua) ? "Linux" : "";
  const browser = /Edg\//.test(ua) ? "Edge" : /OPR\//.test(ua) ? "Opera" : /Firefox\/|FxiOS/.test(ua) ? "Firefox" : /Chrome\/|CriOS/.test(ua) ? "Chrome" : /Safari\//.test(ua) ? "Safari" : "";
  return [browser, os].filter(Boolean).join(" on ") || ua.slice(0, 40);
}
async function loadSessions() {
  try {
    sessions.value = ((await api.accountSessions()).data ?? []).sort((a, b) => Number(b.current) - Number(a.current));
    sessionsError.value = "";
  } catch (e) {
    sessionsError.value = message(e, "Could not load your sessions");
  }
}
async function revoke(id: string) {
  revoking.value = id;
  try {
    await api.revokeSession(id);
    await loadSessions();
  } catch (e) {
    sessionsError.value = message(e, "Could not sign that session out");
  } finally {
    revoking.value = "";
  }
}

// --- enrolling a server ---

const token = ref("");
const expires = ref(0);
const tokenError = ref("");
const generating = ref(false);
const copied = ref(false);
const now = ref(Date.now());
const clock = window.setInterval(() => (now.value = Date.now()), 1000);
onBeforeUnmount(() => clearInterval(clock));

const secondsLeft = computed(() => Math.max(0, Math.round((expires.value - now.value) / 1000)));
const command = computed(
  () => `sudo PULSE_API_URL=${window.location.origin} bash installer/install.sh --mode cloud --enrollment-token ${token.value}`,
);
async function generateToken() {
  generating.value = true;
  tokenError.value = "";
  try {
    const r = await api.createEnrollmentToken();
    token.value = r.enrollment_token;
    now.value = Date.now();
    expires.value = new Date(r.expires_at).getTime();
  } catch (e) {
    tokenError.value = message(e, "Could not create a token");
  } finally {
    generating.value = false;
  }
}
async function copyCommand() {
  try {
    await navigator.clipboard.writeText(command.value);
    copied.value = true;
    setTimeout(() => (copied.value = false), 1800);
  } catch {
    tokenError.value = "The browser blocked copying. Select the command and copy it by hand.";
  }
}

// --- notifications, activity ---

const telegram = ref<TelegramState | null>(null);
const audit = ref<AuditEntry[]>([]);
const auditError = ref("");
const auditLoading = ref(false);
const ACTIONS: Record<string, string> = {
  "auth.login": "Signed in",
  "auth.login.oidc": "Signed in",
  "account.email_change": "Changed the email address",
  "account.password_change": "Changed the password",
  "account.sessions_revoke": "Signed out other sessions",
  "account.identity_link": "Added a sign-in method",
  "ssh.login_save": "Saved an SSH key to the account",
  "ssh.login_forget": "Forgot a saved SSH key",
  "agent.enroll": "Server connected",
  "agent.reenroll": "Server reconnected",
  "agent.revoke": "Server access revoked",
  "agent.enrollment_token.create": "Created an enrollment token",
  "alert.create": "Created an alert rule",
  "alert.update": "Changed an alert rule",
  "alert.delete": "Deleted an alert rule",
  "security.scan.start": "Started a security scan",
  "server.delete": "Removed a server",
  "setup.complete": "Set up Pulse",
  "ssh.connect": "Opened an SSH session",
  "ssh.disconnect": "Closed an SSH session",
  "ssh.setup": "Set up SSH access",
  "telegram.connect": "Connected Telegram",
  "telegram.disconnect": "Disconnected Telegram",
  "telegram.settings": "Changed Telegram settings",
};
async function loadAudit() {
  auditLoading.value = true;
  try {
    audit.value = (await api.auditLog(100)).data ?? [];
    auditError.value = "";
  } catch (e) {
    auditError.value = message(e, "Could not load the activity log");
  } finally {
    auditLoading.value = false;
  }
}

watch(
  tab,
  (t) => {
    if (t === "security") loadSessions();
    if (t === "activity") loadAudit();
    if (t === "notifications") api.telegram().then((s) => (telegram.value = s)).catch(() => undefined);
  },
  { immediate: true },
);
onMounted(loadProfile);

// --- appearance ---

const theme = ref<ThemePref>(themePref());
const calm = ref(reduceMotion());
watch(calm, setReduceMotion);
function pickTheme(t: ThemePref) {
  theme.value = t;
  setThemePref(t);
}

async function signOut() {
  await auth.logout();
  router.push({ name: "login" });
}

// --- Security / account -----------------------------------------------------
// Both forms re-verify the current password server-side. Changing the password
// also rotates every session the account holds, so any other signed-in browser
// is signed out; this one gets a fresh cookie in the same response.
//
// They are shown only for accounts that HAVE a password. On Pulse Cloud people
// sign in with Google or Telegram and have none, so there is nothing here to
// verify against and nothing to change — those accounts get a pointer to the
// provider instead of a form that could only ever fail.

const MIN_PASSWORD = 12;

const hasPassword = computed(() => auth.session?.has_password ?? false);

const emailForm = ref({ email: "", current: "" });
const emailBusy = ref(false);
const emailError = ref("");
const emailDone = ref("");

const pwForm = ref({ current: "", next: "", confirm: "" });
const pwBusy = ref(false);
const pwError = ref("");
const pwDone = ref("");

const canChangeEmail = computed(
  () =>
    !emailBusy.value &&
    emailForm.value.email.trim().length > 0 &&
    emailForm.value.email.trim() !== auth.session?.email &&
    emailForm.value.current.length > 0,
);

const canChangePassword = computed(
  () =>
    !pwBusy.value &&
    pwForm.value.current.length > 0 &&
    pwForm.value.next.length >= MIN_PASSWORD &&
    pwForm.value.next === pwForm.value.confirm &&
    pwForm.value.next !== pwForm.value.current,
);

async function changeEmail() {
  if (!canChangeEmail.value) return;
  emailBusy.value = true;
  emailError.value = "";
  emailDone.value = "";
  try {
    auth.session = await api.updateEmail(emailForm.value.current, emailForm.value.email.trim());
    emailDone.value = "Email updated.";
    emailForm.value = { email: "", current: "" };
  } catch (e) {
    emailError.value = e instanceof ApiError ? e.message : "Could not update the email address";
  } finally {
    emailBusy.value = false;
  }
}

async function changePassword() {
  if (!canChangePassword.value) return;
  pwBusy.value = true;
  pwError.value = "";
  pwDone.value = "";
  try {
    auth.session = await api.updatePassword(pwForm.value.current, pwForm.value.next);
    pwDone.value = "Password updated. Other sessions have been signed out.";
    loadSessions();
    pwForm.value = { current: "", next: "", confirm: "" };
  } catch (e) {
    pwError.value = e instanceof ApiError ? e.message : "Could not update the password";
    // A 401 whose message asks for a re-login means the password DID change but
    // the replacement cookie never arrived; drop the stale session locally.
    if (e instanceof ApiError && e.status === 401 && e.message.includes("sign in again")) {
      auth.session = null;
    }
  } finally {
    pwBusy.value = false;
  }
}
</script>

<template>
  <div class="settings">
    <PageHeader title="Settings" />

    <nav class="tabs" aria-label="Settings sections">
      <RouterLink v-for="t in tabs" :key="t.id" :to="{ query: { tab: t.id } }" replace :class="{ on: tab === t.id }" :aria-current="tab === t.id ? 'page' : undefined">{{ t.label }}</RouterLink>
    </nav>

    <!-- Profile -->
    <template v-if="tab === 'profile'">
      <section class="hero">
        <UserAvatar :size="76" />
        <div>
          <h2>{{ auth.session?.name || auth.session?.email || "Your account" }}</h2>
          <p v-if="auth.session?.name && auth.session?.email">{{ auth.session.email }}</p>
          <p><span class="role">{{ auth.session?.role }}</span><template v-if="profile"> Member since {{ date(profile.created_at) }}</template></p>
        </div>
        <button type="button" class="btn btn-glass out" @click="signOut">Sign out</button>
      </section>
      <section class="block">
        <h3>Display name</h3>
        <form class="inline" @submit.prevent="saveName">
          <input v-model="name" class="input" maxlength="80" autocomplete="name" placeholder="Your name" aria-label="Display name" />
          <button class="btn btn-primary" :disabled="nameBusy || !profile || name.trim() === profile.name">{{ nameBusy ? "Saving…" : "Save name" }}</button>
        </form>
        <p v-if="profileError" class="err">{{ profileError }}</p>
        <p v-if="nameNote" class="ok" role="status">{{ nameNote }}</p>
      </section>
      <section class="block">
        <h3>How you sign in</h3>
        <ul class="rows">
          <li v-if="hasPassword"><div><b>Email and password</b><span>{{ auth.session?.email }}</span></div></li>
          <li v-for="i in profile?.identities ?? []" :key="i.provider"><div><b>{{ provider(i.provider) }}</b><span>Linked {{ date(i.created_at) }}</span></div></li>
        </ul>
        <p v-if="linkNote" class="ok" role="status">{{ linkNote }}</p>
        <p v-if="linkError" class="err" role="alert">{{ linkError }}</p>
        <LinkSignIn class="add-way" @available="canLink = $event" />
        <p v-if="canLink" class="hint">Every method listed here opens this same account, on any device. If the one you add already has an account of its own, that account's servers, history and settings move here and it is closed.</p>
        <p class="hint">Your photo comes from Google or Telegram and refreshes each time you sign in with them.</p>
      </section>
    </template>

    <!-- Security -->
    <template v-else-if="tab === 'security'">
      <section class="block">
        <div class="h-row">
          <h3>Where you're signed in</h3>
          <button v-if="sessions.length > 1" type="button" class="btn btn-danger" :disabled="!!revoking" @click="revoke('others')">Sign out everywhere else</button>
        </div>
        <ul class="rows">
          <li v-for="x in sessions" :key="x.id">
            <div>
              <b>{{ device(x.user_agent) }}<em v-if="x.current">This device</em></b>
              <span>{{ [x.ip, x.created_at && `signed in ${timeAgo(x.created_at)}`, `expires ${date(x.expires_at)}`].filter(Boolean).join(" · ") }}</span>
            </div>
            <button v-if="!x.current" type="button" class="btn btn-glass" :disabled="!!revoking" @click="revoke(x.id)">{{ revoking === x.id ? "Signing out…" : "Sign out" }}</button>
          </li>
        </ul>
        <p v-if="sessionsError" class="err">{{ sessionsError }}</p>
      </section>

      <section v-if="!hasPassword" class="block">
        <h3>Password</h3>
        <p class="hint">You sign in through {{ profile?.identities.map((i) => provider(i.provider)).join(" or ") || "an identity provider" }}, so there is no Pulse password to change. Manage your password and two-step verification there.</p>
      </section>
      <div v-else class="two">
        <section class="block">
          <h3>Password</h3>
          <form class="stack" @submit.prevent="changePassword">
            <label>Current password<PasswordField v-model="pwForm.current" autocomplete="current-password" /></label>
            <label>New password<PasswordField v-model="pwForm.next" autocomplete="new-password" /></label>
            <label>Repeat new password<PasswordField v-model="pwForm.confirm" autocomplete="new-password" /></label>
            <p class="hint">At least {{ MIN_PASSWORD }} characters. Changing it signs out every other session.</p>
            <p v-if="pwForm.confirm && pwForm.next !== pwForm.confirm" class="err">Both passwords must match.</p>
            <button class="btn btn-primary" :disabled="!canChangePassword">{{ pwBusy ? "Saving…" : "Update password" }}</button>
            <p v-if="pwError" class="err">{{ pwError }}</p>
            <p v-if="pwDone" class="ok" role="status">{{ pwDone }}</p>
          </form>
        </section>
        <section class="block">
          <h3>Email address</h3>
          <form class="stack" @submit.prevent="changeEmail">
            <label>New email<input v-model="emailForm.email" class="input" type="email" autocomplete="email" :placeholder="auth.session?.email" /></label>
            <label>Current password<PasswordField v-model="emailForm.current" autocomplete="current-password" /></label>
            <button class="btn btn-primary" :disabled="!canChangeEmail">{{ emailBusy ? "Saving…" : "Update email" }}</button>
            <p v-if="emailError" class="err">{{ emailError }}</p>
            <p v-if="emailDone" class="ok" role="status">{{ emailDone }}</p>
          </form>
        </section>
      </div>
    </template>

    <!-- Servers -->
    <template v-else-if="tab === 'servers'">
      <section class="block">
        <h3>Connect another server</h3>
        <p class="hint">Create a one-time token, then run the command in a copy of the Pulse repository on that server.</p>
        <button type="button" class="btn btn-primary" :disabled="generating" @click="generateToken">{{ generating ? "Creating…" : token ? "Create a new token" : "Create token" }}</button>
        <template v-if="token">
          <div class="cmd" :class="{ dead: !secondsLeft }"><code>{{ command }}</code><button type="button" :disabled="!secondsLeft" @click="copyCommand">{{ copied ? "Copied" : "Copy" }}</button></div>
          <p class="hint">{{ secondsLeft ? `Works once, for ${Math.floor(secondsLeft / 60)}:${String(secondsLeft % 60).padStart(2, "0")} more.` : "This token has expired. Create a new one." }}</p>
        </template>
        <p v-if="tokenError" class="err">{{ tokenError }}</p>
      </section>
      <section class="block">
        <div class="h-row"><h3>Connected servers</h3><RouterLink class="btn btn-glass" :to="{ name: 'servers' }">Manage servers</RouterLink></div>
        <ul class="rows">
          <li v-for="x in servers.list" :key="x.id">
            <div><b><ServerName :server="x" /></b><span>{{ x.last_seen_at ? `Last seen ${timeAgo(x.last_seen_at)}` : "Not seen yet" }}</span></div>
            <RouterLink class="btn btn-glass" :to="{ name: 'server-detail', params: { id: x.id } }">Open</RouterLink>
          </li>
        </ul>
        <p v-if="!servers.list.length" class="hint">No servers connected yet.</p>
      </section>
    </template>

    <!-- Notifications -->
    <section v-else-if="tab === 'notifications'" class="block">
      <h3>Telegram</h3>
      <p class="hint">
        <template v-if="telegram?.chat">Alerts and status reports go to <b>{{ telegram.chat.title }}</b>.</template>
        <template v-else-if="telegram && !telegram.configured">This Pulse server has no Telegram bot configured.</template>
        <template v-else>Send alerts and status reports to a Telegram channel, group or direct chat.</template>
      </p>
      <p v-if="telegram?.chat?.last_error" class="err">{{ telegram.chat.last_error }}</p>
      <RouterLink class="btn btn-primary" :to="{ name: 'alerts' }">{{ telegram?.chat ? "Change what is sent" : "Set up in Alerts" }}</RouterLink>
    </section>

    <!-- Appearance -->
    <section v-else-if="tab === 'appearance'" class="block">
      <h3>Theme</h3>
      <div class="themes" role="radiogroup" aria-label="Theme">
        <button v-for="t in (['dark', 'light', 'system'] as const)" :key="t" type="button" role="radio" :aria-checked="theme === t" :class="{ on: theme === t }" @click="pickTheme(t)">
          <span class="mock" :class="t" aria-hidden="true"><i></i><i></i><i></i></span>
          {{ { dark: "Dark", light: "Light", system: "Match my device" }[t] }}
        </button>
      </div>
      <ul class="rows">
        <li><div><b>Reduce motion</b><span>Turns off animations in the dashboard</span></div><ToggleSwitch v-model="calm" label="Reduce motion" /></li>
      </ul>
      <p class="hint">The theme follows your account. Reduced motion stays on this device.</p>
    </section>

    <!-- Activity -->
    <section v-else-if="tab === 'activity'" class="block">
      <div class="h-row"><h3>Recent activity</h3><button type="button" class="btn btn-glass" :disabled="auditLoading" @click="loadAudit">{{ auditLoading ? "Loading…" : "Refresh" }}</button></div>
      <p v-if="auditError" class="err">{{ auditError }}</p>
      <ul class="rows log">
        <li v-for="a in audit" :key="a.id">
          <i :class="{ bad: a.result !== 'success' }" aria-hidden="true"></i>
          <div><b>{{ ACTIONS[a.action] ?? a.action }}<em v-if="a.result !== 'success'" class="bad">{{ a.result }}</em></b><span>{{ [a.actor, a.ip].filter(Boolean).join(" · ") }}</span></div>
          <time :datetime="a.ts" :title="new Date(a.ts).toLocaleString()">{{ timeAgo(a.ts) }}</time>
        </li>
      </ul>
      <p v-if="!audit.length && !auditLoading && !auditError" class="hint">Nothing recorded yet.</p>
    </section>

    <UpdatesPanel v-else-if="tab === 'updates'" />

    <!-- About -->
    <template v-else>
      <section class="block">
        <h3>What Pulse can change</h3>
        <p class="hint">The agent on your servers only reads. It never runs commands, edits configuration or restarts anything. Changes happen only over SSH, and only when you start them: the SSH console, a routine, or an update of Pulse.</p>
      </section>
      <section class="block">
        <h3>Your access</h3>
        <p class="hint">You are {{ auth.session?.role === "viewer" ? "a" : "an" }} {{ auth.session?.role }}. Your permissions:</p>
        <div class="perms"><span v-for="p in auth.session?.permissions" :key="p">{{ p }}</span></div>
      </section>
      <section class="block"><h3>Source code and help</h3><p class="hint"><RouterLink to="/docs">Documentation</RouterLink></p><p class="hint"><a href="https://github.com/Frixorg/Pulse-Frix" target="_blank" rel="noopener">Frixorg/Pulse-Frix on GitHub</a></p></section>
    </template>
  </div>
</template>

<style scoped>
.add-way {
  margin-top: 14px;
}
.settings {
  max-width: 860px;
}
.tabs {
  display: flex;
  gap: 4px;
  margin-bottom: 24px;
  overflow-x: auto;
  scrollbar-width: none;
  border-bottom: 1px solid var(--pulse-border);
}
.tabs a {
  flex-shrink: 0;
  padding: 10px 13px 12px;
  font-size: 13.5px;
  color: var(--pulse-text-muted);
  border-bottom: 2px solid transparent;
}
.tabs a:hover {
  color: var(--pulse-text);
}
.tabs a:focus-visible {
  outline-offset: -2px;
}
.tabs .on {
  color: var(--pulse-text);
  font-weight: 700;
  border-color: var(--pulse-accent);
}
.hero {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 18px;
  margin-bottom: 14px;
  padding: 22px;
  border-radius: 20px;
  background:
    radial-gradient(circle at 60px 50%, color-mix(in srgb, var(--pulse-accent) 20%, transparent), transparent 260px),
    var(--pulse-surface);
  border: 1px solid var(--pulse-border);
}
.hero h2 {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  overflow-wrap: anywhere;
}
.hero > div {
  flex: 1 1 200px;
  min-width: 0;
}
.hero p {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--pulse-text-muted);
  overflow-wrap: anywhere;
}
.role,
.rows em {
  padding: 2px 8px;
  border-radius: 6px;
  background: color-mix(in srgb, var(--pulse-accent) 16%, transparent);
  color: var(--pulse-accent);
  font-size: 11.5px;
  font-style: normal;
  font-weight: 700;
}
.role {
  text-transform: capitalize;
  margin-right: 6px;
}
.block {
  margin-bottom: 14px;
  padding: 20px 22px;
  border-radius: 16px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-surface);
}
.block h3 {
  margin: 0 0 12px;
  font-size: 16px;
  font-weight: 700;
}
.h-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}
.h-row h3 {
  margin: 0;
}
.two {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 320px), 1fr));
  gap: 0 14px;
}
.inline {
  display: flex;
  gap: 8px;
}
.stack {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
}
.stack label {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.hint,
.err,
.ok {
  margin: 10px 0;
  font-size: 13px;
  line-height: 1.6;
}
.hint {
  color: var(--pulse-text-muted);
}
.hint b {
  color: var(--pulse-text);
}
.hint a {
  color: var(--pulse-accent);
  text-decoration: underline;
  text-underline-offset: 3px;
}
.block > .hint:last-child {
  margin-bottom: 0;
}
.err {
  color: var(--pulse-down);
}
.ok {
  color: var(--pulse-healthy);
}
.btn {
  justify-content: center;
  white-space: nowrap;
}
.btn:disabled {
  opacity: 0.5;
  cursor: default;
  transform: none;
}
:global(html.light .settings .btn-danger) {
  color: #b91c1c;
}
.rows {
  margin: 0;
  padding: 0;
  list-style: none;
}
.rows li {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 11px 0;
  border-bottom: 1px solid var(--pulse-border);
}
.rows li:last-child {
  border-bottom: 0;
}
.rows li > div {
  flex: 1;
  min-width: 0;
}
.rows b {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  font-size: 13.5px;
}
.rows span {
  font-size: 12.5px;
  color: var(--pulse-text-muted);
  overflow-wrap: anywhere;
}
.rows em.bad {
  background: color-mix(in srgb, var(--pulse-down) 16%, transparent);
  color: var(--pulse-down);
}
.log i {
  width: 8px;
  height: 8px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--pulse-healthy);
}
.log i.bad {
  background: var(--pulse-down);
}
.log time {
  font-size: 12px;
  color: var(--pulse-text-muted);
  white-space: nowrap;
}
.cmd {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin-top: 14px;
  padding: 12px 14px;
  border-radius: 12px;
  background: var(--pulse-solid-2);
  border: 1px solid var(--pulse-border);
  font-size: 12.5px;
}
.cmd code {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
  user-select: all;
}
.cmd button {
  border: 0;
  background: none;
  color: var(--pulse-accent);
  font-weight: 700;
  cursor: pointer;
}
.cmd.dead {
  opacity: 0.5;
}
.themes {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
  gap: 12px;
  margin-bottom: 8px;
}
.themes button {
  padding: 8px 8px 11px;
  border-radius: 14px;
  border: 2px solid var(--pulse-border);
  background: none;
  color: var(--pulse-text);
  font-size: 13px;
  cursor: pointer;
}
.themes .on {
  border-color: var(--pulse-accent);
  font-weight: 700;
}
.mock {
  display: flex;
  flex-direction: column;
  gap: 6px;
  height: 78px;
  margin-bottom: 9px;
  padding: 12px;
  border-radius: 9px;
  background: #06070a;
}
.mock i {
  height: 9px;
  border-radius: 4px;
  background: #232833;
}
.mock i:first-child {
  width: 45%;
  background: #c7f542;
}
.mock.light {
  background: #eef1f6;
}
.mock.light i:not(:first-child) {
  background: #fff;
}
.mock.light i:first-child {
  background: #4f7a00;
}
.mock.system {
  background: linear-gradient(115deg, #06070a 50%, #eef1f6 50%);
}
.mock.system i:not(:first-child) {
  background: #7e8797;
}
.perms {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.perms span {
  padding: 3px 9px;
  border-radius: 7px;
  background: var(--pulse-surface-2);
  font-size: 12px;
}
@media (max-width: 640px) {
  .block,
  .hero {
    padding: 16px;
  }
  .out {
    width: 100%;
  }
}
</style>
