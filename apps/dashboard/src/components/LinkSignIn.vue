<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { api, ApiError } from "@/api/client";

// Buttons for the sign-in methods this account does not have yet.
const emit = defineEmits<{ (e: "available", some: boolean): void }>();

const missing = ref<string[]>([]);
const busy = ref("");
const error = ref("");
const LABELS: Record<string, string> = { google: "Google", telegram: "Telegram" };
const label = computed(() => (p: string) => LABELS[p] ?? p.charAt(0).toUpperCase() + p.slice(1));

onMounted(async () => {
  try {
    const [all, me] = await Promise.all([api.authProviders(), api.profile()]);
    const have = new Set(me.identities.map((i) => i.provider));
    missing.value = all.providers.map((p) => p.name).filter((p) => !have.has(p)).sort();
  } catch {
    missing.value = []; // an extra: the page works without it
  }
  emit("available", missing.value.length > 0);
});

async function add(provider: string) {
  busy.value = provider;
  error.value = "";
  try {
    window.location.assign((await api.linkIdentity(provider)).url);
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : "Could not reach Pulse. Try again.";
    busy.value = "";
  }
}
</script>

<template>
  <div v-if="missing.length" class="link">
    <button v-for="p in missing" :key="p" type="button" class="btn btn-glass" :disabled="!!busy" @click="add(p)">
      {{ busy === p ? "Opening…" : `Add ${label(p)}` }}
    </button>
    <p v-if="error" class="err" role="alert">{{ error }}</p>
  </div>
</template>

<style scoped>
.link {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}
.btn {
  min-height: 42px;
}
.err {
  margin: 0;
  font-size: 12.5px;
  color: var(--pulse-down);
}
</style>
