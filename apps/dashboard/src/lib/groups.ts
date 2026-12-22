// Container groups: automatic by project, adjustable by hand, and remembered
// in this browser.

import { computed, ref, watch, type Ref } from "vue";
import type { Resource } from "@/api/types";

export const UNGROUPED = "__ungrouped__";
const KEY = "pulse-cat-containers";

export interface Group {
  key: string;
  name: string;
  items: Resource[];
}

// Prefer the Compose project; otherwise drop the replica number and the role
// from the name (book-frix-web-1 -> book-frix).
function autoGroup(r: Resource): string {
  const project = String(r.attributes?.compose_project ?? "").trim();
  if (project) return project;
  const base = r.name.replace(/[-_]\d+$/, "");
  const cut = Math.max(base.lastIndexOf("-"), 0) || Math.max(base.lastIndexOf("_"), 0);
  return cut ? base.slice(0, cut) : UNGROUPED;
}

export function useGroups(rows: Ref<Resource[]>) {
  let saved: Record<string, unknown> = {};
  try {
    saved = JSON.parse(localStorage.getItem(KEY) || "{}") ?? {};
  } catch {
    /* malformed: start from the automatic groups */
  }
  const assign = ref((saved.assign ?? {}) as Record<string, string>);
  const rename = ref((saved.rename ?? {}) as Record<string, string>);
  const extra = ref<string[]>(Array.isArray(saved.extra) ? saved.extra : []);
  watch([assign, rename, extra], () => {
    try {
      localStorage.setItem(KEY, JSON.stringify({ assign: assign.value, rename: rename.value, extra: extra.value }));
    } catch {
      /* storage blocked: the change lasts until reload */
    }
  });

  const keyOf = (r: Resource) => assign.value[r.id] ?? autoGroup(r);
  const nameOf = (key: string) => rename.value[key] || (key === UNGROUPED ? "Ungrouped" : key);

  const groups = computed<Group[]>(() => {
    const map = new Map<string, Resource[]>(extra.value.map((k) => [k, []]));
    for (const r of rows.value) map.set(keyOf(r), [...(map.get(keyOf(r)) ?? []), r]);
    const rank = (g: Group) => (g.key === UNGROUPED ? 2 : g.items.length ? 0 : 1);
    return [...map]
      .map(([key, items]) => ({ key, name: nameOf(key), items: items.sort((a, b) => a.name.localeCompare(b.name)) }))
      .sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name));
  });

  function add(name: string) {
    const key = `custom:${name.toLowerCase()}`;
    if (!extra.value.includes(key)) extra.value = [...extra.value, key];
    rename.value = { ...rename.value, [key]: name };
  }
  function setName(key: string, name: string) {
    if (name.trim()) rename.value = { ...rename.value, [key]: name.trim() };
  }
  function move(r: Resource, key: string) {
    assign.value = { ...assign.value, [r.id]: key };
  }
  function remove(key: string) {
    const next = { ...assign.value };
    for (const r of rows.value) if (keyOf(r) === key) next[r.id] = UNGROUPED;
    assign.value = next;
    extra.value = extra.value.filter((k) => k !== key);
    const names = { ...rename.value };
    delete names[key];
    rename.value = names;
  }
  return { groups, keyOf, nameOf, add, setName, move, remove };
}
