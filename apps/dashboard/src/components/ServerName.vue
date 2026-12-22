<script setup lang="ts">
import { computed, nextTick, ref } from "vue";
import { api, ApiError } from "@/api/client";
import type { Server } from "@/api/types";
import { useAuthStore } from "@/stores/auth";
import { useServersStore } from "@/stores/servers";
import { serverName } from "@/lib/servers";

// A server's name with an inline rename. The name is used everywhere in the
// dashboard and in every notification.
const props = defineProps<{ server: Server }>();
const auth = useAuthStore();
const servers = useServersStore();
const canEdit = computed(() => auth.can("server.manage"));

const editing = ref(false);
const draft = ref("");
const busy = ref(false);
const error = ref("");
const input = ref<HTMLInputElement | null>(null);

async function start() {
  draft.value = props.server.name;
  error.value = "";
  editing.value = true;
  await nextTick();
  input.value?.select();
}
async function save() {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    servers.replace(await api.renameServer(props.server.id, draft.value.trim()));
    editing.value = false;
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : "Could not save the name. Try again.";
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <form v-if="editing" class="edit" @submit.prevent="save" @click.stop @keydown.esc.stop="editing = false">
    <input ref="input" v-model="draft" class="input" maxlength="60" :placeholder="server.hostname || 'Server name'" aria-label="Server name" />
    <button class="save" :disabled="busy">{{ busy ? "Saving…" : "Save" }}</button>
    <button type="button" class="cancel" @click="editing = false">Cancel</button>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else class="hint">Shown everywhere, including alerts. Leave it empty to use the hostname.</p>
  </form>
  <span v-else class="name">
    <span class="t">{{ serverName(server) }}</span>
    <button v-if="canEdit" type="button" class="pen" :aria-label="`Rename ${serverName(server)}`" title="Rename" @click.stop="start">
      <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9M16.500 3.500a2.100 2.100 0 0 1 3 3L7 19l-4 1 1-4z" /></svg>
    </button>
  </span>
</template>

<style scoped>
.name {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  max-width: 100%;
}
.t {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pen {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  flex-shrink: 0;
  border: 0;
  border-radius: 8px;
  background: none;
  color: var(--pulse-text-muted);
  cursor: pointer;
}
.pen:hover {
  background: var(--pulse-surface-2);
  color: var(--pulse-text);
}
.edit {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  width: 100%;
  max-width: 460px;
  font-family: var(--pulse-font-mono);
  font-weight: 400;
}
.edit .input {
  flex: 1 1 150px;
  width: auto;
}
.edit button {
  height: 38px;
  padding: 0 13px;
  border-radius: 9px;
  font-size: 13px;
  cursor: pointer;
}
.save {
  border: 0;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-weight: 700;
}
.cancel {
  border: 1px solid var(--pulse-border);
  background: none;
  color: var(--pulse-text);
}
.edit p {
  flex-basis: 100%;
  margin: 0;
  font-size: 12px;
  color: var(--pulse-down);
}
.edit .hint {
  color: var(--pulse-text-muted);
}
</style>
