// Container groups: automatic by project, adjustable by hand, and remembered
// with the account.

import { computed, type Ref } from "vue";
import type { Resource } from "@/api/types";
import { adopt, pref } from "@/lib/prefs";

export const UNGROUPED = "__ungrouped__";
const KEY = "stack-groups";

export interface Group {
  key: string;
  name: string;
  items: Resource[];
}
interface Saved {
  assign?: Record<string, string>; // container name -> group
  rename?: Record<string, string>;
  extra?: string[];
  order?: string[];
  color?: Record<string, string>;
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
  adopt(KEY, "pulse-cat-containers");
  const saved = pref<Saved>(() => KEY, {}, (v) => !!v && typeof v === "object" && !Array.isArray(v));
  const change = (part: Saved) => (saved.value = { ...saved.value, ...part });

  // Older versions stored the container's id, which changes on every deploy.
  const keyOf = (r: Resource) => saved.value.assign?.[r.name] ?? saved.value.assign?.[r.id] ?? autoGroup(r);
  const nameOf = (key: string) => saved.value.rename?.[key] || (key === UNGROUPED ? "Ungrouped" : key);

  const groups = computed<Group[]>(() => {
    const map = new Map<string, Resource[]>((saved.value.extra ?? []).map((k) => [k, []]));
    for (const r of rows.value) map.set(keyOf(r), [...(map.get(keyOf(r)) ?? []), r]);
    const rank = (g: Group) => (g.key === UNGROUPED ? 2 : g.items.length ? 0 : 1);
    const order = new Map((saved.value.order ?? []).map((k, i) => [k, i]));
    const place = (g: Group) => order.get(g.key) ?? Infinity;
    return [...map]
      .map(([key, items]) => ({ key, name: nameOf(key), items: items.sort((a, b) => a.name.localeCompare(b.name)) }))
      .sort((a, b) => (place(a) === place(b) ? rank(a) - rank(b) || a.name.localeCompare(b.name) : place(a) - place(b)));
  });

  function add(name: string) {
    const key = `custom:${name.toLowerCase()}`;
    const extra = saved.value.extra ?? [];
    change({ extra: extra.includes(key) ? extra : [...extra, key], rename: { ...saved.value.rename, [key]: name } });
  }
  function setName(key: string, name: string) {
    if (name.trim()) change({ rename: { ...saved.value.rename, [key]: name.trim() } });
  }
  function move(r: Resource, key: string) {
    const assign = { ...saved.value.assign, [r.name]: key };
    delete assign[r.id];
    change({ assign });
  }
  function remove(key: string) {
    const assign = { ...saved.value.assign };
    for (const r of rows.value) if (keyOf(r) === key) assign[r.name] = UNGROUPED;
    const without = (m?: Record<string, string>) => Object.fromEntries(Object.entries(m ?? {}).filter(([k]) => k !== key));
    change({
      assign,
      extra: (saved.value.extra ?? []).filter((k) => k !== key),
      order: (saved.value.order ?? []).filter((k) => k !== key),
      rename: without(saved.value.rename),
      color: without(saved.value.color),
    });
  }
  /** Saves an order. Groups of other servers keep their place after these. */
  function reorder(keys: string[]) {
    change({ order: [...keys, ...(saved.value.order ?? []).filter((k) => !keys.includes(k))] });
  }
  /** Sets a group's colour; "" goes back to the automatic one. */
  function paint(key: string, color: string) {
    const next = { ...saved.value.color, [key]: color };
    if (!color) delete next[key];
    change({ color: next });
  }
  const painted = (key: string) => !!saved.value.color?.[key];
  return { groups, keyOf, nameOf, add, setName, move, remove, reorder, paint, painted };
}
