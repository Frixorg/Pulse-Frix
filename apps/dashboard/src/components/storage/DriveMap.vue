<script setup lang="ts">
import { computed, ref } from "vue";
import { bytes } from "@/lib/format";

// A disk drawn as a drive whose cells show what fills it.
export interface DrivePart {
  label: string;
  bytes: number;
  color: string;
  hint?: string;
}
const props = defineProps<{ title: string; subtitle: string; total: number; parts: DrivePart[] }>();

const CELLS = 200;
const hot = ref("");
const used = computed(() => props.parts.reduce((s, p) => s + p.bytes, 0));
const rows = computed(() => [
  ...props.parts.filter((p) => p.bytes > 0),
  { label: "Free", bytes: Math.max(0, props.total - used.value), color: "", hint: "" },
]);
const share = (n: number) => (props.total ? (n / props.total) * 100 : 0);
const cells = computed(() => {
  const out: { label: string; color: string }[] = [];
  let sum = 0;
  for (const p of rows.value) {
    sum += p.bytes;
    const end = p.color ? Math.min(CELLS, Math.max(out.length + 1, Math.round((share(sum) / 100) * CELLS))) : CELLS;
    while (out.length < end) out.push({ label: p.label, color: p.color });
  }
  return out;
});
</script>

<template>
  <section class="wrap">
    <div class="drive" role="img" :aria-label="`${title}: ${bytes(used)} of ${bytes(total)} used`">
      <i class="screw a"></i><i class="screw b"></i><i class="screw c"></i><i class="screw d"></i>
      <header>
        <div><b>{{ title }}</b><span>{{ subtitle }}</span></div>
        <strong>{{ Math.round(share(used)) }}%<small>used</small></strong>
      </header>
      <div class="cells">
        <i v-for="(c, i) in cells" :key="i" :class="{ free: !c.color, dim: hot && hot !== c.label }" :style="{ background: c.color || undefined, animationDelay: `${i * 2.5}ms` }"></i>
      </div>
      <span class="connector" aria-hidden="true"></span>
    </div>
    <ul>
      <li v-for="p in rows" :key="p.label" @mouseenter="hot = p.label" @mouseleave="hot = ''">
        <i :class="{ free: !p.color }" :style="{ background: p.color || undefined }"></i>
        <span class="l">{{ p.label }}<small v-if="p.hint">{{ p.hint }}</small></span>
        <b>{{ bytes(p.bytes) }}</b>
        <span class="p">{{ share(p.bytes) < 1 && p.bytes ? "<1" : Math.round(share(p.bytes)) }}%</span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.wrap {
  display: grid;
  grid-template-columns: minmax(0, 1.5fr) minmax(260px, 1fr);
  gap: 20px 32px;
  align-items: center;
}
.drive {
  position: relative;
  padding: 22px 26px 30px;
  border-radius: 16px;
  border: 1.5px solid var(--pulse-border);
  background: var(--pulse-solid);
}
.screw {
  position: absolute;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  border: 1.5px solid color-mix(in srgb, var(--pulse-text-muted) 50%, transparent);
}
.a {
  top: 9px;
  left: 9px;
}
.b {
  top: 9px;
  right: 9px;
}
.c {
  bottom: 9px;
  left: 9px;
}
.d {
  bottom: 9px;
  right: 9px;
}
header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 16px;
}
header b {
  display: block;
  font-family: var(--pulse-font-display);
  font-size: 18px;
}
header span,
small {
  font-size: 12px;
  font-weight: 400;
  color: var(--pulse-text-muted);
}
header strong {
  font-family: var(--pulse-font-display);
  font-size: 30px;
  line-height: 1;
}
header small {
  margin-left: 6px;
  font-family: var(--pulse-font-mono);
}
.cells {
  display: grid;
  grid-template-columns: repeat(25, 1fr);
  gap: 3px;
}
.cells i {
  aspect-ratio: 1.5;
  border-radius: 2.5px;
  transition: opacity 0.2s;
  animation: pop 0.3s backwards;
}
.free {
  background: color-mix(in srgb, var(--pulse-text-muted) 15%, transparent);
}
.dim {
  opacity: 0.22;
}
/* The contacts on the edge of the drive. */
.connector {
  position: absolute;
  left: 50%;
  bottom: -1.5px;
  width: 130px;
  height: 11px;
  transform: translateX(-50%);
  border-radius: 5px 5px 0 0;
  border: 1.5px solid var(--pulse-border);
  border-bottom: 0;
  background: repeating-linear-gradient(90deg, transparent 0 5px, var(--pulse-degraded) 5px 7px) 4px 4px / calc(100% - 8px) 100% no-repeat;
}
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 10px 4px;
  border-bottom: 1px solid var(--pulse-border);
  font-size: 13.5px;
}
li:last-child {
  border-bottom: 0;
}
li i {
  width: 12px;
  height: 12px;
  flex-shrink: 0;
  border-radius: 3px;
}
.l {
  flex: 1;
}
.l small {
  display: block;
}
.p {
  width: 40px;
  text-align: right;
  color: var(--pulse-text-muted);
}
@keyframes pop {
  from {
    opacity: 0;
    transform: scale(0.4);
  }
}
@media (max-width: 860px) {
  .wrap {
    grid-template-columns: 1fr;
  }
  .drive {
    padding: 22px 18px 28px;
  }
  .cells {
    grid-template-columns: repeat(20, 1fr);
  }
}
@media (prefers-reduced-motion: reduce) {
  .cells i {
    animation: none;
  }
}
</style>
