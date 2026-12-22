<script setup lang="ts">
import { computed, ref } from "vue";
import type { PortRow, Reach } from "@/lib/ports";
import PortJack from "@/components/network/PortJack.vue";
import SegControl from "@/components/SegControl.vue";

// Every listening port as a socket on a patch panel, with what sits behind it.
const props = defineProps<{ ports: PortRow[]; query: string }>();

const LOOK: Record<Reach, { label: string; color: string }> = {
  open: { label: "All addresses", color: "var(--pulse-degraded)" },
  bound: { label: "One address", color: "#5b9df5" },
  local: { label: "This server only", color: "var(--pulse-healthy)" },
  unknown: { label: "Address unknown", color: "#8b9bb0" },
};
const reach = ref<"all" | Reach>("all");
const shown = computed(() => {
  const q = props.query.trim().toLowerCase();
  return props.ports.filter((p) => (reach.value === "all" || p.reach === reach.value) && (!q || `${p.port} ${p.proto} ${p.owner}`.toLowerCase().includes(q)));
});
const options = computed(() => [
  { value: "all" as const, label: "All", count: props.ports.length },
  ...(["open", "bound", "local", "unknown"] as const)
    .map((r) => ({ value: r, label: LOOK[r].label, count: props.ports.filter((p) => p.reach === r).length }))
    .filter((o) => o.count),
]);
const unknown = computed(() => props.ports.some((p) => !p.owner));
</script>

<template>
  <section>
    <div class="head">
      <p>Ports on all addresses can be reached from outside unless a firewall blocks them.</p>
      <SegControl v-model="reach" label="Filter ports" :options="options" />
    </div>
    <div v-if="shown.length" class="panel">
      <div v-for="p in shown" :key="p.key" class="port">
        <PortJack :color="LOOK[p.reach].color" up />
        <span>
          <b>{{ p.port }}<small v-if="p.proto !== 'tcp'">/{{ p.proto }}</small></b>
          <span class="o" :title="p.owner">{{ p.owner || "Unknown owner" }}</span>
          <small>{{ LOOK[p.reach].label }}{{ p.where === "Container" ? ", container" : "" }}</small>
        </span>
      </div>
    </div>
    <p v-else class="none">{{ ports.length ? "No ports match." : "No listening ports reported yet." }}</p>
    <p v-if="unknown" class="none">
      Some ports have no known owner. To identify them, give the agent permission to read <code>/proc/&lt;pid&gt;/fd</code>, and <code>pid: host</code> when it runs in a container.
    </p>
  </section>
</template>

<style scoped>
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px 20px;
  margin-bottom: 14px;
}
.head p,
.none {
  margin: 0;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.none {
  margin-top: 14px;
}
.panel {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 235px), 1fr));
  gap: 4px;
  padding: 12px;
  border-radius: 14px;
  border: 1.5px solid var(--pulse-border);
  background: var(--pulse-solid);
}
.port {
  display: flex;
  align-items: center;
  gap: 13px;
  min-width: 0;
  padding: 9px;
}
.port > span {
  min-width: 0;
}
b {
  font-size: 16px;
}
.o,
.port > span > small {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.o {
  font-size: 13px;
}
small {
  font-size: 12px;
  font-weight: 400;
  color: var(--pulse-text-muted);
}
code {
  color: var(--pulse-text);
}
</style>
