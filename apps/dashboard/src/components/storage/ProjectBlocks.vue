<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { bytes } from "@/lib/format";
import { tintOf } from "@/lib/tint";

// Projects as blocks sized by the space they take (a squarified treemap).
export interface Project {
  id: string;
  name: string;
  total: number;
}
const props = defineProps<{ projects: Project[] }>();
const model = defineModel<string>({ required: true });

const box = ref<HTMLElement | null>(null);
const width = ref(900);
const height = computed(() => (width.value < 560 ? 340 : 280));
let ro: ResizeObserver | undefined;
onMounted(() => {
  ro = new ResizeObserver(([e]) => (width.value = e.contentRect.width || 900));
  if (box.value) ro.observe(box.value);
});
onBeforeUnmount(() => ro?.disconnect());

interface Block extends Project {
  x: number;
  y: number;
  w: number;
  h: number;
}
const blocks = computed<Block[]>(() => {
  const items = props.projects.filter((p) => p.total > 0);
  const sum = items.reduce((s, p) => s + p.total, 0);
  if (!sum) return [];
  // A floor keeps the smallest projects visible next to a huge one.
  const weigh = (p: Project) => Math.max(p.total / sum, 0.012);
  const whole = items.reduce((s, p) => s + weigh(p), 0);
  const area = width.value * height.value;
  const todo = items.map((p) => ({ p, a: (weigh(p) / whole) * area })).sort((a, b) => b.a - a.a);
  const out: Block[] = [];
  let [x, y, w, h] = [0, 0, width.value, height.value];
  while (todo.length) {
    const side = Math.min(w, h);
    const row = [todo.shift()!];
    const worst = (r: typeof row) => {
      const s = r.reduce((t, i) => t + i.a, 0);
      return Math.max(...r.map((i) => Math.max((side * side * i.a) / (s * s), (s * s) / (side * side * i.a))));
    };
    while (todo.length && worst([...row, todo[0]]) <= worst(row)) row.push(todo.shift()!);
    const s = row.reduce((t, i) => t + i.a, 0);
    const depth = s / side;
    let at = 0;
    for (const { p, a } of row) {
      const len = a / depth;
      out.push(w >= h ? { ...p, x, y: y + at, w: depth, h: len } : { ...p, x: x + at, y, w: len, h: depth });
      at += len;
    }
    if (w >= h) [x, w] = [x + depth, w - depth];
    else [y, h] = [y + depth, h - depth];
  }
  return out;
});
</script>

<template>
  <div ref="box" class="map" :style="{ height: `${height}px` }">
    <button
      v-for="b in blocks"
      :key="b.id"
      type="button"
      :class="{ on: model === b.id }"
      :aria-pressed="model === b.id"
      :aria-label="`${b.name}, ${bytes(b.total)}`"
      :title="`${b.name} · ${bytes(b.total)}`"
      :style="{ left: `${b.x}px`, top: `${b.y}px`, width: `${b.w - 5}px`, height: `${b.h - 5}px`, '--c': tintOf(b.name) }"
      @click="model = model === b.id ? '' : b.id"
    >
      <template v-if="b.w > 74 && b.h > 46"><b>{{ b.name }}</b><span>{{ bytes(b.total) }}</span></template>
    </button>
  </div>
</template>

<style scoped>
.map {
  position: relative;
  margin-right: -5px;
}
button {
  position: absolute;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 1px;
  padding: 10px 12px;
  overflow: hidden;
  border-radius: 8px;
  border: 1.5px solid color-mix(in srgb, var(--c) 38%, var(--pulse-solid));
  background: color-mix(in srgb, var(--c) 13%, var(--pulse-solid));
  color: var(--pulse-text);
  text-align: left;
  cursor: pointer;
  transition: left 0.35s, top 0.35s, width 0.35s, height 0.35s, background 0.2s, border-color 0.2s;
}
button:hover,
button.on {
  border-color: var(--c);
  background: color-mix(in srgb, var(--c) 24%, var(--pulse-solid));
}
b,
span {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
b {
  font-size: 13px;
}
span {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
@media (prefers-reduced-motion: reduce) {
  button {
    transition: none;
  }
}
</style>
