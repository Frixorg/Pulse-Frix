<script setup lang="ts">
import { computed } from "vue";
import type { Routine, RoutineRun, RunStatus } from "@/api/types";
import { clock, lasted, STATUS_TEXT, statusColor } from "@/lib/runs";
import { timeAgo } from "@/lib/format";
import StepMark from "./StepMark.vue";

// A routine as the path its commands take: one stop per step, lit up to where
// the last run got.
const props = defineProps<{ routine: Routine; last?: RoutineRun; busy: boolean; ready: boolean; now: number }>();
defineEmits<{ (e: "run"): void; (e: "edit"): void; (e: "open", run: string): void }>();

const running = computed(() => props.last?.status === "running");
const statusOf = (i: number): RunStatus => (running.value ? props.last?.steps[i]?.status ?? "pending" : "pending");
</script>

<template>
  <article class="routine" :class="{ running }">
    <header>
      <div class="t">
        <h3>{{ routine.name }}</h3>
        <p>
          <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h4l2 2.5h8a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" /></svg>
          <span>{{ routine.dir || "Home folder" }}</span>
        </p>
      </div>
      <button type="button" class="edit" :aria-label="`Edit ${routine.name}`" @click="$emit('edit')">
        <svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 20h4L19 9a2.1 2.1 0 0 0-3-3L5 17z" /></svg>
      </button>
    </header>

    <ol class="path">
      <li v-for="(s, i) in routine.steps.slice(0, 5)" :key="i" :class="statusOf(i)" :style="{ '--s': statusColor(statusOf(i)) }"><i></i><span>{{ s.name }}</span></li>
      <li v-if="routine.steps.length > 5" class="more"><i></i><span>{{ routine.steps.length - 5 }} more</span></li>
    </ol>

    <footer>
      <button v-if="last" type="button" class="last" @click="$emit('open', last.id)">
        <StepMark :key="last.status" :status="last.status" :size="18" />
        <span><b :style="{ color: statusColor(last.status) }">{{ STATUS_TEXT[last.status] }}</b> {{ running ? clock(lasted(last, now)) : timeAgo(last.started_at) }}</span>
      </button>
      <span v-else class="never">Never run</span>
      <button v-if="running && last" type="button" class="btn btn-glass go" @click="$emit('open', last.id)">Watch</button>
      <button v-else type="button" class="btn btn-primary go" :disabled="busy || !ready" :aria-label="`Run ${routine.name}`" @click="$emit('run')">
        <svg viewBox="0 0 24 24" width="13" height="13" fill="currentColor" aria-hidden="true"><path d="M7 4.8v14.4a1 1 0 0 0 1.5.9l12-7.2a1 1 0 0 0 0-1.8l-12-7.2a1 1 0 0 0-1.5.9z" /></svg>
        {{ busy ? "Starting…" : "Run" }}
      </button>
    </footer>
  </article>
</template>

<style scoped>
.routine {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 18px;
  border: 1px solid var(--pulse-border);
  border-radius: 16px;
  background: var(--pulse-solid);
  transition: border-color 0.2s;
}
.routine:hover {
  border-color: color-mix(in srgb, var(--pulse-text-muted) 45%, transparent);
}
.routine.running {
  border-color: color-mix(in srgb, var(--pulse-accent) 55%, transparent);
}
header {
  display: flex;
  gap: 10px;
}
.t {
  flex: 1;
  min-width: 0;
}
h3 {
  margin: 0;
  font-size: 16.5px;
  font-weight: 700;
  overflow-wrap: anywhere;
}
.t p {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 5px 0 0;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.t svg {
  flex-shrink: 0;
}
.t span {
  min-width: 0;
  overflow-wrap: anywhere;
}
.edit {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  margin: -6px -6px 0 0;
  border: 0;
  border-radius: 10px;
  background: none;
  color: var(--pulse-text-muted);
  cursor: pointer;
}
.edit:hover {
  background: var(--pulse-surface-2);
  color: var(--pulse-text);
}
.path {
  flex: 1;
  margin: 16px 0 18px;
  padding: 0;
  list-style: none;
}
.path li {
  position: relative;
  display: flex;
  align-items: center;
  gap: 12px;
  height: 26px;
  font-size: 13px;
}
.path span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.path i {
  position: relative;
  z-index: 1;
  width: 9px;
  height: 9px;
  flex-shrink: 0;
  border: 2px solid color-mix(in srgb, var(--pulse-text-muted) 60%, transparent);
  border-radius: 50%;
  background: var(--pulse-solid);
  transition: background 0.3s, border-color 0.3s;
}
.path li:not(:last-child)::after {
  content: "";
  position: absolute;
  left: 3.5px;
  top: 17px;
  height: 18px;
  width: 2px;
  background: color-mix(in srgb, var(--pulse-text-muted) 28%, transparent);
}
.path li.success i,
.path li.running i {
  border-color: var(--s);
  background: var(--s);
}
.path li.success::after {
  background: var(--s);
}
.path li.running i {
  animation: beat 1.2s ease-out infinite;
}
.path li.running span {
  font-weight: 700;
}
.more {
  color: var(--pulse-text-muted);
}
footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.last {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  min-height: 36px;
  padding: 0;
  border: 0;
  background: none;
  color: var(--pulse-text-muted);
  font: inherit;
  font-size: 12.5px;
  text-align: left;
  cursor: pointer;
}
.last:hover span {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.never {
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.go {
  flex-shrink: 0;
}
.btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
  transform: none;
}
@keyframes beat {
  from {
    box-shadow: 0 0 0 0 color-mix(in srgb, var(--s) 60%, transparent);
  }
  to {
    box-shadow: 0 0 0 8px transparent;
  }
}
@media (max-width: 640px) {
  .go {
    min-height: 44px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .path li.running i {
    animation: none;
  }
}
</style>
