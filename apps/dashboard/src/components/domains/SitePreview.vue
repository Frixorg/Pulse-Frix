<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { api } from "@/api/client";
import type { SiteCheck } from "@/api/types";
import { framesBlocked } from "./frames";
import { tintOf } from "@/lib/tint";

// The site itself, live and scaled down, in a small browser window. Sites that
// refuse to be framed show their own share image instead, or their icon and
// title when they have none.
const props = defineProps<{ serverId: string; fqdn: string; check?: SiteCheck }>();

const WIDTH = 1280;
const HEIGHT = 800;
const screen = ref<HTMLElement | null>(null);
const width = ref(0);
const loaded = ref(false);
const coverFailed = ref(false);
const iconFailed = ref(false);

const c = computed(() => props.check);
const live = computed(() => {
  if (!c.value?.reachable || !c.value.embeddable || framesBlocked.value) return false;
  const u = new URL(c.value.url);
  // Browsers refuse http pages inside an https one; and never frame ourselves.
  return u.host !== location.host && (u.protocol === "https:" || location.protocol === "http:");
});
const cover = computed(() => !live.value && c.value?.has_cover && !coverFailed.value);

let ro: ResizeObserver | undefined;
onMounted(() => {
  ro = new ResizeObserver(([e]) => (width.value = e.contentRect.width));
  if (screen.value) ro.observe(screen.value);
});
onBeforeUnmount(() => ro?.disconnect());
</script>

<template>
  <div class="window" :style="{ '--c': c?.theme_color && !live ? c.theme_color : tintOf(fqdn) }">
    <div class="bar" aria-hidden="true"><i></i><i></i><i></i><span>{{ fqdn }}</span></div>
    <div ref="screen" class="screen">
      <img v-if="cover" class="cover" :src="api.domainImage(serverId, fqdn, 'cover')" alt="" loading="lazy" @error="coverFailed = true" />
      <div v-else-if="c && !(live && loaded)" class="card-face" :class="{ dead: !c.reachable }">
        <img v-if="c.reachable && c.has_icon && !iconFailed" :src="api.domainImage(serverId, fqdn, 'icon')" alt="" loading="lazy" @error="iconFailed = true" />
        <b v-else aria-hidden="true">{{ fqdn[0].toUpperCase() }}</b>
        <span>{{ c.reachable ? c.title || fqdn : c.error }}</span>
      </div>
      <div v-else-if="!c" class="wait" aria-hidden="true"></div>
      <iframe
        v-if="live && width"
        :src="c!.url"
        :class="{ loaded }"
        :style="{ width: `${WIDTH}px`, height: `${HEIGHT}px`, transform: `scale(${width / WIDTH})` }"
        :title="`Preview of ${fqdn}`"
        sandbox="allow-scripts allow-same-origin"
        referrerpolicy="no-referrer"
        tabindex="-1"
        aria-hidden="true"
        @load="loaded = true"
      ></iframe>
    </div>
  </div>
</template>

<style scoped>
.window {
  overflow: hidden;
  border-radius: 12px 12px 0 0;
  border-bottom: 1px solid var(--pulse-border);
}
.bar {
  display: flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 12px;
  background: var(--pulse-solid-2);
}
.bar i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: color-mix(in srgb, var(--pulse-text-muted) 45%, transparent);
}
.bar span {
  flex: 1;
  margin: 0 27px 0 6px;
  padding: 2px 10px;
  border-radius: 6px;
  background: var(--pulse-solid);
  font-size: 11px;
  color: var(--pulse-text-muted);
  text-align: center;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.screen {
  position: relative;
  aspect-ratio: 1280 / 800;
  overflow: hidden;
  background: color-mix(in srgb, var(--c) 10%, var(--pulse-solid));
}
iframe {
  position: absolute;
  top: 0;
  left: 0;
  border: 0;
  transform-origin: 0 0;
  /* A picture of the site, not a way to use it. */
  pointer-events: none;
  opacity: 0;
  background: #fff;
  transition: opacity 0.35s;
}
iframe.loaded {
  opacity: 1;
}
.cover {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.card-face {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  height: 100%;
  padding: 18px;
  text-align: center;
  font-size: 13px;
}
.card-face img,
.card-face b {
  width: 52px;
  height: 52px;
  border-radius: 13px;
}
.card-face img {
  object-fit: contain;
}
.card-face b {
  display: grid;
  place-items: center;
  background: color-mix(in srgb, var(--c) 28%, var(--pulse-solid));
  font-family: var(--pulse-font-display);
  font-size: 24px;
}
.card-face span {
  display: -webkit-box;
  max-width: 300px;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
}
.dead {
  --c: var(--pulse-down) !important;
  color: var(--pulse-text-muted);
}
.wait {
  height: 100%;
  background: linear-gradient(100deg, transparent 30%, var(--pulse-surface-2) 50%, transparent 70%) 0 0 / 220% 100%;
  animation: sweep 1.4s linear infinite;
}
@keyframes sweep {
  from {
    background-position: 160% 0;
  }
  to {
    background-position: -60% 0;
  }
}
@media (prefers-reduced-motion: reduce) {
  .wait {
    animation: none;
  }
}
</style>
