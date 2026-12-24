<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { RouterView, useRoute } from "vue-router";
import AppSidebar from "@/components/navigation/AppSidebar.vue";
import AppTopbar from "@/components/navigation/AppTopbar.vue";
import AtmosphereBg from "@/components/AtmosphereBg.vue";
import { useServersStore } from "@/stores/servers";
import { useUpdatesStore } from "@/stores/updates";

const servers = useServersStore();
const route = useRoute();
const sidebarOpen = ref(false);

// Component names, not route names.
const KEEP_ALIVE = ["SshView"];

// A device on a poor connection keeps trying until it has the list once.
let retry: number | undefined;
let gone = false;
async function firstLoad() {
  await servers.load();
  if (!servers.loaded && !gone) retry = window.setTimeout(firstLoad, 5000);
}
const updates = useUpdatesStore();
const lookAgain = window.setInterval(() => updates.load(), 30 * 60_000);
onMounted(() => {
  window.addEventListener("keydown", onKey);
  void firstLoad();
  void updates.load();
});
onBeforeUnmount(() => {
  gone = true;
  window.removeEventListener("keydown", onKey);
  clearInterval(lookAgain);
  clearTimeout(retry);
});
watch(() => route.fullPath, () => (sidebarOpen.value = false));
const onKey = (e: KeyboardEvent) => e.key === "Escape" && (sidebarOpen.value = false);
</script>

<template>
  <div class="shell">
    <AtmosphereBg />
    <div class="shell-in">
      <AppSidebar :open="sidebarOpen" />
      <div class="backdrop" :class="{ show: sidebarOpen }" @click="sidebarOpen = false"></div>
      <div class="col">
        <AppTopbar @menu="sidebarOpen = true" />
        <main class="main">
          <!-- The SSH console owns a live connection and a terminal buffer, so
               it must survive navigation: unmounting it would drop the session
               the moment you glance at another page. Everything else is cheap
               to rebuild and is deliberately not cached. -->
          <RouterView v-slot="{ Component }">
            <KeepAlive :include="KEEP_ALIVE">
              <component :is="Component" />
            </KeepAlive>
          </RouterView>
        </main>
      </div>
    </div>
  </div>
</template>

<style scoped>
.shell {
  position: relative;
  height: 100%;
  background: var(--pulse-bg);
  color: var(--pulse-text);
  overflow: hidden;
}
.shell-in {
  position: relative;
  z-index: 1;
  height: 100%;
  display: flex;
}
.col {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.main {
  flex: 1;
  overflow-y: auto;
  padding: 24px;
}
.backdrop {
  display: none;
}
@media (max-width: 900px) {
  .backdrop {
    display: block;
    position: fixed;
    inset: 0;
    z-index: 45;
    background: rgba(3, 4, 6, 0.6);
    backdrop-filter: blur(3px);
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.2s;
  }
  .backdrop.show {
    opacity: 1;
    pointer-events: auto;
  }
  .main {
    padding: 16px;
    padding-bottom: calc(16px + env(safe-area-inset-bottom));
  }
}
@media (max-width: 640px) {
  .main {
    padding: 12px;
    padding-bottom: calc(12px + env(safe-area-inset-bottom));
  }
}
</style>
