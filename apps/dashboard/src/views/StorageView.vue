<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import { useServersStore } from "@/stores/servers";
import { api } from "@/api/client";
import type { Resource } from "@/api/types";
import PageHeader from "@/components/PageHeader.vue";
import EmptyState from "@/components/EmptyState.vue";
import RefreshButton from "@/components/RefreshButton.vue";
import DriveMap, { type DrivePart } from "@/components/storage/DriveMap.vue";
import ProjectBlocks from "@/components/storage/ProjectBlocks.vue";
import { bytes } from "@/lib/format";
import { num as maybe, str } from "@/lib/resources";
import { tintOf } from "@/lib/tint";

const { selected } = storeToRefs(useServersStore());
const all = ref<Resource[]>([]);
const loading = ref(false);
const loaded = ref(false);
const updatedAt = ref<number | null>(null);
const picked = ref("");

const num = (r: Resource, k: string) => maybe(r, k) ?? 0;
const bySize = (type: string) =>
  all.value.filter((r) => r.type === type && num(r, "total_bytes") > 0).sort((a, b) => num(b, "total_bytes") - num(a, "total_bytes"));
const disks = computed(() => bySize("filesystem"));
// Without "/", an extra disk is told apart by where people mount those.
const main = computed(
  () => disks.value.find((r) => r.name === "/") ?? disks.value.find((r) => !/^\/(mnt|media|data|backups?|srv|home|boot)(\/|$)/.test(r.name)) ?? disks.value[0],
);
const others = computed(() => disks.value.filter((r) => r !== main.value));
const docker = computed(() => all.value.find((r) => r.type === "docker_storage"));
const projects = computed(() =>
  bySize("storage_group").map((r) => ({
    id: r.id,
    name: r.name.replace(/[-_]/g, " "),
    total: num(r, "total_bytes"),
    volumes: num(r, "volume_bytes"),
    layers: num(r, "writable_bytes"),
    volumeCount: num(r, "volume_count"),
    containers: num(r, "container_count"),
  })),
);
const biggest = computed(() => projects.value[0]?.total ?? 1);
const writers = computed(() =>
  all.value
    .filter((r) => r.type === "container_storage")
    .sort((a, b) => num(b, "writable_bytes") - num(a, "writable_bytes"))
    .slice(0, 6),
);

// The agent may see the disk through one of its own mounts, so the path is
// not a useful name for it.
const mainTitle = computed(() => (main.value?.name === "/" ? "System disk" : "Main disk"));
const about = (r: Resource) => [str(r, "device").replace("/dev/", ""), str(r, "fstype"), bytes(num(r, "total_bytes"))].filter(Boolean).join(" · ");
const parts = computed<DrivePart[]>(() => {
  const used = main.value ? num(main.value, "used_bytes") : 0;
  if (!docker.value) return [{ label: "Used", bytes: used, color: "#5b9df5" }];
  const d = docker.value;
  const out: DrivePart[] = [
    { label: "Docker images", bytes: num(d, "images_bytes"), color: "#5b9df5" },
    { label: "Docker volumes", bytes: num(d, "volume_bytes"), color: "#4cc38a", hint: "Databases and uploads" },
    { label: "Container layers", bytes: num(d, "writable_bytes"), color: "#d9a93a", hint: "Written inside containers" },
  ];
  const known = out.reduce((s, p) => s + p.bytes, 0);
  // Docker keeps its data on another disk: do not charge it to this one.
  if (known > used) return [{ label: "Used", bytes: used, color: "#5b9df5" }];
  return [...out, { label: "Everything else", bytes: used - known, color: "#9a86f0", hint: "System, logs and other files" }];
});
const level = (n: number) => (n >= 90 ? "var(--pulse-down)" : n >= 75 ? "var(--pulse-degraded)" : "var(--pulse-accent)");

async function load() {
  const id = selected.value?.id;
  if (!id) return;
  loading.value = true;
  try {
    const got = (await api.discovery(id)).resources ?? [];
    if (id !== selected.value?.id) return;
    all.value = got;
    updatedAt.value = Date.now();
  } catch {
    if (id === selected.value?.id && !updatedAt.value) all.value = [];
  } finally {
    if (id === selected.value?.id) {
      loading.value = false;
      loaded.value = true;
    }
  }
}
onMounted(load);
watch(
  () => selected.value?.id,
  () => {
    all.value = [];
    picked.value = "";
    loaded.value = false;
    updatedAt.value = null;
    load();
  },
);
</script>

<template>
  <div>
    <PageHeader title="Storage" subtitle="What fills the disk, and which project put it there.">
      <template #actions><RefreshButton :loading="loading" :updated-at="updatedAt" :disabled="!selected" @refresh="load" /></template>
    </PageHeader>
    <EmptyState v-if="loaded && !disks.length && !projects.length" title="No disks discovered" />

    <DriveMap v-if="main" class="block" :title="mainTitle" :subtitle="about(main)" :total="num(main, 'total_bytes')" :parts="parts" />
    <p v-if="main && num(main, 'inode_pct') >= 80" class="warn">
      {{ num(main, "inode_pct") }}% of the disk's file slots are used. When they run out, no new files can be created even with space left.
    </p>

    <section v-if="others.length" class="block">
      <h2>Other disks</h2>
      <div class="bays">
        <div v-for="r in others" :key="r.id" class="bay" :style="{ '--p': `${Math.min(100, num(r, 'used_pct'))}%`, '--c': level(num(r, 'used_pct')) }">
          <div class="b-top"><b>{{ r.name }}</b><strong>{{ num(r, "used_pct") }}%</strong></div>
          <span class="meter"><i></i></span>
          <small>{{ bytes(num(r, "total_bytes") - num(r, "used_bytes")) }} free · {{ about(r) }}</small>
        </div>
      </div>
    </section>

    <section v-if="projects.length" class="block">
      <h2>By project</h2>
      <p class="sub">Volumes plus what containers wrote themselves. Images are shared, so they are not counted here.</p>
      <ProjectBlocks v-model="picked" :projects="projects" />
      <ul class="rows">
        <li v-for="p in projects" :key="p.id" :class="{ on: picked === p.id }" :style="{ '--c': tintOf(p.name) }">
          <i class="sw"></i>
          <span class="n"><b>{{ p.name }}</b><small>{{ p.containers }} {{ p.containers === 1 ? "container" : "containers" }}, {{ p.volumeCount }} {{ p.volumeCount === 1 ? "volume" : "volumes" }}</small></span>
          <span class="meter"><i :style="{ width: `${(p.total / biggest) * 100}%` }"></i></span>
          <span class="split">{{ bytes(p.volumes) }} volumes<br />{{ bytes(p.layers) }} layers</span>
          <strong>{{ bytes(p.total) }}</strong>
        </li>
      </ul>
    </section>

    <section v-if="writers.length" class="block">
      <h2>Containers writing to themselves</h2>
      <p class="sub">This data is outside any volume and is lost when the container is recreated.</p>
      <div class="bays">
        <div v-for="r in writers" :key="r.id" class="bay slim"><b>{{ r.name }}</b><strong>{{ bytes(num(r, "writable_bytes")) }}</strong></div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.block {
  margin-bottom: 36px;
}
h2 {
  margin: 0 0 12px;
  font-size: 18px;
  font-weight: 700;
}
.sub {
  margin: -8px 0 14px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
.warn {
  margin: -20px 0 30px;
  font-size: 13px;
  color: var(--pulse-degraded);
}
.bays {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 280px), 1fr));
  gap: 12px;
}
.bay {
  padding: 14px 16px;
  border-radius: 12px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-solid);
}
.bay small,
.rows small,
.split {
  font-size: 12px;
  color: var(--pulse-text-muted);
}
.b-top,
.slim {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  font-size: 13.5px;
}
.b-top b,
.slim b {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.slim strong {
  white-space: nowrap;
}
.meter {
  display: block;
  height: 6px;
  overflow: hidden;
  border-radius: 3px;
  background: color-mix(in srgb, var(--pulse-text-muted) 18%, transparent);
}
.meter i {
  display: block;
  width: var(--p);
  min-width: 3px;
  height: 100%;
  border-radius: 3px;
  background: var(--c);
  transition: width 0.4s;
}
.bay .meter {
  margin: 9px 0 7px;
}
.rows {
  margin: 14px 0 0;
  padding: 0;
  list-style: none;
}
.rows li {
  display: grid;
  grid-template-columns: 12px minmax(150px, 1.1fr) 1.6fr 150px 74px;
  align-items: center;
  gap: 14px;
  padding: 9px 10px;
  border-radius: 9px;
  font-size: 13px;
}
.rows li + li {
  border-top: 1px solid var(--pulse-border);
}
.rows li.on {
  background: color-mix(in srgb, var(--c) 14%, transparent);
}
.sw {
  width: 12px;
  height: 12px;
  border-radius: 3px;
  background: var(--c);
}
.n {
  min-width: 0;
}
.n b {
  overflow-wrap: anywhere;
}
.n small {
  display: block;
}
.rows strong {
  text-align: right;
}
@media (max-width: 760px) {
  .rows li {
    grid-template-columns: 12px 1fr auto;
    gap: 8px 12px;
  }
  .rows .meter {
    grid-column: 2 / 4;
    order: 5;
  }
  .split {
    display: none;
  }
}
</style>
