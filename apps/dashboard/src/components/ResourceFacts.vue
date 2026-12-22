<script setup lang="ts">
import { computed } from "vue";
import type { Resource } from "@/api/types";
import HealthBadge from "@/components/status/HealthBadge.vue";
import { bytes } from "@/lib/format";
import { flag, num, pct, ports, str, upFor } from "@/lib/resources";

// Everything discovery knows about one container, service or database.
const props = defineProps<{ resource: Resource }>();
const r = computed(() => props.resource);

const facts = computed(() => {
  const x = r.value;
  const up = upFor(str(x, "status") || str(x, "container_status"));
  const out: [string, string][] = [
    ["State", str(x, "status") || str(x, "container_status") || x.status || ""],
    ["Up for", up],
    ["Engine", str(x, "engine")],
    ["Image", str(x, "image")],
    ["Project", str(x, "compose_project")],
    ["Compose service", str(x, "compose_service")],
    ["Container", str(x, "container")],
    ["Exposure", str(x, "exposure")],
    ["Upstream", str(x, "upstream")],
    ["Process", [str(x, "process"), str(x, "pid") && `pid ${str(x, "pid")}`].filter(Boolean).join(", ")],
    ["Unit", str(x, "unit")],
    ["File", str(x, "file")],
    ["Size on disk", num(x, "size_bytes") !== undefined ? bytes(num(x, "size_bytes")!) : ""],
    ["Found by", x.detected_by],
  ];
  return out.filter(([, v]) => v);
});
const mem = computed(() => num(r.value, "memory_bytes"));
const limit = computed(() => num(r.value, "memory_limit"));
const warnings = computed(() =>
  [
    flag(r.value, "privileged") && "Runs in privileged mode, with full access to the host.",
    str(r.value, "ipc_mode") === "host" && "Shares the host's IPC namespace.",
    flag(r.value, "blank_password") && "Allows a blank password.",
    flag(r.value, "weak_credentials") && "Uses a default or easily guessed password.",
    str(r.value, "exposure") === "public" && "Listens on a public address. Check that a firewall protects it.",
  ].filter(Boolean),
);
</script>

<template>
  <div class="facts">
    <HealthBadge :status="r.health" />
    <ul v-if="warnings.length" class="warn">
      <li v-for="w in warnings" :key="String(w)">{{ w }}</li>
    </ul>
    <div v-if="num(r, 'cpu_percent') !== undefined || mem !== undefined" class="use">
      <div v-if="num(r, 'cpu_percent') !== undefined">
        <b>{{ pct(num(r, "cpu_percent")) }}</b><span>CPU</span>
      </div>
      <div v-if="mem !== undefined">
        <b>{{ bytes(mem) }}</b><span>Memory{{ limit ? ` of ${bytes(limit)}` : "" }}</span>
      </div>
      <div v-if="num(r, 'net_rx_bytes') !== undefined">
        <b>{{ bytes(num(r, "net_rx_bytes")!) }}</b><span>Received</span>
      </div>
      <div v-if="num(r, 'net_tx_bytes') !== undefined">
        <b>{{ bytes(num(r, "net_tx_bytes")!) }}</b><span>Sent</span>
      </div>
    </div>
    <dl>
      <div v-for="[k, v] in facts" :key="k"><dt>{{ k }}</dt><dd>{{ v }}</dd></div>
    </dl>
    <template v-if="ports(r).length">
      <h3>Ports</h3>
      <div class="tags">
        <span v-for="p in ports(r)" :key="p.text" :class="{ pub: p.published }">{{ p.text }}</span>
      </div>
      <p class="note">Host → container. Highlighted ports are published on the host.</p>
    </template>
    <template v-if="r.networks?.length">
      <h3>Networks</h3>
      <div class="tags"><span v-for="n in r.networks" :key="n">{{ n }}</span></div>
    </template>
    <template v-if="r.volumes?.length">
      <h3>Volumes</h3>
      <ul class="vols"><li v-for="v in r.volumes" :key="v">{{ v }}</li></ul>
    </template>
  </div>
</template>

<style scoped>
.facts {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 14px;
  font-size: 13px;
}
.warn {
  margin: 0;
  padding: 10px 12px 10px 28px;
  border-radius: 10px;
  background: color-mix(in srgb, var(--pulse-degraded) 13%, transparent);
  list-style: disc;
  line-height: 1.5;
}
.use {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  width: 100%;
}
.use div {
  padding: 11px 12px;
  border-radius: 12px;
  background: var(--pulse-solid-2);
}
.use b {
  display: block;
  font-family: var(--pulse-font-display);
  font-size: 19px;
}
.use span,
.note {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.note {
  margin: -6px 0 0;
}
dl {
  width: 100%;
  margin: 0;
}
dl div {
  display: grid;
  grid-template-columns: 120px 1fr;
  gap: 12px;
  padding: 8px 0;
  border-bottom: 1px solid var(--pulse-border);
}
dt {
  color: var(--pulse-text-muted);
}
dd {
  margin: 0;
  overflow-wrap: anywhere;
}
h3 {
  margin: 4px 0 -6px;
  font-size: 13px;
  font-weight: 700;
}
.tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.tags span {
  padding: 4px 9px;
  border-radius: 8px;
  background: var(--pulse-solid-2);
  border: 1px solid var(--pulse-border);
  font-size: 12px;
}
.tags .pub {
  border-color: var(--pulse-accent);
  color: var(--pulse-accent);
}
.vols {
  margin: 0;
  padding: 0;
  list-style: none;
  width: 100%;
}
.vols li {
  padding: 6px 0;
  font-size: 12px;
  overflow-wrap: anywhere;
  color: var(--pulse-text-muted);
}
</style>
