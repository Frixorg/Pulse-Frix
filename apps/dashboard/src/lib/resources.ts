// Reading discovered resources without inventing anything: a value the agent
// did not report stays undefined, and the UI leaves it out.

import type { Resource } from "@/api/types";

export function num(r: Resource, key: string): number | undefined {
  const v = r.attributes?.[key];
  return typeof v === "number" && Number.isFinite(v) ? v : undefined;
}
export function str(r: Resource, key: string): string {
  const v = r.attributes?.[key];
  return v === undefined || v === null ? "" : String(v);
}
export const flag = (r: Resource, key: string) => r.attributes?.[key] === true;

/** Adds up what is known; undefined when nothing was reported at all. */
export function total(rows: Resource[], key: string): number | undefined {
  const known = rows.map((r) => num(r, key)).filter((v): v is number => v !== undefined);
  return known.length ? known.reduce((a, b) => a + b, 0) : undefined;
}

export const isRunning = (r: Resource) => r.status === "running";
/** Stopped, unhealthy or degraded: the ones worth looking at first. */
export const needsAttention = (r: Resource) => r.health === "DOWN" || r.health === "DEGRADED";

/** "Up 3 hours (healthy)" -> "3 hours"; "" unless the container is up. */
export function upFor(status: string): string {
  const m = /^Up (.+?)(?: \(.*\))?$/.exec(status);
  return m ? m[1].replace(/^About an? /, "1 ").replace(/^Less than a second$/, "a moment") : "";
}

/** Image without registry or digest, plus its tag. */
export function image(ref: string): { name: string; tag: string } {
  const clean = ref.replace(/@sha256:[0-9a-f]+$/i, "");
  const last = clean.slice(clean.lastIndexOf("/") + 1);
  const colon = last.indexOf(":");
  if (/^sha256$/.test(last.split(":")[0]) || /^[0-9a-f]{12,}$/.test(last)) return { name: last.slice(-12), tag: "" };
  return colon > 0 ? { name: last.slice(0, colon), tag: last.slice(colon + 1) } : { name: last, tag: "" };
}

export interface PortLabel {
  text: string;
  published: boolean;
}
/** Docker reports one entry per address family; show each mapping once. */
export function ports(r: Resource): PortLabel[] {
  const seen = new Map<string, PortLabel>();
  for (const p of r.ports ?? []) {
    const proto = p.protocol && p.protocol !== "tcp" ? `/${p.protocol}` : "";
    const text = p.host
      ? p.container && p.container !== p.host
        ? `${p.host} → ${p.container}${proto}`
        : `${p.host}${proto}`
      : p.container
        ? `${p.container}${proto}`
        : "";
    if (text) seen.set(text, { text, published: !!p.host });
  }
  return [...seen.values()].sort((a, b) => Number(b.published) - Number(a.published));
}

export const pct = (n?: number) => (n === undefined ? "–" : `${n < 10 ? n.toFixed(1) : Math.round(n)}%`);
export const healthTone = (h?: string) =>
  ({ HEALTHY: "var(--pulse-healthy)", DEGRADED: "var(--pulse-degraded)", DOWN: "var(--pulse-down)" })[h ?? ""] ??
  "var(--pulse-unknown)";
