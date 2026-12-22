<script setup lang="ts">
import { computed } from "vue";
import type { Resource } from "@/api/types";
import { bytes } from "@/lib/format";
import { healthTone, isRunning, needsAttention, pct, ports, total } from "@/lib/resources";

// One project drawn as the shipping container it is named after: corrugated
// steel, corner castings, and doors that swing open when it is selected.
const props = defineProps<{ name: string; items: Resource[]; open: boolean }>();
defineEmits<{ (e: "toggle"): void }>();

const PAINT = ["#b5492f", "#28618f", "#2f7355", "#8a6416", "#82374a", "#22747a", "#57549a", "#55616f"];
const paint = computed(() => {
  let h = 7;
  for (const c of props.name) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return PAINT[h % PAINT.length];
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
    :style="{ '--paint': paint }"
    :aria-expanded="open"
    :aria-label="`${name}: ${running} of ${items.length} running. ${open ? 'Close' : 'Open'}`"
    @click="$emit('toggle')"
  >
    <span class="rail top"><i></i><i></i></span>
    <span class="hull">
      <span class="side">
        <span class="stencil">{{ name }}</span>
        <span class="count">
          {{ items.length ? `${running}/${items.length} running` : "Empty" }}
          <em v-if="bad">{{ bad }} {{ bad === 1 ? "needs" : "need" }} attention</em>
        </span>
        <span class="lights" aria-hidden="true">
          <i v-for="r in items.slice(0, 18)" :key="r.id" :style="{ '--led': healthTone(r.health) }"></i>
          <small v-if="items.length > 18">+{{ items.length - 18 }}</small>
        </span>
        <span class="plate">
          <span><small>CPU</small>{{ pct(cpu) }}</span>
          <span><small>Memory</small>{{ mem === undefined ? "–" : bytes(mem) }}</span>
          <span class="wide"><small>Published</small>{{ published.slice(0, 3).join(", ") || "none" }}{{ published.length > 3 ? ` +${published.length - 3}` : "" }}</span>
        </span>
      </span>
      <span class="doorway" aria-hidden="true">
        <span class="inside"><i v-for="r in items.slice(0, 8)" :key="r.id"></i></span>
        <span class="door l"><i></i></span>
        <span class="door r"><i></i></span>
      </span>
    </span>
    <span class="rail bottom"><i></i><i></i></span>
  </button>
</template>

<style scoped>
.cargo {
  --dark: color-mix(in srgb, var(--paint) 68%, #000);
  --edge: color-mix(in srgb, var(--paint) 82%, #000);
  display: block;
  width: 100%;
  padding: 0;
  border: 0;
  background: none;
  color: #fff;
  text-align: left;
  cursor: pointer;
  border-radius: 4px;
  filter: drop-shadow(0 12px 14px rgba(0, 0, 0, 0.28));
  transition: transform 0.2s cubic-bezier(0.2, 0.8, 0.2, 1);
}
.cargo:hover {
  transform: translateY(-3px);
}
.cargo.open {
  transform: none;
}
.rail {
  position: relative;
  z-index: 1;
  display: flex;
  justify-content: space-between;
  height: 11px;
  background: linear-gradient(var(--edge), var(--dark));
}
.rail.top {
  border-radius: 3px 3px 0 0;
}
.rail.bottom {
  border-radius: 0 0 3px 3px;
}
/* Corner castings, with the slot a crane locks into. */
.rail i {
  width: 22px;
  height: 15px;
  margin-top: -2px;
  border-radius: 2px;
  background:
    radial-gradient(ellipse 5px 3px at center, #14171c 96%, transparent) center / 100% 100%,
    color-mix(in srgb, var(--paint) 45%, #9aa3ad);
}
.hull {
  display: flex;
  min-height: 168px;
}
.side {
  position: relative;
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  padding: 14px 14px 13px 16px;
  /* Corrugation: a lit face, a flat, a shaded face, a trough. */
  background: repeating-linear-gradient(
    90deg,
    color-mix(in srgb, var(--paint) 90%, #fff) 0 2px,
    var(--paint) 2px 11px,
    var(--edge) 11px 14px,
    color-mix(in srgb, var(--paint) 88%, #000) 14px 21px
  );
}
.stencil {
  font-family: var(--pulse-font-display);
  font-size: 21px;
  font-weight: 700;
  line-height: 1.15;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  text-shadow: 0 1px 2px rgba(0, 0, 0, 0.45);
}
.count {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  margin-top: 3px;
  font-size: 12.5px;
  text-shadow: 0 1px 2px rgba(0, 0, 0, 0.55);
}
.count em {
  padding: 1px 7px;
  border-radius: 4px;
  background: #ffd23f;
  color: #241a00;
  font-style: normal;
  font-weight: 700;
  font-size: 11.5px;
  text-shadow: none;
}
.lights {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
  margin: 12px 0;
  min-height: 9px;
}
.lights i {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: var(--led);
  box-shadow: 0 0 0 2px rgba(0, 0, 0, 0.35), 0 0 7px var(--led);
}
.lights small {
  font-size: 11px;
}
/* The white data plate every real container carries. */
.plate {
  display: flex;
  gap: 4px 14px;
  margin-top: auto;
  padding: 7px 10px;
  border-radius: 3px;
  background: #eceee9;
  color: #1a1f26;
  font-size: 12.5px;
  font-weight: 700;
}
.plate > span {
  white-space: nowrap;
}
.plate .wide {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
.plate small {
  display: block;
  font-size: 10.5px;
  font-weight: 500;
  color: #525b66;
}
.doorway {
  position: relative;
  width: 92px;
  flex-shrink: 0;
  display: flex;
  border-left: 5px solid var(--dark);
  background: #0c0e12;
  perspective: 420px;
}
.inside {
  position: absolute;
  inset: 16px 10px 8px;
  display: flex;
  flex-wrap: wrap-reverse;
  align-content: flex-start;
  gap: 3px;
}
.inside i {
  width: calc(50% - 2px);
  height: 26px;
  border-radius: 2px;
  background: linear-gradient(#c39a62, #96713f);
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.3), inset 0 8px 0 -6px rgba(255, 255, 255, 0.25);
}
.door {
  position: relative;
  flex: 1;
  background: linear-gradient(90deg, var(--paint), var(--edge));
  box-shadow: inset 0 0 0 1px var(--dark);
  transition: transform 0.45s cubic-bezier(0.3, 0.8, 0.3, 1);
}
.door.l {
  transform-origin: left;
}
.door.r {
  transform-origin: right;
}
/* Locking bar and its handle. */
.door::before {
  content: "";
  position: absolute;
  top: 5px;
  bottom: 5px;
  left: calc(50% - 2px);
  width: 4px;
  border-radius: 2px;
  background: linear-gradient(90deg, #dfe4e9, #8c969f);
}
.door i {
  position: absolute;
  top: 58%;
  left: calc(50% - 8px);
  width: 16px;
  height: 5px;
  border-radius: 2px;
  background: #cfd5da;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.5);
}
.open .door.l {
  transform: rotateY(-104deg);
}
.open .door.r {
  transform: rotateY(104deg);
}
.cargo.empty .hull {
  opacity: 0.65;
}
@media (prefers-reduced-motion: reduce) {
  .cargo,
  .door {
    transition: none;
  }
}
</style>
