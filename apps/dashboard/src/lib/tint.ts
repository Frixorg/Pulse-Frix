// A steady colour per name, so a project looks the same on every page.
const TINTS = ["#f0885c", "#5b9df5", "#4cc38a", "#d9a93a", "#e0709a", "#3fb8c4", "#9a86f0", "#8b9bb0"];

export function tintOf(name: string): string {
  let h = 7;
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return TINTS[h % TINTS.length];
}
