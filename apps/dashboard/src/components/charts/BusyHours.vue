<script setup lang="ts">
import { computed, ref } from "vue";
import type { MetricPoint } from "@/api/types";

// The last seven days, one cell per hour: when is this server working hardest?
const props = defineProps<{ points: MetricPoint[]; now: number }>();

interface Cell {
  key: string;
  day: string;
  hour: number;
  avg?: number;
  peak?: number;
}
const picked = ref<Cell | null>(null);
const clock = (h: number) => `${String(h).padStart(2, "0")}:00`;

const days = computed(() => {
  const found = new Map<string, { sum: number; n: number; peak: number }>();
  for (const p of props.points) {
    const d = new Date(p.t * 1000);
    const key = `${d.toDateString()}-${d.getHours()}`;
    const c = found.get(key) ?? { sum: 0, n: 0, peak: 0 };
    c.sum += p.v;
    c.n++;
    c.peak = Math.max(c.peak, p.v);
    found.set(key, c);
  }
  return Array.from({ length: 7 }, (_, i) => {
    const d = new Date(props.now);
    d.setHours(12, 0, 0, 0);
    d.setDate(d.getDate() - (6 - i));
    const day = i === 6 ? "Today" : d.toLocaleDateString(undefined, { weekday: "short" });
    const cells: Cell[] = Array.from({ length: 24 }, (_, hour) => {
      const c = found.get(`${d.toDateString()}-${hour}`);
      return { key: `${i}-${hour}`, day, hour, avg: c && c.sum / c.n, peak: c?.peak };
    });
    return { day, cells };
  });
});
const filled = computed(() => days.value.flatMap((d) => d.cells).filter((c) => c.avg !== undefined));
const top = computed(() => Math.max(10, ...filled.value.map((c) => c.avg ?? 0)));
const tint = (c: Cell) => (c.avg === undefined ? undefined : `color-mix(in srgb, var(--pulse-accent) ${Math.round(8 + (c.avg / top.value) * 92)}%, var(--pulse-solid))`);

const summary = computed(() => {
  // One day says nothing about a habit.
  if (filled.value.length < 48) return "Two days of history are needed to show a pattern.";
  const hours = Array.from({ length: 24 }, (_, h) => {
    const v = filled.value.filter((c) => c.hour === h);
    return { h, avg: v.length ? v.reduce((s, c) => s + (c.avg ?? 0), 0) / v.length : NaN };
  }).filter((x) => !Number.isNaN(x.avg));
  hours.sort((a, b) => b.avg - a.avg);
  const [hi, lo] = [hours[0], hours[hours.length - 1]];
  if (hi.avg - lo.avg < 3) return "CPU use is about the same around the clock.";
  return `Usually busiest around ${clock(hi.h)} and quietest around ${clock(lo.h)}.`;
});
const n = (v?: number) => `${(v ?? 0) < 10 ? (v ?? 0).toFixed(1) : Math.round(v ?? 0)}%`;
</script>

<template>
  <div>
    <p class="say" aria-live="off">
      <template v-if="picked">{{ picked.day }} {{ clock(picked.hour) }}: {{ picked.avg === undefined ? "no data" : `${n(picked.avg)} on average, ${n(picked.peak)} at most` }}</template>
      <template v-else>{{ summary }}</template>
    </p>
    <div class="map" role="img" :aria-label="`CPU use per hour over seven days. ${summary}`" @mouseleave="picked = null">
      <template v-for="d in days" :key="d.day">
        <span class="day">{{ d.day }}</span>
        <i v-for="c in d.cells" :key="c.key" :class="{ none: c.avg === undefined, on: picked?.key === c.key }" :style="{ background: tint(c) }" @mouseenter="picked = c" @click="picked = c"></i>
      </template>
      <span></span>
      <span v-for="h in [0, 6, 12, 18]" :key="h" class="hour">{{ clock(h) }}</span>
    </div>
  </div>
</template>

<style scoped>
.say {
  min-height: 20px;
  margin: 0 0 14px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.map {
  display: grid;
  grid-template-columns: 46px repeat(24, minmax(0, 1fr));
  gap: 3px;
}
.day,
.hour {
  font-size: 11.5px;
  color: var(--pulse-text-muted);
}
.day {
  align-self: center;
}
.hour {
  grid-column: span 6;
  margin-top: 4px;
}
i {
  height: 22px;
  border-radius: 5px;
}
.none {
  background: color-mix(in srgb, var(--pulse-text-muted) 9%, transparent);
}
.on {
  outline: 2px solid var(--pulse-text);
}
@media (max-width: 640px) {
  .map {
    gap: 2px;
  }
  i {
    border-radius: 3px;
  }
}
</style>
