<script setup lang="ts">
import { computed } from "vue";
import type { Resource } from "@/api/types";
import { bytes } from "@/lib/format";
import { flag, healthTone, image, num, pct, ports, str, upFor } from "@/lib/resources";

const props = defineProps<{ resource: Resource; group?: string }>();
defineEmits<{ (e: "open"): void }>();

const img = computed(() => image(str(props.resource, "image")));
const cpu = computed(() => num(props.resource, "cpu_percent"));
const mem = computed(() => num(props.resource, "memory_bytes"));
const memPct = computed(() => {
  const l = num(props.resource, "memory_limit");
  return l && mem.value !== undefined ? (mem.value / l) * 100 : undefined;
});
const up = computed(() => upFor(str(props.resource, "status")));
const list = computed(() => ports(props.resource));
const risky = computed(
  () => flag(props.resource, "privileged") || flag(props.resource, "blank_password") || flag(props.resource, "weak_credentials"),
);
const hot = (n: number) => (n >= 90 ? "var(--pulse-down)" : n >= 70 ? "var(--pulse-degraded)" : "var(--pulse-accent)");
</script>

<template>
  <button type="button" class="unit" :style="{ '--led': healthTone(resource.health) }" @click="$emit('open')">
    <span class="head">
      <i class="led"></i>
      <span class="name">{{ resource.name }}</span>
      <span v-if="risky" class="risk" title="Has a security warning">!</span>
    </span>
    <span class="img">{{ img.name }}<b v-if="img.tag">{{ img.tag }}</b></span>
    <template v-if="cpu !== undefined || mem !== undefined">
      <span class="meter">
        <span>CPU</span>
        <i><u :style="{ width: `${Math.min(100, cpu ?? 0)}%`, background: hot(cpu ?? 0) }"></u></i>
        <span>{{ pct(cpu) }}</span>
      </span>
      <span class="meter">
        <span>Mem</span>
        <i><u :style="{ width: `${Math.min(100, memPct ?? 0)}%`, background: hot(memPct ?? 0) }"></u></i>
        <span>{{ mem === undefined ? "–" : bytes(mem) }}</span>
      </span>
    </template>
    <span class="foot">
      <span>{{ up ? `Up ${up}` : str(resource, "status") || resource.status || "Unknown" }}</span>
      <span v-if="list.length" class="ports">
        <b v-for="p in list.slice(0, 2)" :key="p.text" :class="{ pub: p.published }">{{ p.text }}</b>
        <template v-if="list.length > 2">+{{ list.length - 2 }}</template>
      </span>
    </span>
    <span v-if="group" class="group">in {{ group }}</span>
  </button>
</template>

<style scoped>
.unit {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  padding: 13px 14px;
  border-radius: 12px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-solid);
  color: var(--pulse-text);
  font-size: 12px;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s;
}
.unit:hover {
  border-color: var(--pulse-accent);
}
.head {
  display: flex;
  align-items: center;
  gap: 9px;
}
.led {
  width: 9px;
  height: 9px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--led);
}
.name {
  flex: 1;
  min-width: 0;
  font-size: 13.5px;
  font-weight: 700;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.risk {
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: var(--pulse-degraded);
  color: #241a00;
  font-weight: 700;
}
.img {
  color: var(--pulse-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.img b {
  margin-left: 7px;
  padding: 1px 6px;
  border-radius: 5px;
  background: var(--pulse-surface-2);
  font-weight: 500;
}
.meter {
  display: grid;
  grid-template-columns: 32px 1fr 62px;
  align-items: center;
  gap: 8px;
  color: var(--pulse-text-muted);
}
.meter span:last-child {
  text-align: right;
  color: var(--pulse-text);
}
.meter i {
  height: 5px;
  border-radius: 3px;
  background: color-mix(in srgb, var(--pulse-text-muted) 22%, transparent);
  overflow: hidden;
}
.meter u {
  display: block;
  height: 100%;
  min-width: 2px;
  border-radius: 3px;
}
.foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: auto;
  color: var(--pulse-text-muted);
}
.ports {
  display: flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
}
.ports b {
  padding: 1px 6px;
  border-radius: 5px;
  border: 1px solid var(--pulse-border);
  font-weight: 500;
}
.ports .pub {
  color: var(--pulse-accent);
}
.group {
  color: var(--pulse-text-muted);
}
</style>
