<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { api, ApiError } from "@/api/client";
import type { Server, SSHLogin } from "@/api/types";
import { isFor, localKey, pinnedHostKey, sshProfile } from "@/lib/ssh";
import { errorText } from "@/lib/runs";
import PasswordField from "@/components/PasswordField.vue";
import SegControl from "@/components/SegControl.vue";

// Gives Pulse a key of its own on a server, once.
const props = defineProps<{ server: Server; address?: string }>();
const emit = defineEmits<{ (e: "connected"): void }>();

// What the SSH page remembered for this server.
const profile = sshProfile(props.server.id);
const login = ref<SSHLogin | null>(null);
const f = reactive({
  host: profile?.host || props.address || props.server.hostname || "",
  port: profile?.port || 22,
  username: profile?.username || "root",
  password: "",
  key: "",
  passphrase: "",
});
const inAccount = computed(() => isFor(login.value, f.host, f.port, f.username));
const saved = computed(() => inAccount.value || !!localKey(`${f.username}@${f.host}:${f.port}`));
type Method = "saved" | "password" | "key";
const method = ref<Method>(saved.value ? "saved" : "password");
onMounted(async () => {
  const got = await api.sshLogin(props.server.id).catch(() => null);
  if (!got?.login || f.password || f.key) return;
  login.value = got.login;
  if (!profile) Object.assign(f, { host: got.login.host, port: got.login.port, username: got.login.username });
  if (inAccount.value) method.value = "saved";
});
const effective = computed<Method>(() => (method.value === "saved" && !saved.value ? "password" : method.value));
const options = computed(() => [
  ...(saved.value ? [{ value: "saved" as Method, label: "Saved key" }] : []),
  { value: "password" as Method, label: "Password" },
  { value: "key" as Method, label: "Private key" },
]);

const busy = ref(false);
const error = ref("");
const mismatch = ref(false);
const valid = computed(() => !!f.host.trim() && !!f.username.trim() && (effective.value === "saved" || !!(effective.value === "password" ? f.password : f.key.trim())));

async function connect(trust = false) {
  if (busy.value || !valid.value) return;
  busy.value = true;
  error.value = "";
  mismatch.value = false;
  const m = effective.value;
  try {
    await api.connectRoutines(props.server.id, {
      host: f.host.trim(),
      port: Number(f.port) || 22,
      username: f.username.trim(),
      auth_method: m === "password" ? "password" : m === "saved" && inAccount.value ? "account" : "key",
      password: m === "password" ? f.password : undefined,
      private_key: m === "saved" && !inAccount.value ? localKey(`${f.username}@${f.host}:${f.port}`) : m === "key" ? f.key : undefined,
      passphrase: m === "key" ? f.passphrase || undefined : undefined,
      known_fingerprint: trust ? undefined : pinnedHostKey(`${f.host.trim()}:${f.port}`) || undefined,
    });
    f.password = f.key = f.passphrase = "";
    emit("connected");
  } catch (e) {
    mismatch.value = e instanceof ApiError && e.code === "SSH_HOST_KEY_MISMATCH";
    error.value = mismatch.value
      ? "This server's identity is not the one you trusted before. That is expected if you reinstalled it. If you did not, stop here."
      : errorText(e, "Could not connect.");
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <form class="connect" @submit.prevent="connect()">
    <div class="grid">
      <label class="host"><span>Address</span><input v-model="f.host" class="input" placeholder="203.0.113.10" autocapitalize="off" autocorrect="off" spellcheck="false" /></label>
      <label class="port"><span>Port</span><input v-model="f.port" class="input" type="number" min="1" max="65535" inputmode="numeric" /></label>
      <label class="user"><span>User</span><input v-model="f.username" class="input" autocomplete="off" autocapitalize="off" autocorrect="off" spellcheck="false" /></label>
    </div>
    <SegControl v-model="method" :options="options" label="Sign in with" class="how" />
    <p v-if="effective === 'saved'" class="hint">Uses the key the SSH page saved.</p>
    <PasswordField v-else-if="effective === 'password'" v-model="f.password" placeholder="Password" @submit="connect()" />
    <template v-else>
      <textarea v-model="f.key" class="input pem" rows="4" aria-label="Private key" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" spellcheck="false"></textarea>
      <PasswordField v-model="f.passphrase" placeholder="Passphrase, if the key has one" />
    </template>
    <p v-if="error" class="err" role="alert">{{ error }}</p>
    <div class="end">
      <button type="submit" class="btn btn-primary" :disabled="!valid || busy">{{ busy ? "Connecting…" : "Connect server" }}</button>
      <button v-if="mismatch" type="button" class="btn btn-danger" :disabled="busy" @click="connect(true)">I reinstalled it, trust it</button>
    </div>
    <p class="hint">This login is used once and not kept. Pulse adds a key of its own to the server and stores it encrypted, so that routines can run from here and from Telegram.</p>
  </form>
</template>

<style scoped>
.connect {
  display: grid;
  gap: 14px;
  max-width: 560px;
}
.grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 88px 130px;
  gap: 10px;
}
.grid span {
  display: block;
  margin-bottom: 6px;
  font-size: 12.5px;
  font-weight: 700;
}
.how {
  justify-self: start;
  max-width: 100%;
}
.pem {
  resize: vertical;
  font-size: 12px;
}
.hint,
.err {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--pulse-text-muted);
}
.err {
  color: var(--pulse-down);
}
.end {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
.btn {
  min-height: 42px;
}
.btn:disabled {
  opacity: 0.5;
}
:root.light .btn-danger {
  color: var(--pulse-down);
}
@media (max-width: 520px) {
  .grid {
    grid-template-columns: minmax(0, 1fr) 88px;
  }
  .host {
    grid-column: 1 / -1;
  }
  .user {
    order: 1;
  }
  .port {
    order: 2;
  }
}
</style>
