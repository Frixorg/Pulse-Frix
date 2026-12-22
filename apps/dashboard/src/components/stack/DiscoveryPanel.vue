<script setup lang="ts">
import { computed } from "vue";
import type { DetectorResult, Resource } from "@/api/types";
import { isRunning, ports, str } from "@/lib/resources";

// Where the information on this page comes from: the monitoring tools on the
// server, and how each of the agent's detectors did on its last run.
const props = defineProps<{ detectors: DetectorResult[] | null; resources: Resource[] }>();

const TOOLS: { name: string; role: string; image: RegExp }[] = [
  { name: "Prometheus", role: "Stores metrics", image: /prometheus/ },
  { name: "node-exporter", role: "Host metrics", image: /node-exporter/ },
  { name: "cAdvisor", role: "Container metrics", image: /cadvisor/ },
  { name: "Alertmanager", role: "Routes alerts", image: /alertmanager/ },
  { name: "Grafana", role: "Charts", image: /grafana/ },
];
const tools = computed(() => {
  const containers = props.resources.filter((r) => r.type === "docker_container");
  const found = TOOLS.map((t) => {
    const c = containers.filter((r) => t.image.test(`${str(r, "image")} ${r.name}`));
    return { name: t.name, role: t.role, state: !c.length ? "Not installed" : c.some(isRunning) ? "Running" : "Stopped" };
  });
  const known = new Set(found.filter((t) => t.state !== "Not installed").map((t) => t.name.toLowerCase()));
  const other = props.resources
    .filter((r) => r.type === "existing_monitoring" && !known.has(r.name.toLowerCase()))
    .map((r) => ({ name: r.name, role: `Answers on port ${ports(r)[0]?.text ?? "?"}`, state: "Running" }));
  return [...found.filter((t) => !other.some((o) => o.name.toLowerCase() === t.name.toLowerCase())), ...other].sort(
    (a, b) => Number(a.state === "Not installed") - Number(b.state === "Not installed"),
  );
});
const state = (d: DetectorResult) => (d.error ? "Failed" : d.available ? "Working" : "Not used");
const sorted = computed(() => {
  const rank = { Failed: 0, Working: 1, "Not used": 2 };
  return [...(props.detectors ?? [])].sort((a, b) => rank[state(a)] - rank[state(b)] || b.count - a.count);
});
</script>

<template>
  <div>
    <h2>Monitoring tools</h2>
    <div class="grid">
      <div v-for="t in tools" :key="t.name" class="row" :class="{ dim: t.state === 'Not installed' }">
        <i :class="{ ok: t.state === 'Running', bad: t.state === 'Stopped' }"></i>
        <span><b>{{ t.name }}</b><small>{{ t.role }}</small></span>
        <em>{{ t.state }}</em>
      </div>
    </div>

    <h2>Detectors</h2>
    <p class="sub">What the agent looks for on this server. A detector that isn't used simply had nothing to read.</p>
    <p v-if="!detectors" class="sub">Loading…</p>
    <p v-else-if="!sorted.length" class="sub">The agent has not reported its detectors yet.</p>
    <div v-else class="grid">
      <div v-for="d in sorted" :key="d.id" class="row" :class="{ dim: state(d) === 'Not used' }">
        <i :class="{ ok: state(d) === 'Working', bad: state(d) === 'Failed' }"></i>
        <span>
          <b>{{ d.name.replace(/ Detector$/, "") }}</b>
          <small>{{ d.error || (d.available ? `Took ${d.duration_ms} ms` : d.reason) || "Not used" }}</small>
        </span>
        <em>{{ d.available ? `${d.count} found` : "" }}</em>
      </div>
    </div>
  </div>
</template>

<style scoped>
h2 {
  margin: 0 0 8px;
  font-size: 18px;
  font-weight: 700;
}
.sub {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr));
  gap: 0 26px;
  margin-bottom: 32px;
}
.row {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 11px 4px;
  border-bottom: 1px solid var(--pulse-border);
  font-size: 13.5px;
}
.row span {
  flex: 1;
  min-width: 0;
}
.row small {
  display: block;
  font-size: 12px;
  color: var(--pulse-text-muted);
  overflow-wrap: anywhere;
}
.row em {
  font-style: normal;
  font-size: 12.5px;
  color: var(--pulse-text-muted);
  white-space: nowrap;
}
.row i {
  width: 8px;
  height: 8px;
  flex-shrink: 0;
  border-radius: 50%;
  background: color-mix(in srgb, var(--pulse-text-muted) 45%, transparent);
}
.row .ok {
  background: var(--pulse-healthy);
}
.row .bad {
  background: var(--pulse-down);
}
.dim b {
  font-weight: 400;
}
</style>
