<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from "vue";

// Details that slide in beside the page: from the right on a wide screen, up
// from the bottom on a phone.
defineProps<{ title: string }>();
const emit = defineEmits<{ (e: "close"): void }>();

const panel = ref<HTMLElement | null>(null);
let opener: HTMLElement | null = null;

function onKey(e: KeyboardEvent) {
  if (e.key === "Escape") emit("close");
  if (e.key !== "Tab" || !panel.value) return;
  const items = panel.value.querySelectorAll<HTMLElement>("button, a[href], input, select, textarea");
  if (!items.length) return;
  const first = items[0];
  const last = items[items.length - 1];
  if (e.shiftKey && (document.activeElement === first || document.activeElement === panel.value)) {
    e.preventDefault();
    last.focus();
  } else if (!e.shiftKey && document.activeElement === last) {
    e.preventDefault();
    first.focus();
  }
}
onMounted(() => {
  opener = document.activeElement as HTMLElement | null;
  window.addEventListener("keydown", onKey);
  nextTick(() => panel.value?.focus());
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKey);
  opener?.focus?.();
});
</script>

<template>
  <Teleport to="body">
    <div class="veil" @click.self="emit('close')">
      <aside ref="panel" class="drawer" role="dialog" aria-modal="true" :aria-label="title" tabindex="-1">
        <header>
          <h2>{{ title }}</h2>
          <button type="button" aria-label="Close" @click="emit('close')">
            <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18" /></svg>
          </button>
        </header>
        <div class="body"><slot /></div>
      </aside>
    </div>
  </Teleport>
</template>

<style scoped>
.veil {
  position: fixed;
  inset: 0;
  z-index: 80;
  display: flex;
  justify-content: flex-end;
  background: rgba(3, 4, 6, 0.55);
  animation: fade 0.16s ease;
}
.drawer {
  display: flex;
  flex-direction: column;
  width: min(440px, 100%);
  background: var(--pulse-solid);
  border-left: 1px solid var(--pulse-border);
  color: var(--pulse-text);
  outline: none;
  animation: slide 0.22s cubic-bezier(0.2, 0.8, 0.2, 1);
}
header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 18px;
  border-bottom: 1px solid var(--pulse-border);
}
h2 {
  margin: 0;
  font-size: 17px;
  font-weight: 700;
  overflow-wrap: anywhere;
}
header button {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  border: 0;
  border-radius: 10px;
  background: var(--pulse-surface-2);
  color: var(--pulse-text);
  cursor: pointer;
}
.body {
  flex: 1;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 18px;
  padding-bottom: calc(18px + env(safe-area-inset-bottom));
}
@keyframes fade {
  from {
    opacity: 0;
  }
}
@keyframes slide {
  from {
    transform: translateX(40px);
    opacity: 0;
  }
}
@media (max-width: 640px) {
  .veil {
    align-items: flex-end;
  }
  .drawer {
    width: 100%;
    max-height: 86dvh;
    border-left: 0;
    border-top: 1px solid var(--pulse-border);
    border-radius: 20px 20px 0 0;
    animation-name: rise;
  }
}
@keyframes rise {
  from {
    transform: translateY(60px);
    opacity: 0;
  }
}
@media (prefers-reduced-motion: reduce) {
  .veil,
  .drawer {
    animation: none;
  }
}
</style>
