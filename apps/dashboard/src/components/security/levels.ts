import type { FindingSeverity, SecurityFinding } from "@/api/types";

/** How urgent a finding is: worst first. `tone` is a status colour, `at` how
 *  close to the middle of the radar it sits, `cost` what it takes off the score. */
export const LEVELS: { id: FindingSeverity; label: string; tone: string; at: number; r: number; cost: number }[] = [
  { id: "CRITICAL", label: "Fix now", tone: "var(--pulse-down)", at: 88, r: 12, cost: 45 },
  { id: "HIGH", label: "Serious", tone: "var(--pulse-down)", at: 108, r: 10, cost: 22 },
  { id: "MEDIUM", label: "Worth fixing", tone: "var(--pulse-degraded)", at: 130, r: 8.5, cost: 9 },
  { id: "LOW", label: "Small", tone: "var(--pulse-text)", at: 151, r: 7, cost: 3 },
  { id: "INFO", label: "Good to know", tone: "var(--pulse-text-muted)", at: 170, r: 5.5, cost: 0.5 },
];
export const levelOf = (f: SecurityFinding) => LEVELS.find((l) => l.id === f.severity) ?? LEVELS[4];

/** 0 to 100. A certain, serious problem also caps it, so that many small
 *  passes cannot hide it. */
export function scoreOf(list: SecurityFinding[]): number {
  let left = 100;
  let top = 100;
  for (const f of list) {
    left -= levelOf(f).cost * (f.certain ? 1 : 0.5);
    if (f.certain && f.severity === "CRITICAL") top = Math.min(top, 35);
    if (f.certain && f.severity === "HIGH") top = Math.min(top, 65);
  }
  return Math.round(Math.max(0, Math.min(left, top)));
}

/** Names a finding together with where it was seen, so that accepting one open
 *  port does not hide the next one. Days left change daily and are left out. */
export function markOf(f: SecurityFinding): string {
  const text = (f.affected ?? []).map((a) => a.replace(/ · \d+ days?$/, "")).sort().join("|");
  let h = 5381;
  for (let i = 0; i < text.length; i++) h = ((h * 33) ^ text.charCodeAt(i)) >>> 0;
  return `${f.id}:${h.toString(36)}`;
}
