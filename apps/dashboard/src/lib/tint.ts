import { getPref } from "@/lib/prefs";

// A steady colour per name, so a project looks the same on every page.
export const TINTS = ["#f0885c", "#5b9df5", "#4cc38a", "#d9a93a", "#e0709a", "#3fb8c4", "#9a86f0", "#8b9bb0"];

function autoTint(name: string): string {
  let h = 7;
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return TINTS[h % TINTS.length];
}

/** The colour picked for this project on the Stack page, or a steady one. */
export function tintOf(name: string, key = name): string {
  const picked = (getPref("stack-groups") as { color?: Record<string, unknown> } | undefined)?.color?.[key];
  return typeof picked === "string" && /^#[0-9a-f]{6}$/i.test(picked) ? picked : autoTint(name);
}
