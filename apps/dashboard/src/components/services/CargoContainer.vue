<script setup lang="ts">
import { computed } from "vue";
import type { Resource } from "@/api/types";
import { bytes } from "@/lib/format";
import { healthTone, isRunning, needsAttention, pct, ports, total } from "@/lib/resources";

// One project as a flat, minimal shipping container: a tinted box with fine
// ribs, four corner blocks and a pair of doors that slide apart when open.
const props = defineProps<{ name: string; items: Resource[]; open: boolean }>();
defineEmits<{ (e: "toggle"): void }>();

const TINTS = ["#f0885c", "#5b9df5", "#4cc38a", "#d9a93a", "#e0709a", "#3fb8c4", "#9a86f0", "#8b9bb0"];
const tint = computed(() => {
  let h = 7;
  for (const c of props.name) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return TINTS[h % TINTS.length];
});
const running = computed(() => props.items.filter(isRunning).length);
const bad = computed(() => props.items.filter(needsAttention).length);
const cpu = computed(() => total(props.items, "cpu_percent"));
const mem = computed(() => total(props.items, "memory_bytes"));
const published = computed(() => [
  ...new Set(props.items.flatMap((r) => ports(r).filter((p) => p.published).map((p) => p.text.split(" ")[0]))),
]);
</script>

<template>
  <button
    type="button"
    class="cargo"
    :class="{ open, empty: !items.length }"
    :style="{ '--tint': tint }"
    :aria-expanded="open"
    :aria-label="`${name}: ${running} of ${items.length} running${bad ? `, ${bad} need attention` : ''}. ${open ? 'Close' : 'Open'}`"
    @click="$emit('toggle')"
  >
    <i class="corner tl"></i><i class="corner tr"></i><i class="corner bl"></i><i class="corner br"></i>
    <span class="hull">
      <span class="side">
        <span class="name">{{ name }}</span>
        <span class="count">
          {{ items.length ? `${running} of ${items.length} running` : "Empty" }}
          <em v-if="bad">{{ bad }} {{ bad === 1 ? "needs" : "need" }} attention</em>
        </span>
        <span class="load" aria-hidden="true">
          <i v-for="r in items.slice(0, 24)" :key="r.id" :style="{ background: healthTone(r.health) }"></i>
        </span>
        <span class="stats">
          <span><small>CPU</small>{{ pct(cpu) }}</span>
          <span><small>Memory</small>{{ mem === undefined ? "–" : bytes(mem) }}</span>
          <span class="ports"><small>Ports</small>{{ published.slice(0, 2).join(", ") || "none" }}{{ published.length > 2 ? ` +${published.length - 2}` : "" }}</span>
        </span>
      </span>
      <span class="doors" aria-hidden="true"><i></i><i></i></span>
    </span>
  </button>
</template>

<style scoped>
.cargo {
  --line: color-mix(in srgb, var(--tint) 42%, var(--pulse-solid));
  position: relative;
  display: block;
  width: 100%;
  padding: 4px;
  border: 0;
  background: none;
  color: var(--pulse-text);
  text-align: left;
  cursor: pointer;
}
/* Corner blocks sit just proud of the box: the detail that makes it read as a
   container rather than a card. */
.corner {
  position: absolute;
  width: 20px;
  height: 14px;
  border-radius: 4px;
  background: var(--line);
  transition: background 0.2s;
}
.tl {
  top: 0;
  left: 0;
}
.tr {
  top: 0;
  right: 0;
}
.bl {
  bottom: 0;
  left: 0;
}
.br {
  bottom: 0;
  right: 0;
}
.hull {
  position: relative;
  display: flex;
  min-height: 158px;
  overflow: hidden;
  border-radius: 6px;
  border: 1.5px solid var(--line);
  background: color-mix(in srgb, var(--tint) 9%, var(--pulse-solid));
  transition: border-color 0.2s, background 0.2s;
}
.cargo:hover .hull {
  background: color-mix(in srgb, var(--tint) 14%, var(--pulse-solid));
}
.cargo.open .hull,
.cargo:hover .hull {
  border-color: var(--tint);
}
.cargo.open .corner,
.cargo:hover .corner {
  background: var(--tint);
}
.side {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  padding: 17px 16px 15px 18px;
}
.name {
  font-family: var(--pulse-font-display);
  font-size: 18px;
  font-weight: 700;
  line-height: 1.2;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.count {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 10px;
  margin-top: 4px;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.count em {
  font-style: normal;
  color: var(--pulse-degraded);
}
/* One segment per service, coloured by its health. */
.load {
  display: flex;
  gap: 3px;
  height: 4px;
  margin: 14px 0;
}
.load i {
  flex: 0 1 26px;
  border-radius: 2px;
}
.stats {
  display: flex;
  gap: 20px;
  margin-top: auto;
  font-size: 13.5px;
  font-weight: 700;
}
.stats > span {
  white-space: nowrap;
}
.stats .ports {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
.stats small {
  display: block;
  margin-bottom: 1px;
  font-size: 11.5px;
  font-weight: 400;
  color: var(--pulse-text-muted);
}
.doors {
  display: flex;
  width: 76px;
  flex-shrink: 0;
  overflow: hidden;
  border-left: 1.5px solid var(--line);
  background: color-mix(in srgb, var(--tint) 34%, var(--pulse-solid));
}
.doors i {
  position: relative;
  flex: 1;
  /* Fine ribs, the only texture left. */
  background:
    linear-gradient(90deg, color-mix(in srgb, var(--tint) 24%, transparent) 1px, transparent 1px) 0 0 / 25% 100%,
    color-mix(in srgb, var(--tint) 9%, var(--pulse-solid));
  transition: transform 0.32s cubic-bezier(0.2, 0.8, 0.2, 1);
}
.doors i + i {
  border-left: 1.5px solid var(--line);
}
/* Handle. */
.doors i::after {
  content: "";
  position: absolute;
  top: calc(50% - 13px);
  width: 3px;
  height: 26px;
  border-radius: 2px;
  background: var(--tint);
}
.doors i:first-child::after {
  right: 7px;
}
.doors i:last-child::after {
  left: 7px;
}
.open .doors i:first-child {
  transform: translateX(-62%);
}
.open .doors i:last-child {
  transform: translateX(62%);
}
.empty .hull {
  border-style: dashed;
}
@media (prefers-reduced-motion: reduce) {
  .doors i {
    transition: none;
  }
}
</style>
