<script setup lang="ts">
import { useServersStore } from "@/stores/servers";
import { useUpdatesStore } from "@/stores/updates";
import ServerSelect from "@/components/navigation/ServerSelect.vue";
import BrandMark from "@/components/BrandMark.vue";

const servers = useServersStore();
const updates = useUpdatesStore();
defineEmits<{ (e: "menu"): void }>();
</script>

<template>
  <header class="topbar">
    <div class="left">
      <button class="menu-btn" aria-label="Open menu" @click="$emit('menu')">
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M3 6h18M3 12h18M3 18h18" />
        </svg>
      </button>
      <!-- The sidebar, and the logo in it, is off screen at this width. -->
      <RouterLink :to="{ name: 'dashboard' }" class="home" aria-label="PulseFrix dashboard">
        <BrandMark :size="26" />
      </RouterLink>
      <template v-if="servers.list.length">
        <span class="sel-k">Server</span>
        <ServerSelect />
      </template>
      <span v-else class="muted">No servers yet</span>
    </div>
    <RouterLink v-if="updates.running || updates.pending" :to="{ name: 'settings', query: { tab: 'updates' } }" class="update" :class="{ busy: updates.running }">
      <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 16V4M7 9l5-5 5 5M5 20h14" /></svg>
      <span>{{ updates.running ? "Updating" : "Update" }}<span class="more">{{ updates.running ? "…" : " available" }}</span></span>
    </RouterLink>
  </header>
</template>

<style scoped>
.topbar {
  position: relative;
  z-index: 30;
  height: 60px;
  flex-shrink: 0;
  border-bottom: 1px solid var(--pulse-border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 22px;
  background: rgba(255, 255, 255, 0.02);
  backdrop-filter: blur(14px);
  -webkit-backdrop-filter: blur(14px);
}
.left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.menu-btn {
  display: none;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 9px;
  background: var(--pulse-surface);
  border: 1px solid var(--pulse-border);
  color: var(--pulse-text);
  cursor: pointer;
}
.home {
  display: none;
  place-items: center;
  width: 36px;
  height: 36px;
}
.sel-k {
  font-size: 11px;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  color: var(--pulse-text-muted);
}
.muted {
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.update {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  gap: 7px;
  min-height: 36px;
  margin-left: 12px;
  padding: 0 13px;
  border-radius: 999px;
  border: 1px solid color-mix(in srgb, var(--pulse-accent) 45%, transparent);
  background: color-mix(in srgb, var(--pulse-accent) 14%, transparent);
  color: var(--pulse-text);
  font-size: 13px;
  font-weight: 600;
  text-decoration: none;
  white-space: nowrap;
}
.update:hover {
  border-color: var(--pulse-accent);
}
.update:focus-visible {
  outline: 2px solid var(--pulse-accent);
  outline-offset: 2px;
}
@media (max-width: 480px) {
  .more {
    display: none;
  }
}
@media (max-width: 900px) {
  .topbar {
    padding: 0 14px;
  }
  .menu-btn,
  .home {
    display: inline-grid;
    flex-shrink: 0;
  }
  .menu-btn {
    width: 42px;
    height: 42px;
    border-radius: 12px;
  }
  .sel-k {
    display: none;
  }
}
</style>
