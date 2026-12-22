<script setup lang="ts">
import { computed, ref } from "vue";
import { bytes } from "@/lib/format";

// One disk: how much is left, and a single bar showing what took the rest.
export interface DiskPart {
  label: string;
  bytes: number;
  /** 1 to 4; the colour itself depends on the theme. */
  slot: number;
  hint?: string;
}
const props = defineProps<{ title: string; subtitle: string; total: number; parts: DiskPart[] }>();

const hot = ref("");
const known = computed(() => props.parts.filter((p) => p.bytes > 0));
const used = computed(() => known.value.reduce((s, p) => s + p.bytes, 0));
const free = computed(() => Math.max(0, props.total - used.value));
const share = (n: number) => (props.total ? (n / props.total) * 100 : 0);
const pct = (n: number) => (share(n) < 1 && n ? "<1" : String(Math.round(share(n))));
const tone = computed(() => (share(used.value) >= 90 ? "down" : share(used.value) >= 75 ? "warn" : ""));
</script>

<template>
  <section>
    <header>
      <p class="free"><strong :class="tone">{{ bytes(free) }}</strong> free</p>
      <p class="about"><b>{{ title }}</b>{{ subtitle }}</p>
    </header>
    <div class="bar" role="img" :aria-label="`${title}: ${bytes(used)} of ${bytes(total)} used, ${pct(used)}%`">
      <i
        v-for="p in known"
        :key="p.label"
        :class="[`s${p.slot}`, { dim: hot && hot !== p.label }]"
        :style="{ flexGrow: share(p.bytes) }"
        :title="`${p.label}: ${bytes(p.bytes)}`"
        @mouseenter="hot = p.label"
        @mouseleave="hot = ''"
      ></i>
      <i v-if="free" class="rest" :style="{ flexGrow: share(free) }">
        <span v-if="share(free) > 12">{{ pct(free) }}% free</span>
      </i>
    </div>
    <ul>
      <li v-for="p in known" :key="p.label" :class="{ dim: hot && hot !== p.label }" @mouseenter="hot = p.label" @mouseleave="hot = ''">
        <i :class="`s${p.slot}`"></i>
        <span>{{ p.label }}<b>{{ bytes(p.bytes) }} <em>{{ pct(p.bytes) }}%</em></b><small v-if="p.hint">{{ p.hint }}</small></span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
section {
  --s1: #3d85e8;
  --s2: #1fa974;
  --s3: #c08a1e;
  --s4: #8b74ea;
}
html.light section {
  --s1: #2a78d6;
  --s2: #1f9e6b;
  --s3: #b87a00;
  --s4: #7a5fe0;
}
.s1 {
  background: var(--s1);
}
.s2 {
  background: var(--s2);
}
.s3 {
  background: var(--s3);
}
.s4 {
  background: var(--s4);
}
header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 8px 24px;
}
p {
  margin: 0;
}
.free {
  font-size: 17px;
  color: var(--pulse-text-muted);
}
.free strong {
  margin-right: 4px;
  font-family: var(--pulse-font-display);
  font-size: clamp(40px, 6vw, 60px);
  line-height: 1;
  letter-spacing: -0.03em;
  color: var(--pulse-text);
}
.free .warn {
  color: var(--pulse-degraded);
}
.free .down {
  color: var(--pulse-down);
}
.about,
small {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.about b {
  margin-right: 10px;
  font-size: 13.5px;
  color: var(--pulse-text);
}
.bar {
  display: flex;
  gap: 3px;
  height: 52px;
  margin: 18px 0 20px;
  border-radius: 16px;
  overflow: hidden;
  animation: open 0.9s cubic-bezier(0.22, 1, 0.36, 1);
}
.bar i {
  flex-basis: 0;
  min-width: 4px;
  border-radius: 4px;
  transition: opacity 0.2s, flex-grow 0.6s cubic-bezier(0.22, 1, 0.36, 1);
}
.bar .rest {
  display: grid;
  place-items: center;
  background: color-mix(in srgb, var(--pulse-text-muted) 13%, transparent);
  font-size: 12.5px;
  font-style: normal;
  color: var(--pulse-text-muted);
}
.dim {
  opacity: 0.3;
}
ul {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 16px 24px;
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  gap: 10px;
  font-size: 13px;
  color: var(--pulse-text-muted);
  transition: opacity 0.2s;
}
li i {
  width: 10px;
  height: 10px;
  flex-shrink: 0;
  margin-top: 5px;
  border-radius: 3px;
}
li b {
  display: block;
  font-size: 17px;
  color: var(--pulse-text);
}
li em {
  margin-left: 4px;
  font-size: 12px;
  font-style: normal;
  font-weight: 400;
  color: var(--pulse-text-muted);
}
@keyframes open {
  from {
    clip-path: inset(0 100% 0 0 round 16px);
  }
  to {
    clip-path: inset(0 0 0 0 round 16px);
  }
}
@media (prefers-reduced-motion: reduce) {
  .bar {
    animation: none;
  }
}
</style>
