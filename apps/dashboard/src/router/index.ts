import { createRouter, createWebHistory, type RouteRecordRaw } from "vue-router";
import { useAuthStore } from "@/stores/auth";

// Route table.
//
// Cloud build: a public marketing landing lives at "/" and the authenticated
// dashboard lives under "/app".
//
// Self-hosted build (__SELF_HOSTED__): there is no marketing surface. "/"
// redirects straight to "/app", which the auth guard resolves to the dashboard
// for a signed-in user and to "/login" for everyone else. The marketing views
// are behind a `!__SELF_HOSTED__` branch, so Vite replaces the flag with a
// literal and Rollup drops both the branch and its dynamic imports — the
// landing chunks are never emitted into a self-hosted image.
//
// Views are lazy-loaded so the initial bundle stays small.
const publicRoutes: RouteRecordRaw[] = [];

if (!__SELF_HOSTED__) {
  publicRoutes.push(
    { path: "/", name: "landing", component: () => import("@/views/LandingView.vue"), meta: { public: true } },
  );
} else {
  publicRoutes.push({ path: "/", name: "root", redirect: { name: "dashboard" } });
}

const routes: RouteRecordRaw[] = [
  ...publicRoutes,
  {
    path: "/docs",
    component: () => import("@/layouts/DocsShell.vue"),
    meta: { public: true },
    children: [
      { path: "", name: "docs", component: () => import("@/views/DocsView.vue") },
      { path: ":slug", name: "doc", component: () => import("@/views/DocView.vue"), props: true },
    ],
  },
  // Pages that became part of the docs.
  { path: "/self-hosted", redirect: "/docs/self-hosting" },
  { path: "/welcome", redirect: "/docs/self-hosting" },
  { path: "/login", name: "login", component: () => import("@/views/LoginView.vue"), meta: { public: true } },
  // First-boot admin provisioning. Reachable only while the control plane
  // reports that no account exists yet; the API enforces the same rule.
  { path: "/setup", name: "setup", component: () => import("@/views/SetupView.vue"), meta: { public: true } },
  {
    path: "/app",
    component: () => import("@/layouts/AppShell.vue"),
    children: [
      { path: "", name: "dashboard", component: () => import("@/views/DashboardView.vue") },
      { path: "servers", name: "servers", component: () => import("@/views/ServersView.vue") },
      { path: "servers/:id", name: "server-detail", component: () => import("@/views/ServerDetailView.vue"), props: true },
      { path: "stack", name: "stack", component: () => import("@/views/StackView.vue") },
      // Pages that became part of the stack.
      { path: "services", redirect: { name: "stack" } },
      { path: "containers", redirect: { name: "stack" } },
      { path: "runtimes", redirect: { name: "stack", query: { view: "runtimes" } } },
      { path: "inventory", redirect: { name: "stack", query: { view: "ports" } } },
      { path: "infrastructure", redirect: { name: "stack", query: { view: "sources" } } },
      { path: "integrations", redirect: { name: "stack", query: { view: "sources" } } },
      { path: "domains", name: "domains", component: () => import("@/views/DomainsView.vue") },
      { path: "network", name: "network", component: () => import("@/views/NetworkView.vue") },
      { path: "storage", name: "storage", component: () => import("@/views/StorageView.vue") },
      { path: "databases", name: "databases", component: () => import("@/views/DatabasesView.vue") },
      { path: "service-audit", name: "service-audit", component: () => import("@/views/ServiceAuditView.vue") },
      { path: "logs", name: "logs", component: () => import("@/views/LogsView.vue") },
      { path: "routines", name: "routines", component: () => import("@/views/RoutinesView.vue") },
      { path: "ssh", name: "ssh", component: () => import("@/views/SshView.vue") },
      { path: "alerts", name: "alerts", component: () => import("@/views/AlertsView.vue") },
      { path: "metrics", name: "metrics", component: () => import("@/views/MetricsView.vue") },
      { path: "security", name: "security", component: () => import("@/views/SecurityView.vue") },
      { path: "settings", name: "settings", component: () => import("@/views/SettingsView.vue") },
    ],
  },
  { path: "/:pathMatch(.*)*", redirect: "/" },
];

export const router = createRouter({
  history: createWebHistory(),
  routes,
  // Only the public pages scroll the window; the dashboard scrolls inside.
  // DocView finds #anchors itself, once its text is there.
  scrollBehavior: (to, from, saved) => {
    if (saved) return new Promise((done) => setTimeout(() => done(saved), 80));
    if (to.path !== from.path && !to.hash) return { top: 0 };
  },
});

// Auth guard. Frontend guards are UX only; the API enforces authorization and
// the first-boot rule independently.
router.beforeEach(async (to) => {
  const auth = useAuthStore();
  if (!auth.checked) await auth.fetchSession();

  // First boot: no administrator exists yet, so everything funnels into the
  // provisioning wizard until one does.
  if (!auth.isAuthenticated) {
    if (!auth.setupChecked) await auth.fetchSetupStatus();
    if (auth.setupRequired) return to.name === "setup" ? true : { name: "setup" };
  }
  if (to.name === "setup") {
    return auth.isAuthenticated ? { name: "dashboard" } : { name: "login" };
  }

  if (to.meta.public) return true;
  if (!auth.isAuthenticated) return { name: "login", query: { redirect: to.fullPath } };
  return true;
});
