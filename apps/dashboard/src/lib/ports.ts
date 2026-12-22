import type { InventoryResponse } from "@/api/types";

export type Reach = "open" | "bound" | "local" | "unknown";
export interface PortRow {
  key: string;
  port: number;
  proto: string;
  owner: string;
  where: string;
  reach: Reach;
}
const RANK: Record<Reach, number> = { open: 0, bound: 1, local: 2, unknown: 3 };

function reachOf(p: { address?: string; exposure?: string }, container: boolean): Reach {
  if (p.exposure === "public") return "open";
  if (p.exposure === "loopback") return "local";
  if (p.exposure === "bound") return "bound";
  if (!p.address) return container ? "open" : "unknown"; // Docker publishes on every address by default
  if (["0.0.0.0", "::", "*"].includes(p.address)) return "open";
  return p.address === "::1" || p.address.startsWith("127.") ? "local" : "bound";
}

/**
 * Every listening port once per owner. The same socket is reported several
 * times: per address family, by the process list and by the database detector,
 * and by docker-proxy on behalf of a container.
 */
export function listeningPorts(inv: InventoryResponse | null): PortRow[] {
  if (!inv) return [];
  const rows = [
    ...inv.items.flatMap((i) => (i.ports ?? []).map((p) => ({ p, owner: i.name, container: i.placement === "container" }))),
    ...inv.unattributed.map((p) => ({ p, owner: "", container: false })),
  ];
  const id = (p: { port: number; protocol: string }) => `${p.port}/${p.protocol}`;
  const published = new Set(rows.filter((r) => r.container).map((r) => id(r.p)));
  const seen = new Map<string, PortRow>();
  for (const { p, owner, container } of rows) {
    if (!container && published.has(id(p)) && (!owner || owner.includes("docker-proxy"))) continue;
    const key = `${id(p)}/${container ? owner : "host"}`;
    const reach = reachOf(p, container);
    const old = seen.get(key);
    if (!old) {
      seen.set(key, { key, port: p.port, proto: p.protocol, owner, where: container ? "Container" : "Host", reach });
      continue;
    }
    if (RANK[reach] < RANK[old.reach]) {
      // A row that knows its address comes from the process itself.
      if (old.reach === "unknown" && owner) old.owner = owner;
      old.reach = reach;
    }
    old.owner ||= owner;
  }
  return [...seen.values()].sort((a, b) => a.port - b.port || a.proto.localeCompare(b.proto));
}
