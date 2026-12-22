<script setup lang="ts">
import { computed } from "vue";
import { RouterLink, useRouter } from "vue-router";
import { useServersStore } from "@/stores/servers";
import { useAuthStore } from "@/stores/auth";
import UserAvatar from "@/components/UserAvatar.vue";
import ThemeToggle from "@/components/ThemeToggle.vue";
import BrandMark from "@/components/BrandMark.vue";

defineProps<{ open?: boolean }>();

const servers = useServersStore();
const auth = useAuthStore();
const router = useRouter();

// Navigation mirrors docs/UI_IA.md. Settings + account live in the footer.
const nav: { name: string; label: string }[] = [
  { name: "dashboard", label: "Dashboard" },
  { name: "services", label: "Containers & services" },
  { name: "runtimes", label: "Runtimes" },
  { name: "domains", label: "Domains" },
  { name: "network", label: "Network" },
  { name: "storage", label: "Storage" },
  { name: "databases", label: "Databases" },
  { name: "inventory", label: "Inventory" },
  { name: "service-audit", label: "Service Audit" },
  { name: "logs", label: "Logs" },
  { name: "ssh", label: "SSH" },
  { name: "alerts", label: "Alerts" },
  { name: "metrics", label: "Metrics" },
  { name: "infrastructure", label: "Infrastructure" },
  { name: "security", label: "Security" },
  { name: "integrations", label: "Integrations" },
];

// Until the first server connects, keep the nav focused on getting set up.
const visible = computed(() =>
  servers.list.length > 0 ? nav : nav.filter((i) => i.name === "dashboard"),
);

// The logo beats only while at least one server is reporting in.
const live = computed(() =>
  servers.list.some((s) => s.status === "HEALTHY" || s.status === "DEGRADED"),
);

const email = computed(() => auth.session?.email ?? "");
const role = computed(() => auth.session?.role ?? "");
// Telegram accounts have a name but no email address.
const label = computed(() => auth.session?.name || email.value || "Signed in");

async function logout() {
  await auth.logout();
  router.push({ name: "login" });
}
</script>

<template>
  <aside class="sidebar" :class="{ open }">
    <RouterLink :to="{ name: 'dashboard' }" class="brand-row" aria-label="PulseFrix dashboard">
      <BrandMark :motion="live ? 'beat' : 'once'" />
      <span class="brand-name">PulseFrix</span>
    </RouterLink>

    <nav class="nav">
      <RouterLink
        v-for="item in visible"
        :key="item.name"
        :to="{ name: item.name }"
        class="nav-link"
        :active-class="item.name === 'dashboard' ? '' : 'nav-link-active'"
        exact-active-class="nav-link-active"
      >
        {{ item.label }}
      </RouterLink>
    </nav>

    <div class="foot">
      <RouterLink
        v-if="servers.list.length"
        :to="{ name: 'servers' }"
        class="nav-link"
        active-class="nav-link-active"
      >
        Servers
      </RouterLink>
      <RouterLink :to="{ name: 'settings' }" class="nav-link" active-class="nav-link-active">
        Settings
      </RouterLink>

      <div class="foot-row">
        <span class="foot-k">Appearance</span>
        <ThemeToggle :show-label="false"/>
      </div>

      <div class="profile">
        <RouterLink :to="{ name: 'settings' }" class="me" :title="email || label">
          <UserAvatar />
          <span class="who">
            <span class="who-email">{{ label }}</span>
            <span class="who-role">{{ role }}</span>
          </span>
        </RouterLink>
        <button class="signout" title="Sign out" aria-label="Sign out" @click="logout">
          <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
            <path d="M16 17l5-5-5-5M21 12H9" />
          </svg>
        </button>
      </div>
    </div>
  </aside>
</template>

<style scoped>
.sidebar {
  width: 236px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  border-right: 1px solid var(--pulse-border);
  background: rgba(255, 255, 255, 0.02);
  backdrop-filter: blur(14px);
  -webkit-backdrop-filter: blur(14px);
}
.brand-row {
  height: 60px;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 18px;
  border-bottom: 1px solid var(--pulse-border);
  color: var(--pulse-text);
  text-decoration: none;
  flex-shrink: 0;
}
.brand-name {
  font-family: var(--pulse-font-display);
  font-weight: 700;
  font-size: 18px;
  letter-spacing: -0.02em;
}
.nav {
  flex: 1;
  overflow-y: auto;
  padding: 10px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.foot {
  border-top: 1px solid var(--pulse-border);
  padding: 10px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.foot-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 2px 12px 6px;
}
.foot-k {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.profile {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 12px;
  background: var(--pulse-surface);
  border: 1px solid var(--pulse-border);
}
.me {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: 1;
  min-width: 0;
  color: inherit;
}
.who {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
}
.who-email {
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.who-role {
  font-size: 11px;
  color: var(--pulse-text-muted);
  text-transform: capitalize;
}
.signout {
  background: transparent;
  border: 0;
  color: var(--pulse-text-muted);
  cursor: pointer;
  padding: 6px;
  border-radius: 8px;
  display: grid;
  place-items: center;
}
.signout:hover {
  color: var(--pulse-down);
  background: rgba(248, 113, 113, 0.1);
}

/* Mobile: the sidebar becomes a slide-in drawer. */
@media (max-width: 900px) {
  .sidebar {
    position: fixed;
    top: 0;
    bottom: 0;
    left: 0;
    z-index: 50;
    transform: translateX(-100%);
    transition: transform 0.25s ease;
    box-shadow: 20px 0 60px rgba(0, 0, 0, 0.5);
    background: var(--pulse-solid);
  }
  .sidebar.open {
    transform: translateX(0);
  }
}
</style>
