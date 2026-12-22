<script setup lang="ts">
import { computed, onMounted } from "vue";
import { RouterLink, RouterView, useRoute } from "vue-router";
import AtmosphereBg from "@/components/AtmosphereBg.vue";
import BrandMark from "@/components/BrandMark.vue";
import ThemeToggle from "@/components/ThemeToggle.vue";
import { useAuthStore } from "@/stores/auth";

const auth = useAuthStore();
const route = useRoute();
const isAuthed = computed(() => auth.isAuthenticated);
onMounted(() => {
  if (!auth.checked) void auth.fetchSession();
});
</script>

<template>
  <div class="docs">
    <AtmosphereBg />
    <a class="skip" href="#doc">Skip to content</a>
    <header>
      <div class="bar">
        <RouterLink class="brand" to="/" aria-label="PulseFrix"><BrandMark motion="once" /><span>PulseFrix</span></RouterLink>
        <RouterLink class="here" to="/docs" :aria-current="route.name === 'docs' ? 'page' : undefined">Docs</RouterLink>
        <nav>
          <ThemeToggle :show-label="false" />
          <RouterLink class="in" :to="isAuthed ? '/app' : '/login'">{{ isAuthed ? "Dashboard" : "Sign in" }}</RouterLink>
        </nav>
      </div>
    </header>
    <RouterView />
  </div>
</template>

<style scoped>
.docs {
  min-height: 100vh;
  background: var(--pulse-bg);
  color: var(--pulse-text);
  font-family: var(--pulse-font-display);
}
header {
  position: sticky;
  top: 0;
  z-index: 5;
  border-bottom: 1px solid var(--pulse-border);
  background: color-mix(in srgb, var(--pulse-bg) 88%, transparent);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
}
.bar {
  display: flex;
  align-items: center;
  gap: 14px;
  max-width: 1320px;
  height: 64px;
  margin: 0 auto;
  padding: 0 24px;
}
a {
  color: inherit;
  text-decoration: none;
}
.brand {
  display: flex;
  align-items: center;
  gap: 9px;
  font-size: 18px;
  font-weight: 700;
  letter-spacing: -0.02em;
}
.here {
  padding-left: 14px;
  border-left: 1px solid var(--pulse-border);
  font-size: 16px;
  color: var(--pulse-text-muted);
}
.here:hover {
  color: var(--pulse-text);
}
nav {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-left: auto;
}
.in {
  display: inline-flex;
  align-items: center;
  min-height: 40px;
  padding: 0 18px;
  border: 1px solid var(--pulse-border);
  border-radius: 20px;
  font-size: 15px;
  font-weight: 500;
  white-space: nowrap;
  transition: border-color 0.2s ease;
}
.in:hover {
  border-color: var(--pulse-text-muted);
}
.skip {
  position: absolute;
  left: 16px;
  top: -60px;
  z-index: 6;
  padding: 10px 16px;
  border-radius: 10px;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
}
.skip:focus {
  top: 12px;
}
@media (max-width: 640px) {
  .bar {
    gap: 11px;
    padding: 0 16px;
  }
}
</style>
