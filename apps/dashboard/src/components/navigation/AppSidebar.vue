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
const nav: { name: string; label: string; icon: string; needs?: string }[] = [
  { name: "dashboard", label: "Dashboard", icon: "M4 4h7v9H4zM13 4h7v5h-7zM13 11h7v9h-7zM4 15h7v5H4z" },
  { name: "stack", label: "Stack", icon: "M12 3l9 5-9 5-9-5zM3 12.5l9 5 9-5M3 17l9 5 9-5" },
  { name: "domains", label: "Domains", icon: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM3 12h18M12 3c3.5 3 3.5 15 0 18M12 3c-3.5 3-3.5 15 0 18" },
  { name: "network", label: "Network", icon: "M9 3h6v5H9zM3 16h6v5H3zM15 16h6v5h-6zM12 8v4M6 16v-4h12v4" },
  { name: "storage", label: "Storage", icon: "M4 5h16v6H4zM4 13h16v6H4zM7.5 8h.01M7.5 16h.01" },
  { name: "databases", label: "Databases", icon: "M5 6c0-4 14-4 14 0v12c0 4-14 4-14 0zM5 6c0 4 14 4 14 0M5 12c0 4 14 4 14 0" },
  { name: "service-audit", label: "Cleanup", icon: "M12 3l2 6.5L20.5 12 14 14.5 12 21l-2-6.5L3.5 12 10 9.5zM19 3v4M17 5h4" },
  { name: "logs", label: "Logs", icon: "M4 6h16M4 12h10M4 18h13" },
  { name: "routines", label: "Routines", icon: "M7 4l12 8-12 8z", needs: "ssh.exec" },
  { name: "ssh", label: "SSH", icon: "M3 5h18v14H3zM7 9.5l3 2.5-3 2.5M12.5 15H17" },
  { name: "alerts", label: "Alerts", icon: "M6 9.5a6 6 0 0 1 12 0c0 6 2.5 7 2.5 7h-17S6 15.5 6 9.5M10 20h4" },
  { name: "metrics", label: "Metrics", icon: "M3 12h4l3-8 4 16 3-8h4" },
  { name: "security", label: "Security", icon: "M12 3l8 3v6c0 5-3.5 8-8 9.5C7.5 20 4 17 4 12V6zM8.5 12l2.5 2.5 4.5-5" },
];

const footNav = [
  { name: "servers", label: "Servers", icon: "M4 4h16v7H4zM4 13h16v7H4zM8 7.5h.01M8 16.5h.01" },
  { name: "settings", label: "Settings", icon: "M4 7h9M19 7h1M4 17h1M11 17h9M16 4.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM8 14.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z" },
  { name: "docs", label: "Docs", icon: "M12 6C9 4 6 4 3 5v14c3-1 6-1 9 1 3-2 6-2 9-1V5c-3-1-6-1-9 1zM12 6v14" },
];
const footVisible = computed(() => footNav.filter((i) => i.name !== "servers" || servers.list.length));

// Until the first server connects, keep the nav focused on getting set up.
const visible = computed(() =>
  servers.list.length > 0 ? nav.filter((i) => !i.needs || auth.can(i.needs)) : nav.filter((i) => i.name === "dashboard"),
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
        class="link"
        :active-class="item.name === 'dashboard' ? '' : 'on'"
        exact-active-class="on"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="item.icon" /></svg>
        {{ item.label }}
      </RouterLink>
    </nav>

    <div class="foot">
      <div class="tiles">
        <RouterLink v-for="item in footVisible" :key="item.name" :to="{ name: item.name }" class="tile" active-class="on">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="item.icon" /></svg>
          {{ item.label }}
        </RouterLink>
      </div>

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
.link,
.tile {
  color: var(--pulse-text-muted);
  transition: color 0.15s, background 0.15s;
}
.link {
  position: relative;
  display: flex;
  align-items: center;
  gap: 12px;
  flex-shrink: 0;
  min-height: 38px;
  padding: 0 12px;
  border-radius: 11px;
  font-size: 14px;
}
.link svg,
.tile svg {
  width: 19px;
  height: 19px;
  flex-shrink: 0;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.8;
  stroke-linecap: round;
  stroke-linejoin: round;
}
@media (hover: hover) {
  .link:hover,
  .tile:hover {
    color: var(--pulse-text);
    background: var(--pulse-surface);
  }
}
.link:active,
.tile:active {
  background: var(--pulse-surface-2);
}
.link.on,
.tile.on {
  color: var(--pulse-text);
  background: color-mix(in srgb, var(--pulse-accent) 13%, transparent);
}
.link.on {
  font-weight: 700;
}
.link.on svg,
.tile.on svg {
  color: var(--pulse-accent);
}
.tiles {
  display: flex;
  gap: 6px;
}
.tile {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 5px;
  padding: 9px 2px 8px;
  border-radius: 11px;
  font-size: 11.5px;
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
    width: min(320px, 86vw);
    border-right: 0;
    border-radius: 0 24px 24px 0;
    transform: translateX(-100%);
    /* Closed, it must not be reachable by keyboard. */
    visibility: hidden;
    transition: transform 0.3s cubic-bezier(0.22, 1, 0.36, 1), visibility 0.3s;
    background:
      radial-gradient(120% 40% at 0 0, color-mix(in srgb, var(--pulse-accent) 9%, transparent), transparent),
      var(--pulse-solid);
  }
  .sidebar.open {
    transform: translateX(0);
    visibility: visible;
    box-shadow: 20px 0 60px rgba(0, 0, 0, 0.5);
  }
  .brand-row {
    height: 68px;
    border-bottom: 0;
  }
  .brand-name {
    font-size: 21px;
  }
  .nav {
    padding: 4px 12px 20px;
    overscroll-behavior: contain;
    /* Fades out where more links wait below. */
    mask-image: linear-gradient(#000 calc(100% - 28px), transparent);
  }
  .link {
    min-height: 48px;
    gap: 15px;
    padding: 0 14px;
    border-radius: 14px;
    font-size: 16px;
  }
  .link svg,
  .tile svg {
    width: 22px;
    height: 22px;
  }
  .tile {
    padding: 11px 2px 9px;
    font-size: 13px;
  }
  .foot {
    padding: 10px 12px calc(12px + env(safe-area-inset-bottom));
  }
  .foot-k,
  .who-email {
    font-size: 14px;
  }
  .who-role {
    font-size: 12px;
  }
  .signout {
    width: 44px;
    height: 44px;
  }
}
</style>
