// Turns the discovered topology into a drawable, layered graph.

import type { Health, Resource, Topology } from "@/api/types";

export type NodeKind = "internet" | "reverse_proxy" | "upstream" | "container" | "database" | "network";

export interface GraphNode {
  id: string;
  label: string;
  kind: NodeKind;
  health?: Health;
  /** Second line on the node: engine, project or role. */
  sub: string;
}
export interface GraphEdge {
  from: string;
  to: string;
  source: string;
}
export interface Graph {
  nodes: GraphNode[];
  edges: GraphEdge[];
}

/** Traffic flows through the lanes in this order. */
export const LANES: { kind: NodeKind; label: string; color: string; icon: string }[] = [
  { kind: "internet", label: "Internet", color: "#38bdf8", icon: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18" },
  { kind: "reverse_proxy", label: "Sites & proxies", color: "#a3e635", icon: "M4 7h11l-3-3M20 17H9l3 3" },
  { kind: "upstream", label: "Upstreams", color: "#a78bfa", icon: "M12 4v16M6 10l6-6 6 6" },
  { kind: "container", label: "Containers", color: "#22d3ee", icon: "M3 7h18v10H3zM7 7v10M11 7v10M15 7v10" },
  { kind: "database", label: "Databases", color: "#fbbf24", icon: "M5 6c0-4 14-4 14 0v12c0 4-14 4-14 0zM5 6c0 4 14 4 14 0M5 12c0 4 14 4 14 0" },
  { kind: "network", label: "Networks", color: "#94a3b8", icon: "M9 3h6v5H9zM3 16h6v5H3zM15 16h6v5h-6zM12 8v4M6 16v-4h12v4" },
];
export const laneOf = (k: NodeKind) => LANES.find((l) => l.kind === k)!;

const KINDS = new Set<string>(LANES.map((l) => l.kind));
const LOOPBACK = /^(127\.\d+\.\d+\.\d+|localhost|\[?::1\]?|0\.0\.0\.0|host\.docker\.internal)$/i;

/**
 * Two views of one thing are drawn as one node, using only facts discovery
 * reported: a proxy upstream on a local port that a container publishes IS that
 * container, and so is a database found listening on it. Anything that cannot
 * be matched keeps its own node.
 */
export function buildGraph(topology: Topology | null, resources: Resource[]): Graph {
  if (!topology) return { nodes: [], edges: [] };
  const present = new Set(topology.nodes.map((n) => n.id));

  const byPort = new Map<number, string>();
  const byName = new Map<string, string>();
  const info = new Map<string, Resource>();
  for (const r of resources) {
    if (r.type !== "docker_container") continue;
    const id = `container:${r.name}`;
    if (!present.has(id)) continue;
    info.set(id, r);
    byName.set(r.name.toLowerCase(), id);
    if (r.status === "running") for (const p of r.ports ?? []) if (p.host) byPort.set(p.host, id);
  }

  const alias = new Map<string, string>();
  const engines = new Map<string, string>();
  for (const n of topology.nodes) {
    if (n.type === "upstream") {
      const m = /^(?:[a-z]+:\/\/)?(.+?)(?::(\d+))?(?:\/.*)?$/i.exec(n.label);
      const target = m && (LOOPBACK.test(m[1]) ? byPort.get(Number(m[2])) : byName.get(m[1].toLowerCase()));
      if (target) alias.set(n.id, target);
    }
  }
  for (const r of resources) {
    const node = `db:${r.name}`;
    if (r.type !== "database" || !present.has(node)) continue;
    const cid = String(r.attributes?.container_id ?? "");
    const owner =
      (cid && [...info].find(([, c]) => cid.startsWith(c.id.replace("container:", "")))?.[0]) ||
      byPort.get(r.ports?.[0]?.host ?? 0);
    // A SQLite file belongs to its container but is not the container.
    if (owner && r.attributes?.engine !== "sqlite") {
      alias.set(node, owner);
      engines.set(owner, String(r.attributes?.engine ?? "database"));
    }
  }

  const nodes: GraphNode[] = [];
  for (const n of topology.nodes) {
    if (alias.has(n.id) || !KINDS.has(n.type)) continue;
    const kind = n.type as NodeKind;
    const project = String(info.get(n.id)?.attributes?.compose_project ?? "");
    nodes.push({
      id: n.id,
      label: n.label,
      kind,
      health: n.health,
      sub: engines.get(n.id) ?? (project || laneOf(kind).label.toLowerCase().replace(/s( &.*)?$/, "")),
    });
  }

  const kept = new Set(nodes.map((n) => n.id));
  const seen = new Set<string>();
  const edges: GraphEdge[] = [];
  for (const e of topology.edges) {
    const from = alias.get(e.from) ?? e.from;
    const to = alias.get(e.to) ?? e.to;
    const key = `${from}>${to}`;
    if (from === to || !kept.has(from) || !kept.has(to) || seen.has(key)) continue;
    seen.add(key);
    edges.push({ from, to, source: e.source });
  }
  return { nodes, edges };
}

export const NODE_W = 176;
export const NODE_H = 46;
const GAP = 14;
const LANE_GAP = 76;
const LABEL = 26;

export interface Placed extends GraphNode {
  x: number;
  y: number;
}
export interface Layout {
  nodes: Placed[];
  lanes: { kind: NodeKind; label: string; count: number; x: number; y: number }[];
  width: number;
  height: number;
  vertical: boolean;
}

/**
 * Lays the lanes out left-to-right or top-to-bottom, wrapping long lanes, and
 * keeps whichever arrangement is largest on screen when the whole graph is
 * fitted — so "see everything" stays legible on a phone and on a wide monitor.
 */
export function layoutGraph(graph: Graph, viewW: number, viewH: number): Layout {
  const lanes = LANES.map((l) => ({ ...l, items: graph.nodes.filter((n) => n.kind === l.kind) })).filter(
    (l) => l.items.length,
  );
  if (!lanes.length) return { nodes: [], lanes: [], width: 1, height: 1, vertical: false };
  orderLanes(lanes.map((l) => l.items), graph.edges);

  const longest = Math.max(...lanes.map((l) => l.items.length));
  const measure = (vertical: boolean, per: number) => {
    const wraps = lanes.map((l) => Math.ceil(l.items.length / per));
    const span = Math.min(per, longest);
    const total = wraps.reduce((a, b) => a + b, 0);
    if (vertical) {
      return {
        w: span * (NODE_W + GAP) - GAP,
        h: total * (NODE_H + GAP) + lanes.length * LABEL + (lanes.length - 1) * (LANE_GAP / 2),
      };
    }
    return {
      w: total * (NODE_W + GAP) - GAP + (lanes.length - 1) * LANE_GAP,
      h: span * (NODE_H + GAP) - GAP + LABEL,
    };
  };

  let best = { vertical: false, per: 1, scale: -1, w: 1, h: 1 };
  for (const vertical of [false, true]) {
    for (let per = 1; per <= longest; per++) {
      const { w, h } = measure(vertical, per);
      const scale = Math.min(viewW / w, viewH / h);
      // Left-to-right reads better, so top-to-bottom has to earn its place.
      if (scale * (vertical ? 0.85 : 1) > best.scale) best = { vertical, per, scale: scale * (vertical ? 0.85 : 1), w, h };
    }
  }

  const { vertical, per } = best;
  const out: Layout = { nodes: [], lanes: [], width: best.w, height: best.h, vertical };
  let cursor = 0;
  for (const lane of lanes) {
    out.lanes.push({
      kind: lane.kind,
      label: lane.label,
      count: lane.items.length,
      x: vertical ? 0 : cursor,
      y: vertical ? cursor + 12 : 12,
    });
    const wraps = Math.ceil(lane.items.length / per);
    lane.items.forEach((n, i) => {
      const wrap = Math.floor(i / per);
      const inWrap = Math.min(per, lane.items.length - wrap * per);
      const pos = i % per;
      // Centre short lanes against the longest one.
      const full = Math.min(per, longest);
      if (vertical) {
        const pad = ((full - inWrap) * (NODE_W + GAP)) / 2;
        out.nodes.push({ ...n, x: pad + pos * (NODE_W + GAP), y: cursor + LABEL + wrap * (NODE_H + GAP) });
      } else {
        const pad = ((full - inWrap) * (NODE_H + GAP)) / 2;
        out.nodes.push({ ...n, x: cursor + wrap * (NODE_W + GAP), y: LABEL + pad + pos * (NODE_H + GAP) });
      }
    });
    cursor += vertical
      ? LABEL + wraps * (NODE_H + GAP) + LANE_GAP / 2
      : wraps * (NODE_W + GAP) - GAP + LANE_GAP;
  }
  return out;
}

/** Barycentre ordering: put each node near the ones it connects to. */
function orderLanes(lanes: GraphNode[][], edges: GraphEdge[]) {
  for (const lane of lanes) lane.sort((a, b) => a.sub.localeCompare(b.sub) || a.label.localeCompare(b.label));
  const peers = new Map<string, string[]>();
  for (const e of edges) {
    peers.set(e.from, [...(peers.get(e.from) ?? []), e.to]);
    peers.set(e.to, [...(peers.get(e.to) ?? []), e.from]);
  }
  const pos = new Map<string, number>();
  const index = (lane: GraphNode[]) => lane.forEach((n, i) => pos.set(n.id, (i + 0.5) / lane.length));
  lanes.forEach(index);
  for (let pass = 0; pass < 6; pass++) {
    for (const lane of pass % 2 ? [...lanes].reverse() : lanes) {
      const weight = new Map(
        lane.map((n) => {
          const ps = peers.get(n.id) ?? [];
          return [n.id, ps.length ? ps.reduce((s, p) => s + (pos.get(p) ?? 0.5), 0) / ps.length : (pos.get(n.id) ?? 0.5)];
        }),
      );
      lane.sort((a, b) => weight.get(a.id)! - weight.get(b.id)!);
      index(lane);
    }
  }
}
