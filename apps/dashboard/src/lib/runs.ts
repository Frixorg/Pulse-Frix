import { ApiError } from "@/api/client";
import type { RunStatus } from "@/api/types";

export const STATUS_TEXT: Record<RunStatus, string> = {
  pending: "Waiting",
  running: "Running",
  success: "Done",
  failed: "Failed",
  stopped: "Stopped",
  lost: "Result unknown",
  skipped: "Not run",
};

/** The status colour, as a CSS value. */
export function statusColor(s: RunStatus): string {
  if (s === "success") return "var(--pulse-healthy)";
  if (s === "failed") return "var(--pulse-down)";
  if (s === "lost" || s === "stopped") return "var(--pulse-degraded)";
  if (s === "running") return "var(--pulse-accent)";
  return "var(--pulse-text-muted)";
}

/** 0:07, 12:40, 1:02:03 */
export function clock(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  const two = (n: number) => String(n).padStart(2, "0");
  return s >= 3600 ? `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}:${two(s % 60)}` : `${Math.floor(s / 60)}:${two(s % 60)}`;
}

export function lasted(o: { started_at?: string; finished_at?: string }, now = Date.now()): number {
  if (!o.started_at) return 0;
  return (o.finished_at ? Date.parse(o.finished_at) : now) - Date.parse(o.started_at);
}

export function errorText(e: unknown, fallback: string): string {
  if (!(e instanceof ApiError) || !e.message) return fallback;
  const m = e.message;
  return m[0].toUpperCase() + m.slice(1) + (/[.!?]$/.test(m) ? "" : ".");
}
