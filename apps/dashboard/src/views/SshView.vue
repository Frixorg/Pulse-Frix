<script setup lang="ts">
import { ref, computed, watch, onMounted, onBeforeUnmount, onActivated, nextTick } from "vue";
import { storeToRefs } from "pinia";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { WebLinksAddon } from "@xterm/addon-web-links";
import "@xterm/xterm/css/xterm.css";
import { useServersStore } from "@/stores/servers";
import { api, sshSocketURL, sshStreamURL, sshInputURL, ApiError } from "@/api/client";
import type { SSHCapabilities, SSHAuthMethod, SSHLogin, SSHSetupResult, SSHSetupStep, Resource } from "@/api/types";
import {
  dropLocalKey, isFor, localKey, pinHostKey, pinnedHostKey, saveLocalKey, saveSshProfile, sshProfile, type AuthMode,
} from "@/lib/ssh";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import CheckBox from "@/components/CheckBox.vue";
import PasswordField from "@/components/PasswordField.vue";
import BrandMark from "@/components/BrandMark.vue";

// Named so AppShell can keep this view alive: a live terminal must not be
// torn down just because the operator looked at another page.
defineOptions({ name: "SshView" });

const servers = useServersStore();
const { selected } = storeToRefs(servers);

// --- capabilities -----------------------------------------------------------

const caps = ref<SSHCapabilities | null>(null);
const capsLoading = ref(true);

async function loadCaps() {
  capsLoading.value = true;
  try {
    caps.value = await api.sshCapabilities();
  } catch {
    caps.value = { enabled: false, reason: "Could not reach the API.", default_port: 22, can_use: false };
  } finally {
    capsLoading.value = false;
  }
}

// --- connection form --------------------------------------------------------

type Phase = "idle" | "connecting" | "connected" | "reconnecting" | "ended";

// The mode "pulse" means: use the key Pulse installed on this host during setup,
// so the operator types nothing at all.

const phase = ref<Phase>("idle");
const host = ref("");
const port = ref(22);
const username = ref("root");
const authMode = ref<AuthMode>("password");
const password = ref("");
const privateKey = ref("");
const passphrase = ref("");
const remember = ref(true);

// What actually goes on the wire: a Pulse-installed key is still key auth.
const authMethod = computed<SSHAuthMethod>(() => (authMode.value === "password" ? "password" : "key"));

const error = ref("");
const errorCode = ref("");
const seenFingerprint = ref(""); // what the API reported on a mismatch
const fingerprint = ref(""); // the live session's host key
const firstConnection = ref(false);

function readJSON<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as T) : fallback;
  } catch {
    return fallback;
  }
}
function writeJSON(key: string, value: unknown) {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    /* quota — the profile is a convenience, not state we depend on */
  }
}

// Connection details (never secrets) are remembered per server with the account,
// so the second visit is one click on any device.
function loadProfile() {
  restoring = true;
  try {
    applyProfile();
  } finally {
    // Let the assignments settle before the watcher listens again.
    nextTick(() => {
      restoring = false;
    });
  }
}

function applyProfile() {
  const p = selected.value ? sshProfile(selected.value.id) : undefined;
  if (p) {
    host.value = p.host;
    port.value = p.port || 22;
    username.value = p.username || "root";
    authMode.value = p.authMethod === "key" || p.authMethod === "pulse" ? p.authMethod : "password";
    if (authMode.value === "pulse" && !hasKey.value) authMode.value = "password";
    return;
  }
  // Sensible default: the hostname the agent reported for this server.
  host.value = selected.value?.hostname ?? "";
  port.value = 22;
  username.value = "root";
  authMode.value = "password";
}
function saveProfile() {
  if (!selected.value) return;
  // Unticking the box is an instruction to forget, not just to stop saving.
  saveSshProfile(
    selected.value.id,
    remember.value ? { host: host.value, port: port.value, username: username.value, authMethod: authMode.value } : undefined,
  );
}

// Persist as the operator types, not only after a successful connect: a first
// attempt that fails is exactly when you least want to retype the details.
// `restoring` stops the watcher echoing values straight back while loading.
let restoring = false;
watch([host, port, username, authMode, remember], () => {
  if (restoring) return;
  saveProfile();
});

// Host-key pinning: trust on first use, then refuse a changed key until the
// operator explicitly accepts it.
function pinName() {
  return `${host.value}:${port.value}`;
}
const pinnedKey = () => pinnedHostKey(pinName());
const pinKey = (fp: string) => pinHostKey(pinName(), fp);
// Accepts exactly the key that was shown, nothing else the host may offer next.
function forgetKey() {
  pinKey(seenFingerprint.value);
  errorCode.value = "";
  error.value = "";
}

// --- keys Pulse installed on the host -----------------------------------------

// The private key Pulse generated during setup is kept encrypted with the
// account, so it signs in from every device and never comes back to a browser.
// Without a secret on the API to encrypt it, it stays in this browser.
const accountLogin = ref<SSHLogin | null>(null);
const accountAvailable = ref(false);
const keyStoreVersion = ref(0); // bumped to re-read localStorage reactively

function keyName() {
  return `${username.value}@${host.value}:${port.value}`;
}
const inAccount = computed(() => isFor(accountLogin.value, host.value, port.value, username.value));
const storedKey = computed(() => {
  keyStoreVersion.value; // dependency
  return host.value && username.value ? localKey(keyName()) : "";
});
const hasKey = computed(() => inAccount.value || !!storedKey.value);

async function loadAccountLogin() {
  const id = selected.value?.id;
  accountLogin.value = null;
  if (!id) return;
  try {
    const got = await api.sshLogin(id);
    if (id !== selected.value?.id) return;
    accountAvailable.value = got.available;
    accountLogin.value = got.login;
  } catch {
    return; // no permission or no connection: the form still works
  }
  // Nothing typed or remembered for this server yet: use what is saved.
  const l = accountLogin.value;
  if (!l || sshProfile(id) || phase.value !== "idle") return;
  restoring = true;
  [host.value, port.value, username.value, authMode.value] = [l.host, l.port, l.username, "pulse"];
  nextTick(() => (restoring = false));
}

const keyBusy = ref(false);
const keyError = ref("");
async function saveKey(pem: string) {
  const id = selected.value?.id;
  if (!id) return;
  const name = keyName();
  keyBusy.value = true;
  keyError.value = "";
  try {
    const login = await api.saveSSHLogin(id, {
      host: host.value.trim(),
      port: Number(port.value) || 22,
      username: username.value.trim(),
      private_key: pem,
      known_fingerprint: pinnedKey() || undefined,
    });
    if (id === selected.value?.id) accountLogin.value = login;
    dropLocalKey(name);
  } catch (e) {
    saveLocalKey(name, pem);
    keyError.value = `The key is saved in this browser only. ${e instanceof ApiError ? e.message : "Pulse could not be reached."}`;
  } finally {
    keyStoreVersion.value++;
    keyBusy.value = false;
  }
}
async function forgetStoredKey() {
  const id = selected.value?.id;
  if (!id) return;
  keyError.value = "";
  if (inAccount.value) {
    try {
      await api.forgetSSHLogin(id);
    } catch (e) {
      keyError.value = e instanceof ApiError ? e.message : "Pulse could not be reached, so the key is still saved.";
      return;
    }
    if (id === selected.value?.id) accountLogin.value = null;
  }
  dropLocalKey(keyName());
  keyStoreVersion.value++;
  if (authMode.value === "pulse") authMode.value = "password";
}
function downloadKey() {
  const blob = new Blob([storedKey.value], { type: "application/x-pem-file" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `pulse-${username.value}-${host.value}.key`;
  a.click();
  URL.revokeObjectURL(url);
}

// Prefer the installed key whenever one exists for these exact details.
watch(hasKey, (key) => {
  if (key && authMode.value === "password" && !password.value) authMode.value = "pulse";
  if (!key && authMode.value === "pulse") authMode.value = "password";
});

// People paste `ssh://root@host:2222`, `root@host`, `host:2222` or a URL with a
// trailing slash. Splitting those into the right fields is friendlier than
// rejecting them, and it removes a whole class of confusing 400s.
function normaliseTarget() {
  let raw = host.value.trim();
  if (!raw) return;
  raw = raw.replace(/^[a-z][a-z0-9+.-]*:\/\//i, ""); // ssh://, https:// ...
  raw = raw.replace(/\/.*$/, ""); // any path
  const at = raw.lastIndexOf("@");
  if (at > 0) {
    const user = raw.slice(0, at).trim();
    if (user) username.value = user;
    raw = raw.slice(at + 1);
  }
  // host:port, but never split an IPv6 literal like [::1]:22 in the wrong place.
  const m = /^(\[[^\]]+\]|[^:]+):(\d{1,5})$/.exec(raw);
  if (m) {
    raw = m[1];
    const p = Number(m[2]);
    if (p >= 1 && p <= 65535) port.value = p;
  }
  host.value = raw.replace(/^\[|\]$/g, "");
}

const canSubmit = computed(() => {
  if (phase.value === "connecting") return false;
  if (!host.value.trim() || !username.value.trim()) return false;
  switch (authMode.value) {
    case "pulse":
      return hasKey.value;
    case "password":
      return password.value.length > 0;
    default:
      return privateKey.value.trim().length > 0;
  }
});

// --- one-click setup ----------------------------------------------------------

const setupOpen = ref(false);
const setupRunning = ref(false);
const setupResult = ref<SSHSetupResult | null>(null);
const setupError = ref("");
const setupSteps = ref<SSHSetupStep[]>([]);
const saveKeyHere = ref(true);

// Read-only facts Pulse already has from discovery — no connection needed, and
// they usually explain why a login is being refused.
const precheck = ref<{ port?: string; passwordAuth?: string; rootLogin?: string; emptyPass?: string } | null>(null);

async function loadPrecheck() {
  precheck.value = null;
  if (!selected.value) return;
  try {
    const snap = await api.discovery(selected.value.id);
    const resources: Resource[] = snap.resources ?? [];
    const cfg = resources.find((r) => r.type === "ssh_config");
    const listener = resources.find(
      (r) => r.type === "listening_port" && String(r.attributes?.process ?? r.name ?? "").includes("ssh"),
    );
    if (!cfg && !listener) return;
    precheck.value = {
      port: listener ? String(listener.attributes?.port ?? "") : "",
      passwordAuth: cfg ? String(cfg.attributes?.password_authentication ?? "") : "",
      rootLogin: cfg ? String(cfg.attributes?.permit_root_login ?? "") : "",
      emptyPass: cfg ? String(cfg.attributes?.permit_empty_passwords ?? "") : "",
    };
  } catch {
    /* the precheck is a bonus; setup does not depend on it */
  }
}

// canSetUp deliberately requires a password or a key the operator typed: Pulse
// has no other way onto the box. The agent is read-only and never runs commands.
const canSetUp = computed(() => {
  if (setupRunning.value || !host.value.trim() || !username.value.trim()) return false;
  return authMode.value === "password" ? password.value.length > 0 : privateKey.value.trim().length > 0;
});

async function runSetup() {
  if (!selected.value) return;
  normaliseTarget();
  if (!canSetUp.value) return;
  setupRunning.value = true;
  setupError.value = "";
  setupResult.value = null;
  setupSteps.value = [];
  setupOpen.value = true;
  try {
    const result = await api.setupSSH(selected.value.id, {
      host: host.value.trim(),
      port: Number(port.value) || 22,
      username: username.value.trim(),
      auth_method: authMethod.value,
      password: authMode.value === "password" ? password.value : undefined,
      private_key: authMode.value === "key" ? privateKey.value : undefined,
      passphrase: authMode.value === "key" ? passphrase.value : undefined,
      known_fingerprint: pinnedKey() || undefined,
      cols: 80,
      rows: 24,
    });
    setupResult.value = result;
    setupSteps.value = result.steps ?? [];
    if (result.fingerprint) pinKey(result.fingerprint);
    if (saveKeyHere.value && result.private_key) {
      await saveKey(result.private_key);
      authMode.value = "pulse";
      password.value = "";
    }
    saveProfile();
  } catch (e) {
    if (e instanceof ApiError) {
      setupError.value = e.message;
      const steps = e.details?.steps;
      if (Array.isArray(steps)) setupSteps.value = steps as SSHSetupStep[];
    } else {
      setupError.value = "Setup could not run.";
    }
  } finally {
    setupRunning.value = false;
  }
}

// --- terminal ---------------------------------------------------------------

const termEl = ref<HTMLDivElement | null>(null);
const fullscreen = ref(false);
const fontSize = ref(readJSON<number>("pulse-ssh-fontsize", 13));
const sessionId = ref("");

let term: Terminal | null = null;
let fit: FitAddon | null = null;
let resizeObserver: ResizeObserver | null = null;
const encoder = new TextEncoder();
const FONT = '"JetBrains Mono", ui-monospace, SFMono-Regular, monospace';

function cssVar(name: string, fallback: string) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback;
}

// The terminal borrows the dashboard palette so it does not look like a
// foreign window pasted into the app.
function themeFor() {
  const light = document.documentElement.classList.contains("light");
  return light
    ? {
        background: "#ffffff",
        foreground: "#12161f",
        cursor: cssVar("--pulse-accent", "#4f7a00"),
        cursorAccent: "#ffffff",
        selectionBackground: "rgba(79,122,0,0.20)",
        black: "#12161f",
        red: "#b91c1c",
        green: "#15803d",
        yellow: "#b45309",
        blue: "#0369a1",
        magenta: "#6d28d9",
        cyan: "#0e7490",
        white: "#e5e7eb",
      }
    : {
        background: "#06070a",
        foreground: "#eaf0f7",
        cursor: cssVar("--pulse-accent", "#c7f542"),
        cursorAccent: "#0a0c05",
        selectionBackground: "rgba(199,245,66,0.25)",
        black: "#0d1017",
        red: "#f87171",
        green: "#34d399",
        yellow: "#fbbf24",
        blue: "#38bdf8",
        magenta: "#a78bfa",
        cyan: "#22d3ee",
        white: "#eaf0f7",
      };
}

function applyTheme() {
  if (term) term.options.theme = themeFor();
}

function refit() {
  // A hidden or still-laying-out container (v-show, a cached view, a page
  // mid-load) can measure near zero in either direction; fitting to that is
  // what left the terminal shrunken until a reload. The ResizeObserver refits
  // once the real size arrives.
  const el = termEl.value;
  if (!fit || !term || !el || el.offsetWidth < 80 || el.offsetHeight < 40) return;
  try {
    fit.fit();
  } catch {
    /* the container can be zero-sized mid-transition */
  }
}

async function createTerminal() {
  if (term || !termEl.value) return;
  // xterm measures its cell size once, when it opens. Opening before the web
  // font arrived measured the fallback font and left the grid the wrong size
  // until a reload (when the font came from cache).
  try {
    await Promise.race([
      document.fonts.load(`${fontSize.value}px "JetBrains Mono"`),
      new Promise((r) => setTimeout(r, 1500)),
    ]);
  } catch {
    /* no font loading API; carry on */
  }
  if (term || !termEl.value) return;
  term = new Terminal({
    fontFamily: FONT,
    fontSize: fontSize.value,
    lineHeight: 1.25,
    cursorBlink: true,
    cursorStyle: "bar",
    scrollback: 10000,
    allowProposedApi: true,
    macOptionIsMeta: true,
    theme: themeFor(),
  });
  fit = new FitAddon();
  term.loadAddon(fit);
  term.loadAddon(new WebLinksAddon());
  term.open(termEl.value);
  refit();

  // Keystrokes go to the remote shell verbatim, as bytes.
  term.onData((data) => {
    transport?.sendBytes(encoder.encode(ctrlArmed.value ? withCtrl(data) : data));
  });
  // Tell the remote PTY whenever the window changes, so full-screen programs
  // (vim, htop, less) redraw at the right size.
  term.onResize(({ cols, rows }) => {
    transport?.sendResize(cols, rows);
  });

  resizeObserver = new ResizeObserver(() => refit());
  resizeObserver.observe(termEl.value);
  window.addEventListener("pulse-theme", applyTheme);
}

function destroyTerminal() {
  resizeObserver?.disconnect();
  resizeObserver = null;
  window.removeEventListener("pulse-theme", applyTheme);
  term?.dispose();
  term = null;
  fit = null;
}

// The Terminal instance is intentionally not a ref (it owns its own DOM and
// must not be made reactive), so the template calls these wrappers instead.
function clearScreen() {
  term?.clear();
}
function focusTerminal() {
  term?.focus();
}

function writeNotice(text: string) {
  term?.writeln(`\r\n\x1b[38;5;244m${text}\x1b[0m`);
}

// Output bytes received so far. A resuming transport asks the server for
// everything after this, so a dropped connection loses nothing.
let received = 0;
function writeOutput(bytes: Uint8Array) {
  received += bytes.length;
  term?.write(bytes);
}

// Keys a phone keyboard does not have. Arrows follow the terminal's cursor-key
// mode, so they also work inside vim, less and htop.
const KEYS: { label: string; title: string; seq?: string; arrow?: string }[] = [
  { label: "Esc", title: "Escape", seq: "\x1b" },
  { label: "Tab", title: "Tab (complete)", seq: "\t" },
  { label: "^C", title: "Ctrl+C", seq: "\x03" },
  { label: "↑", title: "Previous command", arrow: "A" },
  { label: "↓", title: "Next command", arrow: "B" },
  { label: "←", title: "Left", arrow: "D" },
  { label: "→", title: "Right", arrow: "C" },
  { label: "/", title: "Slash", seq: "/" },
  { label: "-", title: "Dash", seq: "-" },
  { label: "|", title: "Pipe", seq: "|" },
  { label: "~", title: "Tilde", seq: "~" },
  { label: "Home", title: "Start of line", arrow: "H" },
  { label: "End", title: "End of line", arrow: "F" },
  { label: "PgUp", title: "Page up", seq: "\x1b[5~" },
  { label: "PgDn", title: "Page down", seq: "\x1b[6~" },
];

// Ctrl on the key bar applies to the next character typed, like a sticky key.
const ctrlArmed = ref(false);
function withCtrl(data: string): string {
  ctrlArmed.value = false;
  const c = data.toUpperCase();
  return /^[@-_]$/.test(c) ? String.fromCharCode(c.charCodeAt(0) & 0x1f) : data;
}
function sendKey(k: { seq?: string; arrow?: string }) {
  const seq = k.arrow ? (term?.modes.applicationCursorKeysMode ? "\x1bO" : "\x1b[") + k.arrow : (k.seq ?? "");
  transport?.sendBytes(encoder.encode(ctrlArmed.value ? withCtrl(seq) : seq));
}

// --- connect / disconnect ---------------------------------------------------

// The live session's secrets, held in memory only (never in storage) so a
// shell that expired while the connection was down can be re-opened without
// asking again. Cleared on Disconnect and on a server switch.
interface Secrets {
  auth_method: SSHAuthMethod;
  password?: string;
  private_key?: string;
  passphrase?: string;
}
let secrets: Secrets | null = null;

// The live session survives a page reload: the shell stays up on the server
// for a few minutes, and this is how the reloaded tab finds it again. No
// secrets are stored — only which session to resume.
const LIVE_KEY = "pulse-ssh-live";
interface LiveSession {
  serverId: string;
  sessionId: string;
  host: string;
  port: number;
  username: string;
  fingerprint: string;
}
function saveLive() {
  if (!selected.value) return;
  const live: LiveSession = {
    serverId: selected.value.id,
    sessionId: sessionId.value,
    host: host.value,
    port: port.value,
    username: username.value,
    fingerprint: fingerprint.value,
  };
  try {
    sessionStorage.setItem(LIVE_KEY, JSON.stringify(live));
  } catch {
    /* storage blocked: the session still works, it just won't survive a reload */
  }
}
function clearLive() {
  try {
    sessionStorage.removeItem(LIVE_KEY);
  } catch {
    /* ignore */
  }
}
function readLive(): LiveSession | null {
  try {
    return JSON.parse(sessionStorage.getItem(LIVE_KEY) || "null");
  } catch {
    return null;
  }
}

async function connect() {
  if (!selected.value) return;
  normaliseTarget();
  if (!canSubmit.value) return;
  if (authMode.value === "pulse" && inAccount.value) {
    await dial({ auth_method: "account" });
    return;
  }
  await dial({
    auth_method: authMethod.value,
    password: authMode.value === "password" ? password.value : undefined,
    private_key: authMode.value === "pulse" ? storedKey.value : authMode.value === "key" ? privateKey.value : undefined,
    passphrase: authMode.value === "key" ? passphrase.value : undefined,
  });
}

async function dial(creds: Secrets) {
  if (!selected.value) return;
  error.value = "";
  errorCode.value = "";
  seenFingerprint.value = "";
  phase.value = "connecting";

  // The terminal has to exist before we dial so we can send its real size.
  await nextTick();
  await createTerminal();
  refit();
  const cols = term?.cols ?? 80;
  const rows = term?.rows ?? 24;

  try {
    const session = await api.openSSHSession(selected.value.id, {
      host: host.value.trim(),
      port: Number(port.value) || 22,
      username: username.value.trim(),
      ...creds,
      known_fingerprint: pinnedKey() || undefined,
      cols,
      rows,
    });

    secrets = creds;
    sessionId.value = session.session_id;
    fingerprint.value = session.fingerprint;
    firstConnection.value = session.first_connection && !pinnedKey();
    if (session.fingerprint) pinKey(session.fingerprint);
    saveProfile();
    received = 0;
    saveLive();
    // The form fields are cleared by onTransportOpen, once a transport is
    // actually live — clearing them here would strand a retry with nothing.
    connectTransport(selected.value.id, session.session_id, false);
  } catch (e) {
    phase.value = "idle";
    if (e instanceof ApiError) {
      error.value = e.message;
      errorCode.value = e.code;
      seenFingerprint.value = String(e.details?.fingerprint ?? "");
    } else {
      error.value = "Could not reach the Pulse API to open the session.";
      errorCode.value = "NETWORK";
    }
  }
}

// --- transports ---------------------------------------------------------------
//
// The WebSocket is the fast path. Plenty of deployments sit behind a reverse
// proxy whose Content-Security-Policy looks permissive but omits `connect-src`:
//
//   default-src https: data: blob: 'unsafe-inline' 'unsafe-eval'
//
// `https:` does not match `wss:`, so the browser refuses the socket before it
// leaves the machine, and a CSP set upstream cannot be overridden from here.
// Rather than send every operator off to edit their proxy, the console falls
// back to server-sent events plus ordinary POSTs, which that policy allows.
//
// Either transport can drop at any moment (a proxy timeout, a phone locking its
// screen, a network change). The shell lives on server-side for a while, so a
// drop only means re-attaching from the last byte received.

interface Transport {
  kind: "websocket" | "http";
  sendBytes(bytes: Uint8Array): void;
  sendResize(cols: number, rows: number): void;
  close(): void;
}

// How a transport ended: the shell exited, another tab took the console, or
// the connection was lost (and is resumed).
type EndReason = "exit" | "detached" | "lost";

let transport: Transport | null = null;
const transportKind = ref<"websocket" | "http">("websocket");

const TRANSPORT_KEY = "pulse-ssh-transport";

// Once a WebSocket has been refused on this deployment, remember it: retrying
// on every connect costs a second and a scary console error each time.
function preferHTTP(): boolean {
  return readJSON<string>(TRANSPORT_KEY, "") === "http";
}

function bytesToBase64(bytes: Uint8Array): string {
  let out = "";
  for (let i = 0; i < bytes.length; i++) out += String.fromCharCode(bytes[i]);
  return btoa(out);
}
function base64ToBytes(b64: string): Uint8Array {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

function onTransportOpen(kind: "websocket" | "http", from: number) {
  transportKind.value = kind;
  if (phase.value === "reconnecting") writeNotice("— reconnected —");
  phase.value = "connected";
  reconnectAttempt = 0;
  received = from;
  // The form's secrets have done their job now that a transport is live.
  password.value = "";
  privateKey.value = "";
  passphrase.value = "";
  nextTick(() => {
    refit();
    focusTerminal();
    if (term) transport?.sendResize(term.cols, term.rows);
  });
}

function onTransportEnd(reason: EndReason) {
  transport = null;
  if (phase.value !== "connected" && phase.value !== "reconnecting") return;
  if (reason === "lost") {
    if (phase.value === "connected") writeNotice("— connection lost, reconnecting… —");
    phase.value = "reconnecting";
    scheduleReconnect();
    return;
  }
  writeNotice(reason === "exit" ? "— session ended —" : "— this console was opened in another tab —");
  endSession();
}

function endSession() {
  stopReconnect();
  phase.value = "ended";
  sessionId.value = "";
  secrets = null;
  clearLive();
}

function connectTransport(serverId: string, sid: string, resuming: boolean) {
  if (preferHTTP()) {
    openHTTPTransport(serverId, sid, resuming);
    return;
  }
  openWebSocket(serverId, sid, resuming);
}

// --- reconnect ---

let reconnectTimer: number | undefined;
let reconnectAttempt = 0;
let reconnectBusy = false;

function stopReconnect() {
  if (reconnectTimer) clearTimeout(reconnectTimer);
  reconnectTimer = undefined;
}

function scheduleReconnect(delay?: number) {
  stopReconnect();
  const wait = delay ?? Math.min(10000, 1000 * 2 ** reconnectAttempt);
  reconnectAttempt++;
  reconnectTimer = window.setTimeout(resume, wait);
}

// resume re-attaches to the live shell or — when the server has already let it
// go — opens a fresh one with the secrets still held in memory.
async function resume() {
  stopReconnect();
  const serverId = selected.value?.id;
  const sid = sessionId.value;
  if (phase.value !== "reconnecting" || reconnectBusy || !serverId || !sid) return;
  reconnectBusy = true;
  try {
    await api.sshSession(serverId, sid);
  } catch (e) {
    if (e instanceof ApiError && (e.status === 404 || e.status === 410)) {
      const creds = secrets;
      if (creds) {
        writeNotice("— the old shell expired; opening a new one —");
        await dial(creds);
        if ((phase.value as Phase) === "idle") {
          // The re-dial was refused (a changed password, say): show the form.
          secrets = null;
          clearLive();
        }
      } else {
        writeNotice("— the session expired; start a new one —");
        endSession();
      }
    } else {
      scheduleReconnect(); // the API is unreachable: keep trying
    }
    return;
  } finally {
    reconnectBusy = false;
  }
  if (phase.value === "reconnecting") connectTransport(serverId, sid, true);
}

// Back to the tab or the network: do not wait out the backoff.
function resumeNow() {
  if (phase.value === "reconnecting" && document.visibilityState === "visible") {
    reconnectAttempt = 0;
    scheduleReconnect(0);
  }
}

// --- WebSocket ---

let cspListener: ((e: SecurityPolicyViolationEvent) => void) | null = null;

function stopWatchingCSP() {
  if (cspListener) document.removeEventListener("securitypolicyviolation", cspListener);
  cspListener = null;
}

function openWebSocket(serverId: string, sid: string, resuming: boolean) {
  let settled = false;
  let endReason: EndReason = "lost";
  // A failure before the socket opens drops to the HTTP transport, so a
  // blocked socket never leaves the user staring at "Connecting…". While
  // resuming the likelier cause is the network, so that just retries later.
  const fallback = (csp: boolean) => {
    if (settled) return;
    settled = true;
    stopWatchingCSP();
    if (resuming && !csp) {
      if (transport === t) onTransportEnd("lost");
      return;
    }
    writeJSON(TRANSPORT_KEY, "http");
    openHTTPTransport(serverId, sid, resuming);
  };

  stopWatchingCSP();
  cspListener = (e: SecurityPolicyViolationEvent) => {
    const blocked = e.blockedURI || "";
    if (e.effectiveDirective?.includes("connect-src") || blocked.startsWith("ws")) fallback(true);
  };
  document.addEventListener("securitypolicyviolation", cspListener);

  let ws: WebSocket;
  try {
    ws = new WebSocket(`${sshSocketURL(serverId, sid)}?offset=${received}`);
  } catch {
    // Some browsers throw here instead of firing a violation event.
    fallback(true);
    return;
  }
  ws.binaryType = "arraybuffer";

  const t: Transport = {
    kind: "websocket",
    sendBytes: (bytes) => {
      if (ws.readyState === WebSocket.OPEN) ws.send(bytes);
    },
    sendResize: (cols, rows) => {
      if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: "resize", cols, rows }));
    },
    close: () => {
      settled = true;
      ws.onclose = null;
      ws.close();
    },
  };
  transport = t;

  ws.onmessage = (ev) => {
    if (typeof ev.data === "string") {
      try {
        const msg = JSON.parse(ev.data) as { type?: string; from?: number };
        if (msg.type === "status") {
          settled = true;
          stopWatchingCSP();
          onTransportOpen("websocket", msg.from ?? 0);
        } else if (msg.type === "exit") endReason = "exit";
        else if (msg.type === "detached") endReason = "detached";
      } catch {
        /* ignore anything we do not understand */
      }
      return;
    }
    writeOutput(new Uint8Array(ev.data as ArrayBuffer));
  };
  ws.onerror = () => fallback(false);
  ws.onclose = () => {
    stopWatchingCSP();
    if (!settled) {
      fallback(false);
      return;
    }
    if (transport === t) onTransportEnd(endReason);
  };
}

// --- server-sent events + POST ---

function openHTTPTransport(serverId: string, sid: string, resuming: boolean) {
  const es = new EventSource(`${sshStreamURL(serverId, sid)}?offset=${received}`);
  let opened = false;
  let finished = false;

  // Keystrokes are coalesced into roughly one POST per frame: a request per
  // character would be pointless traffic, and a fast typist would outrun it.
  let pending: number[] = [];
  let flushTimer: number | undefined;

  const post = (body: unknown) =>
    fetch(sshInputURL(serverId, sid), {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }).catch(() => undefined);

  const flush = () => {
    flushTimer = undefined;
    if (!pending.length) return;
    const bytes = Uint8Array.from(pending);
    pending = [];
    post({ type: "data", data: bytesToBase64(bytes) });
  };

  const t: Transport = {
    kind: "http",
    sendBytes: (bytes) => {
      for (let i = 0; i < bytes.length; i++) pending.push(bytes[i]);
      if (flushTimer === undefined) flushTimer = window.setTimeout(flush, 12);
    },
    sendResize: (cols, rows) => {
      post({ type: "resize", cols, rows });
    },
    close: () => {
      finished = true;
      es.close();
    },
  };
  transport = t;

  const finish = (reason: EndReason) => {
    if (finished) return;
    finished = true;
    es.close();
    if (transport === t) onTransportEnd(reason);
  };

  es.addEventListener("status", (ev) => {
    if (opened) return;
    opened = true;
    let from = 0;
    try {
      from = JSON.parse((ev as MessageEvent<string>).data).from ?? 0;
    } catch {
      /* an older API sends no offset */
    }
    onTransportOpen("http", from);
  });
  es.addEventListener("data", (ev) => {
    writeOutput(base64ToBytes((ev as MessageEvent<string>).data));
  });
  es.addEventListener("exit", () => finish("exit"));
  es.addEventListener("detached", () => finish("detached"));
  es.addEventListener("resume", () => finish("lost"));
  es.onerror = () => {
    // EventSource retries on its own, but without the offset; close it and
    // resume deliberately instead.
    if (!opened && !resuming) {
      es.close();
      finished = true;
      transport = null;
      phase.value = "idle";
      error.value =
        "Could not open the terminal stream. If Pulse sits behind a reverse proxy, check " +
        "that it does not buffer or time out streaming responses — see docs/SSH_CONSOLE.md.";
      return;
    }
    finish("lost");
  };
}

async function disconnect() {
  const sid = sessionId.value;
  const serverId = selected.value?.id;
  transport?.close();
  transport = null;
  endSession();
  if (sid && serverId) await api.closeSSHSession(serverId, sid).catch(() => undefined);
}

function newSession() {
  phase.value = "idle";
  error.value = "";
  errorCode.value = "";
  term?.clear();
  term?.reset();
}

// --- toolbar ----------------------------------------------------------------

function setFontSize(delta: number) {
  const next = Math.min(22, Math.max(9, fontSize.value + delta));
  fontSize.value = next;
  writeJSON("pulse-ssh-fontsize", next);
  if (term) {
    term.options.fontSize = next;
    refit();
  }
}

async function pasteFromClipboard() {
  try {
    const text = await navigator.clipboard.readText();
    if (text) transport?.sendBytes(encoder.encode(text));
  } catch {
    writeNotice("clipboard access was blocked by the browser — use Ctrl+Shift+V");
  }
}

function toggleFullscreen() {
  fullscreen.value = !fullscreen.value;
  nextTick(() => {
    refit();
    focusTerminal();
  });
}

function onKeydown(e: KeyboardEvent) {
  if (e.key !== "Escape") return;
  if (menu.value) {
    menu.value = "";
    return;
  }
  // Inside the terminal Escape belongs to the shell (vim needs it).
  if (fullscreen.value && !termEl.value?.contains(e.target as Node)) toggleFullscreen();
}

// Small panels under the toolbar: host key details, and the tools that do not
// fit on a phone.
const menu = ref<"" | "key" | "more">("");
const toggleMenu = (m: "key" | "more") => (menu.value = menu.value === m ? "" : m);
const tofuSeen = ref(false);
watch(sessionId, () => {
  tofuSeen.value = false;
  menu.value = "";
  ctrlArmed.value = false;
});

// iOS draws its keyboard over the page instead of resizing it. Give up that
// strip, so the prompt and the key bar stay above the keyboard.
const keyboard = ref(0);
const live = computed(() => phase.value !== "idle");
function onViewport() {
  const vv = window.visualViewport;
  if (!vv || vv.scale > 1.01) return; // pinch-zoomed, not a keyboard
  const hidden = Math.round(window.innerHeight - vv.height);
  keyboard.value = live.value && hidden > 80 ? hidden : 0;
  if (keyboard.value) window.scrollTo(0, 0);
}

// A reloaded tab picks its shell back up instead of asking for a password.
async function restoreLive() {
  if (!readLive()) return;
  // The console (and so the terminal element) only renders once the
  // capability check is back.
  await capsReady;
  const live = readLive();
  if (!live || phase.value !== "idle" || live.serverId !== selected.value?.id || blocked.value) return;
  host.value = live.host;
  port.value = live.port;
  username.value = live.username;
  fingerprint.value = live.fingerprint;
  sessionId.value = live.sessionId;
  received = 0;
  phase.value = "reconnecting";
  await nextTick();
  await createTerminal();
  if (!term) {
    phase.value = "idle";
    return;
  }
  resume();
}

// --- lifecycle --------------------------------------------------------------

let capsReady: Promise<void> = Promise.resolve();
onMounted(() => {
  capsReady = loadCaps();
  loadProfile();
  loadAccountLogin();
  loadPrecheck();
  restoreLive();
  window.addEventListener("keydown", onKeydown);
  window.addEventListener("online", resumeNow);
  document.addEventListener("visibilitychange", resumeNow);
  window.visualViewport?.addEventListener("resize", onViewport);
});

// The view is cached, so returning to it does not remount. Re-fit the terminal
// (the window may have changed size while it was hidden) and take focus back.
onActivated(() => {
  if (phase.value !== "idle") {
    nextTick(() => {
      refit();
      focusTerminal();
    });
  }
});

onBeforeUnmount(() => {
  stopWatchingCSP();
  stopReconnect();
  window.removeEventListener("keydown", onKeydown);
  window.removeEventListener("online", resumeNow);
  document.removeEventListener("visibilitychange", resumeNow);
  window.visualViewport?.removeEventListener("resize", onViewport);
  transport?.close();
  transport = null;
  if (sessionId.value && selected.value) {
    api.closeSSHSession(selected.value.id, sessionId.value).catch(() => undefined);
  }
  clearLive();
  destroyTerminal();
});

// Switching servers ends the session: a shell on the wrong host is a hazard.
watch(selected, (next, prev) => {
  if (next?.id === prev?.id) return;
  if (phase.value === "connected" || phase.value === "reconnecting") disconnect();
  secrets = null;
  keyError.value = "";
  loadProfile();
  loadAccountLogin();
  loadPrecheck();
  setupResult.value = null;
  setupSteps.value = [];
  setupError.value = "";
  restoreLive();
});

const statusLabel = computed(() => {
  switch (phase.value) {
    case "connecting":
      return "Connecting…";
    case "connected":
      return `${username.value}@${host.value}:${port.value}`;
    case "reconnecting":
      return "Reconnecting…";
    case "ended":
      return "Disconnected";
    default:
      return "Not connected";
  }
});

const blocked = computed(() => !capsLoading.value && (!caps.value?.enabled || !caps.value?.can_use));
const isViewer = computed(() => caps.value?.enabled === true && caps.value?.can_use === false);
</script>

<template>
  <div :class="{ live, 'ssh-fs': fullscreen }" :style="keyboard ? { '--kb': `${keyboard}px` } : undefined">
    <PageHeader
      v-if="!live"
      title="SSH"
      subtitle="A real terminal on your server. Separate from the read-only agent; credentials are never stored."
    />

    <EmptyState
      v-if="!selected"
      title="No server selected"
      message="Pick a server to open a console on it."
    />

    <div v-else-if="capsLoading" class="card gate">
      <BrandMark :size="28" motion="loading" />
      <span class="gate-text">Checking whether the console is available…</span>
    </div>

    <!-- Console unavailable: say exactly what has to change, and by whom. -->
    <div v-else-if="blocked" class="card gate">
      <div class="gate-icon" aria-hidden="true">
        <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8">
          <rect x="3" y="11" width="18" height="10" rx="2" />
          <path d="M7 11V7a5 5 0 0 1 10 0v4" />
        </svg>
      </div>
      <div>
        <h2 class="gate-title">
          {{ isViewer ? "Your role cannot open a console" : "The SSH console is not available" }}
        </h2>
        <p class="gate-text">
          <template v-if="isViewer">
            The console is limited to owners and admins. Viewers keep full read-only access to every
            other page. Ask an owner to change your role if you need shell access.
          </template>
          <template v-else>{{ caps?.reason }}</template>
        </p>
        <p v-if="!isViewer" class="gate-text">
          The console ships enabled by default, so this deployment has switched it off on purpose.
          Remove <code class="gate-code">PULSE_SSH_CONSOLE=false</code> from the API's environment
          (or drop the <code class="gate-code">nosshconsole</code> build tag) and restart it.
        </p>
        <button class="btn-line" @click="loadCaps">Check again</button>
      </div>
    </div>

    <template v-else>
      <!-- Connection form -->
      <div v-if="phase === 'idle'" class="card form">
        <div class="form-head">
          <span class="form-icon" aria-hidden="true">
            <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 7l5 5-5 5M13 17h6" /></svg>
          </span>
          <div class="form-t">
            <h2 class="form-title">Open a console</h2>
            <code class="form-sub">ssh {{ username || "user" }}@{{ host || "host" }}{{ port && port !== 22 ? ` -p ${port}` : "" }}</code>
          </div>
        </div>

        <div class="grid-3">
          <label class="field host-field">
            <span class="lbl">Host or IP</span>
            <input
              v-model="host"
              class="input"
              placeholder="203.0.113.10  ·  root@host:2222 also works"
              autocomplete="off"
              spellcheck="false"
              @blur="normaliseTarget"
            />
          </label>
          <label class="field">
            <span class="lbl">Port</span>
            <input v-model.number="port" class="input" type="number" min="1" max="65535" />
          </label>
          <label class="field">
            <span class="lbl">Username</span>
            <input v-model="username" class="input" placeholder="root" autocomplete="off" spellcheck="false" />
          </label>
        </div>

        <!-- Once setup has run, this host needs no credentials at all. -->
        <div v-if="hasKey" class="key-strip">
          <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <path d="M20 6L9 17l-5-5" />
          </svg>
          <span class="key-strip-t">
            Pulse set this host up — <strong>{{ keyName() }}</strong> signs in with a key, no password.
          </span>
          <div class="key-strip-actions">
            <button v-if="storedKey && !inAccount && accountAvailable" class="link-btn" :disabled="keyBusy" @click="saveKey(storedKey)">
              {{ keyBusy ? "Saving…" : "Use on all my devices" }}
            </button>
            <button v-if="storedKey" class="link-btn" @click="downloadKey">Download key</button>
            <button class="link-btn danger" @click="forgetStoredKey">Forget</button>
          </div>
        </div>
        <div v-if="keyError" class="alert" role="alert">{{ keyError }}</div>

        <div class="auth-row">
          <div class="seg" role="group" aria-label="Authentication method">
            <button v-if="hasKey" class="seg-b" :class="{ on: authMode === 'pulse' }" @click="authMode = 'pulse'">
              Pulse key
            </button>
            <button class="seg-b" :class="{ on: authMode === 'password' }" @click="authMode = 'password'">
              Password
            </button>
            <button class="seg-b" :class="{ on: authMode === 'key' }" @click="authMode = 'key'">
              Private key
            </button>
          </div>
          <CheckBox v-model="remember">Remember host &amp; username</CheckBox>
        </div>

        <p v-if="authMode === 'pulse'" class="pulse-auth">
          Using the key Pulse installed on this host, so there is nothing to type.
          {{ inAccount ? "It is saved encrypted with your account and works on every device you sign in on." : "It is stored in this browser only." }}
        </p>

        <label v-if="authMode === 'password'" class="field">
          <span class="lbl">Password</span>
          <PasswordField
            v-model="password"
            placeholder="Sent once to open the session — never stored"
            @submit="connect"
          />
        </label>

        <template v-else-if="authMode === 'key'">
          <label class="field">
            <span class="lbl">Private key (OpenSSH format)</span>
            <textarea
              v-model="privateKey"
              class="input key"
              rows="6"
              spellcheck="false"
              placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
            ></textarea>
          </label>
          <label class="field">
            <span class="lbl">Key passphrase <span class="opt">(if the key is encrypted)</span></span>
            <PasswordField v-model="passphrase" placeholder="Leave empty if the key has none" @submit="connect" />
          </label>
        </template>

        <p class="privacy">
          A password or key you type here is used to open this one connection and is never written to the
          database, the logs or an audit record. The audit trail records who connected, to which host, and when.
        </p>

        <!-- Host key changed: this is the one error worth stopping on. -->
        <div v-if="errorCode === 'SSH_HOST_KEY_MISMATCH'" class="alert danger">
          <div class="alert-t">The host key for {{ host }}:{{ port }} has changed</div>
          <p class="alert-d">
            You trusted a different key for this host before. That happens after a legitimate
            rebuild or reinstall — and it is also what a machine-in-the-middle looks like. Verify the
            new fingerprint on the server itself
            (<code>ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub</code>) before continuing.
          </p>
          <dl class="fp-pair">
            <div><dt>Trusted</dt><dd>{{ pinnedKey() || accountLogin?.fingerprint || "—" }}</dd></div>
            <div><dt>Offered now</dt><dd>{{ seenFingerprint || "—" }}</dd></div>
          </dl>
          <button class="btn-line danger" @click="forgetKey">Trust the new key</button>
        </div>
        <div v-else-if="error" class="alert">{{ error }}</div>

        <div class="form-actions">
          <button class="connect" :disabled="!canSubmit" @click="connect">
            <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2">
              <path d="M4 17l6-5-6-5M12 19h8" />
            </svg>
            Connect to {{ host || "server" }}
          </button>
        </div>

        <!-- One-click setup: Pulse signs in once and authorises its own key, so
             every later session needs nothing typed. -->
        <div class="setup" :class="{ open: setupOpen }">
          <button class="setup-head" @click="setupOpen = !setupOpen">
            <span class="setup-caret" :class="{ open: setupOpen }" aria-hidden="true">›</span>
            <span class="setup-title">Set up SSH on my VPS</span>
            <span class="setup-hint">Sign in once, then never type a password again</span>
          </button>

          <div v-if="setupOpen" class="setup-body">
            <p class="setup-p">
              Pulse signs in once with the details above, then authorises a key it generates for you.
              <strong>You do not run anything on the VPS.</strong> After that, connecting is one click —
              no password.
            </p>

            <ul class="setup-list">
              <li><span class="tick">✓</span> Creates <code>~/.ssh</code> (mode 700) and <code>authorized_keys</code> (600) if missing</li>
              <li><span class="tick">✓</span> Appends one public key — a no-op if it is already there</li>
              <li><span class="tick">✓</span> Restores the SELinux context where that applies</li>
              <li><span class="tick">✓</span> Signs in again with the new key to prove it works</li>
              <li><span class="cross">✗</span> Never edits <code>sshd_config</code>, the firewall, or any other file</li>
            </ul>

            <!-- Read-only facts the agent already reported: usually the answer
                 to "why is it refusing me?". -->
            <div v-if="precheck" class="pre">
              <div class="pre-h">What Pulse already sees on this VPS</div>
              <dl class="pre-grid">
                <div v-if="precheck.port"><dt>sshd port</dt><dd>{{ precheck.port }}</dd></div>
                <div v-if="precheck.passwordAuth">
                  <dt>PasswordAuthentication</dt>
                  <dd :class="{ bad: precheck.passwordAuth === 'no' }">{{ precheck.passwordAuth }}</dd>
                </div>
                <div v-if="precheck.rootLogin">
                  <dt>PermitRootLogin</dt>
                  <dd :class="{ bad: precheck.rootLogin === 'no' }">{{ precheck.rootLogin }}</dd>
                </div>
              </dl>
              <p v-if="precheck.passwordAuth === 'no' && authMode === 'password'" class="pre-warn">
                This host has password logins switched off — use a private key for the one-off setup login.
              </p>
            </div>

            <CheckBox v-model="saveKeyHere">
              {{ accountAvailable ? "Save the key, encrypted, with my account so every device can connect without a password" : "Save the key in this browser so future sessions need no password" }}
            </CheckBox>

            <p class="setup-note">
              Pulse needs one working login to do this — it is an SSH client, not an agent command.
              The agent stays read-only and never runs anything. If you cannot log in at all yet, use
              your provider's rescue console once to enable SSH, then come back here.
            </p>

            <button class="setup-run" :disabled="!canSetUp" @click="runSetup">
              {{ setupRunning ? "Setting up…" : "Configure now" }}
            </button>

            <!-- Outcome -->
            <div v-if="setupError" class="alert">{{ setupError }}</div>
            <ol v-if="setupSteps.length" class="steps">
              <li v-for="(st, i) in setupSteps" :key="i" class="step-row" :class="st.status">
                <span class="step-badge">{{ st.status }}</span>
                <span class="step-detail">{{ st.detail }}</span>
              </li>
            </ol>
            <div v-if="setupResult" class="result" :class="{ ok: setupResult.verified }">
              <div class="result-t">
                {{ setupResult.verified ? "Ready — this VPS now signs in with a key" : "Key installed, but the test login did not succeed" }}
              </div>
              <p v-for="(wmsg, i) in setupResult.warnings ?? []" :key="i" class="result-w">{{ wmsg }}</p>
              <code class="result-key">{{ setupResult.public_key }}</code>
            </div>
          </div>
        </div>
      </div>

      <!-- Live console -->
      <div v-show="phase !== 'idle'" class="console" :class="{ fs: fullscreen }">
        <div class="bar">
          <span class="dot" :class="phase"></span>
          <span class="who" :title="statusLabel">{{ statusLabel }}</span>

          <div class="tools" role="toolbar" aria-label="Terminal tools">
            <button v-if="fingerprint" type="button" class="tool" :class="{ on: menu === 'key', note: transportKind === 'http' }" title="Connection details" aria-label="Connection details" :aria-expanded="menu === 'key'" @click="toggleMenu('key')">
              <svg viewBox="0 0 24 24"><path d="M12 3l7 3v5c0 5-3 8-7 10-4-2-7-5-7-10V6z" /><path d="M9 12l2 2 4-4" /></svg>
            </button>
            <button type="button" class="tool wide" title="Smaller text" aria-label="Smaller text" @click="setFontSize(-1)"><span>A−</span></button>
            <button type="button" class="tool wide" title="Bigger text" aria-label="Bigger text" @click="setFontSize(1)"><span>A+</span></button>
            <button type="button" class="tool wide" title="Clear the screen" aria-label="Clear the screen" :disabled="phase !== 'connected'" @click="clearScreen">
              <svg viewBox="0 0 24 24"><path d="M4 20h16M6 16L15 5l5 4-8 11M9 12l5 4" /></svg>
            </button>
            <button type="button" class="tool" title="Paste from clipboard" aria-label="Paste from clipboard" :disabled="phase !== 'connected'" @click="pasteFromClipboard">
              <svg viewBox="0 0 24 24"><rect x="5" y="5" width="14" height="16" rx="2" /><path d="M9 5V3h6v2M9 11h6M9 15h4" /></svg>
            </button>
            <button type="button" class="tool narrow" :class="{ on: menu === 'more' }" title="More tools" aria-label="More tools" :aria-expanded="menu === 'more'" @click="toggleMenu('more')">
              <svg viewBox="0 0 24 24"><path d="M5 12h.01M12 12h.01M19 12h.01" stroke-width="3.5" /></svg>
            </button>
            <button type="button" class="tool" :title="fullscreen ? 'Leave full screen' : 'Full screen'" :aria-label="fullscreen ? 'Leave full screen' : 'Full screen'" @click="toggleFullscreen">
              <svg viewBox="0 0 24 24"><path v-if="!fullscreen" d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" /><path v-else d="M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5" /></svg>
            </button>
            <button v-if="phase === 'connected' || phase === 'reconnecting'" type="button" class="tool danger" title="Disconnect" aria-label="Disconnect" @click="disconnect">
              <svg viewBox="0 0 24 24"><path d="M12 3v9M6.500 6.500a8 8 0 1 0 11 0" /></svg><span class="wide">Disconnect</span>
            </button>
            <button v-else-if="phase === 'ended'" type="button" class="tool accent" @click="newSession"><span>New session</span></button>
          </div>

          <div v-if="menu === 'more'" class="pop">
            <button type="button" @click="setFontSize(1)">Bigger text</button>
            <button type="button" @click="setFontSize(-1)">Smaller text</button>
            <button type="button" :disabled="phase !== 'connected'" @click="clearScreen(); menu = ''">Clear screen</button>
          </div>
          <div v-else-if="menu === 'key'" class="pop key-pop">
            <b>Host key {{ firstConnection ? "(first time seen)" : "matches" }}</b>
            <code>{{ fingerprint }}</code>
            <p>Compare it on the server with <code>ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub</code></p>
            <p v-if="transportKind === 'http'">
              Running over plain HTTP streaming, because this browser could not open a WebSocket. It works, with a
              little more delay. A reverse proxy policy without <code>connect-src</code> is the usual cause.
            </p>
          </div>
        </div>

        <div v-if="firstConnection && !tofuSeen && phase === 'connected'" class="tofu">
          <span>First connection to {{ host }}. Pulse saved its host key and will warn you if it ever changes.</span>
          <button type="button" @click="tofuSeen = true">OK</button>
        </div>

        <div class="screen">
          <div ref="termEl" class="xterm-host"></div>
          <div v-if="phase === 'connecting'" class="screen-overlay">
            <BrandMark :size="28" motion="loading" />
            <span>Opening a shell on {{ host }}…</span>
          </div>
        </div>

        <!-- Keys a phone keyboard lacks. pointerdown.prevent keeps focus (and
             the on-screen keyboard) in the terminal. -->
        <div v-if="phase === 'connected'" class="keybar" role="toolbar" aria-label="Terminal keys">
          <button type="button" class="key" :class="{ on: ctrlArmed }" title="Ctrl, for the next key" :aria-pressed="ctrlArmed" @pointerdown.prevent @click="ctrlArmed = !ctrlArmed">Ctrl</button>
          <button
            v-for="k in KEYS"
            :key="k.label"
            class="key"
            :title="k.title"
            :aria-label="k.title"
            @pointerdown.prevent
            @click="sendKey(k)"
          >
            {{ k.label }}
          </button>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
/* While a console is open it owns the page: it fills the space exactly, so the
   terminal's own scrollback is the only thing that scrolls. */
.live {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  padding-bottom: var(--kb, 0px);
}
/* Fullscreen lifts it over the sidebar and top bar. */
.ssh-fs {
  position: fixed;
  inset: 0;
  z-index: 70;
  height: auto;
  background: var(--pulse-bg);
  padding-top: env(safe-area-inset-top);
  padding-bottom: max(env(safe-area-inset-bottom), var(--kb, 0px));
}

.gate {
  display: flex;
  gap: 16px;
  align-items: flex-start;
  max-width: 720px;
}
.gate-icon {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  flex-shrink: 0;
  border-radius: 12px;
  background: var(--pulse-surface-2);
  border: 1px solid var(--pulse-border);
  color: var(--pulse-text-muted);
}
.gate-title {
  font-family: var(--pulse-font-display);
  font-size: 16px;
  font-weight: 700;
  margin: 2px 0 6px;
}
.gate-text {
  font-size: 13px;
  line-height: 1.6;
  color: var(--pulse-text-muted);
  margin: 0 0 14px;
}
.gate-code {
  display: inline-block;
  font-family: var(--pulse-font-mono);
  font-size: 12px;
  padding: 5px 9px;
  border-radius: 8px;
  background: var(--pulse-solid-2);
  border: 1px solid var(--pulse-border);
  color: var(--pulse-text);
}

/* --- form --- */
.form {
  max-width: 760px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.form-head {
  display: flex;
  align-items: center;
  gap: 14px;
}
.form-icon {
  display: grid;
  place-items: center;
  width: 46px;
  height: 46px;
  flex-shrink: 0;
  border-radius: 14px;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
}
.form-t {
  min-width: 0;
}
.form-title {
  font-size: 19px;
  font-weight: 700;
  margin: 0;
}
.form-sub {
  display: block;
  margin-top: 2px;
  font-size: 13px;
  color: var(--pulse-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.grid-3 {
  display: grid;
  grid-template-columns: 1fr 110px 1fr;
  gap: 12px;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}
.lbl {
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.opt {
  font-weight: 400;
}
.input.key {
  font-family: var(--pulse-font-mono);
  font-size: 12px;
  resize: vertical;
}
.auth-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.seg {
  display: inline-flex;
  gap: 3px;
  padding: 3px;
  border-radius: 11px;
  background: var(--pulse-surface-2);
  border: 1px solid var(--pulse-border);
}
.seg-b {
  border: 0;
  background: transparent;
  color: var(--pulse-text-muted);
  height: 36px;
  padding: 0 16px;
  border-radius: 8px;
  font-size: 13px;
  font-family: var(--pulse-font-mono);
  cursor: pointer;
}
.seg-b.on {
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-weight: 700;
}
.privacy {
  font-size: 12px;
  line-height: 1.6;
  color: var(--pulse-text-muted);
  margin: 0;
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-surface-2);
}
.alert {
  font-size: 12.5px;
  line-height: 1.55;
  padding: 10px 12px;
  border-radius: 10px;
  color: var(--pulse-down);
  background: rgba(248, 113, 113, 0.1);
  border: 1px solid rgba(248, 113, 113, 0.35);
}
.alert-t {
  font-weight: 700;
  margin-bottom: 6px;
}
.alert-d {
  margin: 0 0 10px;
  color: var(--pulse-text);
}
.fp-pair {
  display: grid;
  gap: 6px;
  margin: 0 0 10px;
}
.fp-pair div {
  display: flex;
  gap: 10px;
  align-items: baseline;
}
.fp-pair dt {
  font-size: 10.5px;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--pulse-text-muted);
  width: 92px;
  flex-shrink: 0;
}
.fp-pair dd {
  margin: 0;
  font-family: var(--pulse-font-mono);
  font-size: 11.5px;
  color: var(--pulse-text);
  word-break: break-all;
}
.form-actions {
  display: flex;
  gap: 10px;
}

/* --- the key Pulse installed --- */
.key-strip {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
  padding: 9px 12px;
  border-radius: 10px;
  background: rgba(199, 245, 66, 0.08);
  border: 1px solid rgba(199, 245, 66, 0.35);
  color: var(--pulse-accent);
}
.key-strip-t {
  flex: 1;
  min-width: 200px;
  font-size: 12.5px;
  color: var(--pulse-text);
}
.key-strip-actions {
  display: flex;
  gap: 10px;
}
.link-btn {
  background: transparent;
  border: 0;
  padding: 0;
  font-family: var(--pulse-font-mono);
  font-size: 11.5px;
  color: var(--pulse-text-muted);
  cursor: pointer;
  text-decoration: underline;
  text-underline-offset: 3px;
}
.link-btn:hover {
  color: var(--pulse-text);
}
.link-btn.danger:hover {
  color: var(--pulse-down);
}
.pulse-auth {
  margin: 0;
  font-size: 12px;
  color: var(--pulse-text-muted);
}

/* --- setup panel --- */
.setup {
  border-top: 1px solid var(--pulse-border);
  margin-top: 2px;
  padding-top: 12px;
}
.setup-head {
  display: flex;
  align-items: baseline;
  gap: 9px;
  width: 100%;
  background: transparent;
  border: 0;
  padding: 0;
  cursor: pointer;
  text-align: left;
  color: var(--pulse-text);
}
.setup-caret {
  display: inline-block;
  transition: transform 0.15s;
  color: var(--pulse-text-muted);
}
.setup-caret.open {
  transform: rotate(90deg);
}
.setup-title {
  font-size: 13px;
  font-weight: 600;
}
.setup-hint {
  font-size: 11.5px;
  color: var(--pulse-text-muted);
}
.setup-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px 0 2px 20px;
}
.setup-p {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.65;
  color: var(--pulse-text-muted);
}
.setup-p strong {
  color: var(--pulse-text);
}
.setup-list {
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.setup-list li {
  display: flex;
  gap: 9px;
  align-items: baseline;
}
.setup-list code {
  font-family: var(--pulse-font-mono);
  font-size: 11.5px;
  background: var(--pulse-solid-2);
  padding: 1px 5px;
  border-radius: 5px;
  color: var(--pulse-text);
}
.tick {
  color: var(--pulse-healthy);
}
.cross {
  color: var(--pulse-down);
}
.pre {
  padding: 11px 13px;
  border-radius: 10px;
  background: var(--pulse-surface-2);
  border: 1px solid var(--pulse-border);
}
.alert-d code {
  font-family: var(--pulse-font-mono);
  font-size: 11.5px;
  background: var(--pulse-solid-2);
  padding: 1px 5px;
  border-radius: 5px;
  word-break: break-all;
}
.pre-h {
  font-size: 10.5px;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--pulse-text-muted);
  font-weight: 600;
  margin-bottom: 8px;
}
.pre-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 24px;
  margin: 0;
}
.pre-grid div {
  display: flex;
  gap: 8px;
  align-items: baseline;
}
.pre-grid dt {
  font-size: 11.5px;
  color: var(--pulse-text-muted);
}
.pre-grid dd {
  margin: 0;
  font-family: var(--pulse-font-mono);
  font-size: 11.5px;
  color: var(--pulse-text);
}
.pre-grid dd.bad {
  color: var(--pulse-degraded);
}
.pre-warn {
  margin: 9px 0 0;
  font-size: 11.5px;
  color: var(--pulse-degraded);
}
.setup-note {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--pulse-text-muted);
}
.setup-run {
  align-self: flex-start;
  padding: 9px 18px;
  border-radius: 10px;
  border: 0;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-family: var(--pulse-font-mono);
  font-weight: 700;
  font-size: 13px;
  cursor: pointer;
}
.setup-run:disabled {
  opacity: 0.5;
  cursor: default;
}
.steps {
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.step-row {
  display: flex;
  gap: 10px;
  align-items: baseline;
  font-size: 12.5px;
  color: var(--pulse-text);
}
.step-badge {
  flex-shrink: 0;
  width: 62px;
  font-family: var(--pulse-font-mono);
  font-size: 10px;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  text-align: center;
  padding: 2px 0;
  border-radius: 999px;
  border: 1px solid var(--pulse-border);
  color: var(--pulse-text-muted);
}
.step-row.ok .step-badge {
  color: var(--pulse-healthy);
  border-color: rgba(52, 211, 153, 0.4);
}
.step-row.warn .step-badge {
  color: var(--pulse-degraded);
  border-color: rgba(251, 191, 36, 0.4);
}
.step-row.error .step-badge {
  color: var(--pulse-down);
  border-color: rgba(248, 113, 113, 0.4);
}
.result {
  padding: 11px 13px;
  border-radius: 10px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-surface-2);
}
.result.ok {
  border-color: rgba(199, 245, 66, 0.4);
  background: rgba(199, 245, 66, 0.07);
}
.result-t {
  font-size: 13px;
  font-weight: 700;
  margin-bottom: 6px;
}
.result-w {
  margin: 0 0 8px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--pulse-degraded);
}
.result-key {
  display: block;
  font-family: var(--pulse-font-mono);
  font-size: 10.5px;
  color: var(--pulse-text-muted);
  word-break: break-all;
  line-height: 1.5;
}
.connect {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 9px;
  min-width: 0;
  min-height: 46px;
  padding: 8px 22px;
  border-radius: 12px;
  overflow-wrap: anywhere;
  border: 0;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-family: var(--pulse-font-mono);
  font-weight: 700;
  font-size: 13px;
  cursor: pointer;
}
.connect:disabled {
  opacity: 0.5;
  cursor: default;
}
.btn-line {
  padding: 7px 13px;
  border-radius: 9px;
  background: transparent;
  border: 1px solid var(--pulse-border);
  color: var(--pulse-text);
  font-family: var(--pulse-font-mono);
  font-size: 12px;
  cursor: pointer;
}
.btn-line:hover {
  background: var(--pulse-surface-2);
}
.btn-line.danger {
  color: #fca5a5;
  border-color: rgba(248, 113, 113, 0.4);
}

/* --- console --- */
.console {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border-radius: 16px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-solid);
  overflow: hidden;
}
.console.fs {
  border: 0;
  border-radius: 0;
}
.bar {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 8px 7px 14px;
  border-bottom: 1px solid var(--pulse-border);
}
.dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: var(--pulse-unknown);
  flex-shrink: 0;
}
.dot.connected {
  background: var(--pulse-healthy);
}
.dot.connecting,
.dot.reconnecting {
  background: var(--pulse-degraded);
  animation: ssh-blink 1s ease-in-out infinite;
}
.dot.ended {
  background: var(--pulse-down);
}
.who {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  font-weight: 700;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tools {
  display: flex;
  gap: 4px;
}
.tool {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-width: 38px;
  height: 38px;
  padding: 0 10px;
  border: 0;
  border-radius: 10px;
  background: transparent;
  color: var(--pulse-text-muted);
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
  transition: background 0.14s, color 0.14s;
}
.tool svg {
  width: 18px;
  height: 18px;
  flex-shrink: 0;
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.tool:hover:not(:disabled),
.tool.on {
  color: var(--pulse-text);
  background: var(--pulse-surface-2);
}
.tool:disabled {
  opacity: 0.4;
  cursor: default;
}
.tool.note::after {
  content: "";
  position: absolute;
  top: 7px;
  right: 7px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--pulse-degraded);
}
.tool.danger {
  color: var(--pulse-down);
  background: color-mix(in srgb, var(--pulse-down) 12%, transparent);
}
.tool.danger:hover:not(:disabled) {
  color: var(--pulse-down);
  background: color-mix(in srgb, var(--pulse-down) 22%, transparent);
}
.tool.accent,
.tool.accent:hover:not(:disabled) {
  color: var(--pulse-accent-ink);
  background: var(--pulse-accent);
}
.tool.narrow {
  display: none;
}
.pop {
  position: absolute;
  top: calc(100% + 6px);
  right: 8px;
  z-index: 5;
  min-width: 190px;
  max-width: calc(100% - 16px);
  padding: 6px;
  border-radius: 14px;
  background: var(--pulse-solid);
  border: 1px solid var(--pulse-border);
  box-shadow: var(--pulse-shadow);
}
.pop button {
  display: block;
  width: 100%;
  padding: 11px 12px;
  border: 0;
  border-radius: 9px;
  background: none;
  color: var(--pulse-text);
  font-size: 13.5px;
  text-align: left;
  cursor: pointer;
}
.pop button:hover:not(:disabled) {
  background: var(--pulse-surface-2);
}
.pop button:disabled {
  opacity: 0.45;
}
.key-pop {
  width: 380px;
  padding: 14px;
  font-size: 12.5px;
  line-height: 1.55;
}
.key-pop > code {
  display: block;
  margin: 6px 0 10px;
}
.key-pop code {
  overflow-wrap: anywhere;
  color: var(--pulse-text);
}
.key-pop p {
  margin: 8px 0 0;
  color: var(--pulse-text-muted);
}
.screen {
  position: relative;
  flex: 1;
  min-height: 0;
  padding: 8px 2px 6px 10px;
  background: var(--pulse-bg);
  overflow: hidden;
}
.keybar {
  display: flex;
  gap: 5px;
  padding: 7px 8px;
  border-top: 1px solid var(--pulse-border);
  overflow-x: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
}
.keybar::-webkit-scrollbar {
  display: none;
}
.key {
  flex: 0 0 auto;
  min-width: 44px;
  height: 42px;
  padding: 0 11px;
  border-radius: 10px;
  border: 0;
  background: var(--pulse-surface-2);
  color: var(--pulse-text);
  font-size: 14px;
  touch-action: manipulation;
  user-select: none;
  cursor: pointer;
}
.key:active,
.key.on {
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
}
/* Desktop keyboards have these keys; the bar is for touch screens. */
@media (hover: hover) and (pointer: fine) {
  .keybar {
    display: none;
  }
}
.xterm-host {
  width: 100%;
  height: 100%;
}
.xterm-host :deep(.xterm-viewport) {
  background-color: transparent !important;
  scrollbar-width: thin;
  scrollbar-color: color-mix(in srgb, var(--pulse-text-muted) 45%, transparent) transparent;
  overscroll-behavior: contain;
}
.screen-overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  background: color-mix(in srgb, var(--pulse-bg) 88%, transparent);
  font-family: var(--pulse-font-mono);
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.tofu {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 8px 8px 14px;
  background: color-mix(in srgb, var(--pulse-accent) 10%, transparent);
  font-size: 12.5px;
  line-height: 1.5;
}
.tofu span {
  flex: 1;
}
.tofu button {
  height: 32px;
  padding: 0 13px;
  border: 0;
  border-radius: 8px;
  background: var(--pulse-surface-2);
  color: var(--pulse-text);
  cursor: pointer;
}
@keyframes ssh-blink {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0.3;
  }
}
@media (prefers-reduced-motion: reduce) {
  .dot.connecting,
.dot.reconnecting {
    animation: none;
  }
}
@media (max-width: 720px) {
  .grid-3 {
    grid-template-columns: 1fr 96px;
  }
  .host-field {
    grid-column: 1 / -1;
  }
  .grid-3 .field:nth-child(2) {
    order: 1;
  }
  .seg {
    display: flex;
    width: 100%;
  }
  .seg-b {
    flex: 1;
    height: 42px;
    padding: 0 6px;
  }
  .connect,
  .setup-run {
    width: 100%;
    min-height: 48px;
  }
  .setup-body {
    padding-left: 0;
  }
  .setup-head {
    flex-wrap: wrap;
    gap: 3px 9px;
  }
  .setup-hint {
    flex-basis: 100%;
    padding-left: 18px;
  }
  .wide {
    display: none !important;
  }
  .tool.narrow {
    display: inline-flex;
  }
  .screen {
    padding: 6px 0 4px 6px;
  }
  /* Edge to edge: a phone has no room to spare for the page's margins. */
  .live:not(.ssh-fs) {
    --gap: 12px;
    width: auto;
    height: calc(100% + 2 * var(--gap) + env(safe-area-inset-bottom));
    margin: calc(-1 * var(--gap));
    margin-bottom: calc(-1 * var(--gap) - env(safe-area-inset-bottom));
    padding-bottom: max(env(safe-area-inset-bottom), var(--kb, 0px));
  }
  .live .console {
    border: 0;
    border-radius: 0;
  }
}
@media (min-width: 641px) and (max-width: 720px) {
  .live:not(.ssh-fs) {
    --gap: 16px;
  }
}
</style>
