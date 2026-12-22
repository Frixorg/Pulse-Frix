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
const iconFailed = ref(false);
// What the share image turned out to be: a picture of the page, or only a
// logo, which cropped to a wide frame shows nothing but its middle.
const coverIs = ref<"" | "wide" | "logo" | "none">("");
const small = ref(false);
const color = ref("");

const src = (kind: "cover" | "icon") => api.domainImage(props.serverId, props.fqdn, kind);
function measure(e: Event) {
  const { naturalWidth: w, naturalHeight: h } = e.target as HTMLImageElement;
  coverIs.value = w / h >= 1.25 && w >= 300 ? "wide" : "logo";
}
// The site's own colour, read from its logo: the most vivid one wins.
function sample(e: Event) {
  const img = e.target as HTMLImageElement;
  small.value = img.naturalWidth < 48;
  const cv = document.createElement("canvas");
  cv.width = cv.height = 24;
  const ctx = cv.getContext("2d", { willReadFrequently: true });
  if (!ctx) return;
  ctx.drawImage(img, 0, 0, 24, 24);
  const px = ctx.getImageData(0, 0, 24, 24).data;
  const sum = [0, 0, 0, 0];
  for (let i = 0; i < px.length; i += 4) {
    const [r, g, b, a] = px.subarray(i, i + 4);
    const vivid = (Math.max(r, g, b) - Math.min(r, g, b)) / 255;
    const weight = (a / 255) * vivid * vivid;
    sum[0] += r * weight;
    sum[1] += g * weight;
    sum[2] += b * weight;
    sum[3] += weight;
  }
  if (sum[3] > 4) color.value = `rgb(${sum.slice(0, 3).map((v) => Math.round(v / sum[3])).join(" ")})`;
}

const c = computed(() => props.check);
const live = computed(() => {
  if (!c.value?.reachable || !c.value.embeddable || framesBlocked.value) return false;
  const u = new URL(c.value.url);
  // Browsers refuse http pages inside an https one; and never frame ourselves.
  return u.host !== location.host && (u.protocol === "https:" || location.protocol === "http:");
});
const cover = computed(() => !live.value && !!c.value?.reachable && c.value.has_cover && coverIs.value !== "none" && coverIs.value !== "logo");
const logo = computed(() => {
  if (!c.value?.reachable) return "";
  if (coverIs.value === "logo") return src("cover");
  return c.value.has_icon && !iconFailed.value ? src("icon") : "";
});
function logoFailed() {
  if (coverIs.value === "logo") coverIs.value = "none";
  else iconFailed.value = true;
}
// Many front pages are only a server's default page: say so.
const caption = computed(() => {
  const t = c.value?.title ?? "";
  if (/^(welcome to (nginx|openresty|caddy)|apache2? .*default page)/i.test(t)) return "Default server page";
  return t && t.toLowerCase() !== props.fqdn ? t : c.value?.description || "";
});
const tint = computed(() => color.value || (!live.value && c.value?.theme_color) || tintOf(props.fqdn));

let ro: ResizeObserver | undefined;
onMounted(() => {
  ro = new ResizeObserver(([e]) => (width.value = e.contentRect.width));
  if (screen.value) ro.observe(screen.value);
});
onBeforeUnmount(() => ro?.disconnect());
</script>

<template>
  <div class="window" :style="{ '--c': tint }">
    <div class="bar" aria-hidden="true"><i></i><i></i><i></i><span>{{ fqdn }}</span></div>
    <div ref="screen" class="screen">
      <template v-if="cover">
        <img v-if="coverIs === 'wide'" class="spill" :src="src('cover')" alt="" aria-hidden="true" />
        <img class="cover" :class="{ ready: coverIs === 'wide' }" :src="src('cover')" alt="" @load="measure" @error="coverIs = 'none'" />
      </template>
      <div v-else-if="c && !(live && loaded)" class="poster" :class="{ dead: !c.reachable }">
        <img v-if="logo" class="glow" :src="logo" alt="" aria-hidden="true" />
        <svg class="waves" viewBox="0 0 400 250" preserveAspectRatio="none" aria-hidden="true">
          <template v-if="c.reachable">
            <path v-for="i in 7" :key="i" :style="{ '--i': i }" :d="`M-200 ${150 + i * 13}c50-${34 - i * 3} 50-${34 - i * 3} 100 0s50 ${34 - i * 3} 100 0 50-${34 - i * 3} 100 0 50 ${34 - i * 3} 100 0 50-${34 - i * 3} 100 0 50 ${34 - i * 3} 100 0 50-${34 - i * 3} 100 0 50 ${34 - i * 3} 100 0`" />
          </template>
          <path v-else d="M0 222h150c8 0 9-20 17-20s10 40 19 40 10-20 18-20h196" />
        </svg>
        <div class="tile" :class="{ small: logo && small, bare: coverIs === 'logo' }">
          <img v-if="logo" :key="logo" :src="logo" alt="" @load="sample" @error="logoFailed" />
          <b v-else aria-hidden="true">{{ c.reachable ? fqdn[0].toUpperCase() : "!" }}</b>
        </div>
        <span v-if="c.reachable ? caption : c.error" class="cap">{{ c.reachable ? caption : c.error }}</span>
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
/* The whole picture, on a soft copy of itself instead of bars. */
.cover,
.spill {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}
.cover {
  object-fit: contain;
  opacity: 0;
  transition: opacity 0.35s;
}
.cover.ready {
  opacity: 1;
}
.spill {
  object-fit: cover;
  filter: blur(26px) saturate(1.3);
  transform: scale(1.2);
  opacity: 0.75;
}
.poster {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 14px;
  height: 100%;
  padding: 0 24px 22px;
  overflow: hidden;
  text-align: center;
  background: radial-gradient(120% 90% at 50% 0%, color-mix(in srgb, var(--c) 34%, var(--pulse-solid)), color-mix(in srgb, var(--c) 7%, var(--pulse-solid)) 78%);
}
.glow {
  position: absolute;
  top: -30%;
  left: 10%;
  width: 80%;
  height: 130%;
  object-fit: contain;
  filter: blur(46px) saturate(1.6);
  opacity: 0.38;
}
.waves {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  fill: none;
  stroke: var(--c);
  stroke-width: 1.4;
  stroke-linecap: round;
}
.waves path {
  vector-effect: non-scaling-stroke;
  opacity: calc(0.62 - var(--i, 1) * 0.07);
}
/* One wavelength is 200 units, so the loop has no seam. */
.window:hover .waves path {
  animation: roll calc(5s + var(--i, 1) * 0.9s) linear infinite;
}
.dead .waves path {
  opacity: 0.8;
  animation: none !important;
}
@keyframes roll {
  to { transform: translateX(200px); }
}
.tile {
  position: relative;
  display: grid;
  place-items: center;
  width: 84px;
  height: 84px;
  flex-shrink: 0;
  overflow: hidden;
  border-radius: 24px;
  background: color-mix(in srgb, var(--c) 12%, #fff);
  box-shadow: 0 16px 34px -12px color-mix(in srgb, var(--c) 70%, #000);
  transition: transform 0.4s cubic-bezier(0.22, 1, 0.36, 1);
}
.window:hover .tile {
  transform: translateY(-4px) scale(1.04);
}
.tile img {
  width: 56px;
  height: 56px;
  object-fit: contain;
}
.tile.small img {
  width: 36px;
  height: 36px;
}
.tile.bare {
  width: 104px;
  height: 104px;
}
.tile.bare img {
  width: 100%;
  height: 100%;
}
.tile b {
  font-family: var(--pulse-font-display);
  font-size: 38px;
  color: color-mix(in srgb, var(--c) 72%, #000);
}
.cap {
  position: relative;
  display: -webkit-box;
  max-width: 300px;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  font-size: 13.5px;
  font-weight: 600;
  text-wrap: balance;
}
.dead {
  --c: var(--pulse-down);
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
  .wait,
  .window:hover .waves path {
    animation: none;
  }
}
</style>
