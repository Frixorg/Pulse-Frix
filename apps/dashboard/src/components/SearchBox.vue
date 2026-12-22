<script setup lang="ts">
const model = defineModel<string>({ required: true });
defineProps<{ placeholder: string; label: string }>();
</script>

<template>
  <label class="search">
    <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-4-4" /></svg>
    <input v-model="model" type="search" :placeholder="placeholder" :aria-label="label" />
  </label>
</template>

<style scoped>
.search {
  display: flex;
  align-items: center;
  gap: 9px;
  flex: 1 1 240px;
  min-width: 0;
  height: 42px;
  padding: 0 13px;
  border-radius: 12px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-solid-2);
  color: var(--pulse-text-muted);
}
.search:focus-within {
  border-color: var(--pulse-accent);
}
input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  background: none;
  color: var(--pulse-text);
  font-size: 14px;
}
@media (max-width: 640px) {
  input {
    font-size: 16px;
  }
}
</style>
