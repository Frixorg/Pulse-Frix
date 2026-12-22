import type { MetricPoint } from "@/api/types";

export interface Stats {
  now: number;
  avg: number;
  low: number;
  peak: number;
  peakAt: number; // ms
}
export function stats(points: MetricPoint[]): Stats | null {
  if (!points.length) return null;
  let sum = 0;
  let low = points[0];
  let peak = points[0];
  for (const p of points) {
    sum += p.v;
    if (p.v < low.v) low = p;
    if (p.v > peak.v) peak = p;
  }
  return { now: points[points.length - 1].v, avg: sum / points.length, low: low.v, peak: peak.v, peakAt: peak.t * 1000 };
}

/** Averages down to at most n values, so a sparkline shows shape, not noise. */
export function thin(points: MetricPoint[], n: number): number[] {
  const size = Math.max(1, points.length / n);
  const out: number[] = [];
  for (let i = 0; i < points.length; i += size) {
    const part = points.slice(Math.floor(i), Math.max(Math.floor(i) + 1, Math.floor(i + size)));
    if (part.length) out.push(part.reduce((s, p) => s + p.v, 0) / part.length);
  }
  return out;
}

export interface Trend {
  perDay: number;
  /** Days until the value reaches 100, when it is rising at all. */
  daysLeft: number | null;
  /** Days of history behind this. */
  span: number;
}
/** A straight line through the points (least squares). */
export function trend(points: MetricPoint[]): Trend | null {
  if (points.length < 2) return null;
  const t0 = points[0].t;
  const xs = points.map((p) => (p.t - t0) / 86400);
  const mx = xs.reduce((a, b) => a + b, 0) / xs.length;
  const my = points.reduce((a, p) => a + p.v, 0) / points.length;
  let top = 0;
  let bottom = 0;
  points.forEach((p, i) => {
    top += (xs[i] - mx) * (p.v - my);
    bottom += (xs[i] - mx) ** 2;
  });
  if (!bottom) return null;
  const perDay = top / bottom;
  const now = points[points.length - 1].v;
  return { perDay, daysLeft: perDay >= 0.05 ? (100 - now) / perDay : null, span: xs[xs.length - 1] };
}
