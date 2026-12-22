<script setup lang="ts" generic="T extends string">
import { nextTick, onMounted, ref, watch } from "vue";

// One choice out of a few, with optional counts.
const model = defineModel<T>({ required: true });
defineProps<{ options: { value: T; label: string; count?: number }[]; label: string }>();

// On a narrow screen the row scrolls: keep the choice in sight.
const row = ref<HTMLElement | null>(null);
async function reveal() {
  await nextTick();
  const el = row.value;
  const on = el?.querySelector<HTMLElement>(".on");
  if (el && on) el.scrollLeft = on.offsetLeft - (el.clientWidth - on.offsetWidth) / 2;
}
onMounted(reveal);
watch(model, reveal);
</script>

<template>
  <div ref="row" class="seg" role="group" :aria-label="label">
    <button v-for="o in options" :key="o.value" type="button" :class="{ on: model === o.value }" :aria-pressed="model === o.value" @click="model = o.value">
      {{ o.label }} <b v-if="o.count !== undefined">{{ o.count }}</b>
    </button>
  </div>
</template>

<style scoped>
.seg {
  position: relative;
  display: flex;
  gap: 4px;
  max-width: 100%;
  padding: 4px;
  overflow-x: auto;
  scrollbar-width: none;
  border-radius: 12px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-solid-2);
}
button {
  flex: 1 0 auto;
  height: 32px;
  padding: 0 12px;
  border: 0;
  border-radius: 9px;
  background: transparent;
  color: var(--pulse-text-muted);
  font-size: 13px;
  white-space: nowrap;
  cursor: pointer;
  transition: background 0.15s, color 0.15s;
}
button:hover:not(.on) {
  color: var(--pulse-text);
}
b {
  font-weight: 500;
  opacity: 0.75;
}
.on {
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font-weight: 700;
}
</style>
