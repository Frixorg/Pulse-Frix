// Appearance preferences, applied to <html> and kept in this browser only.

export type ThemePref = "dark" | "light" | "system";

const THEME_KEY = "pulse-theme";
const MOTION_KEY = "pulse-reduce-motion";
const systemLight = window.matchMedia("(prefers-color-scheme: light)");

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}
function write(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* storage blocked: the choice lasts until the tab closes */
  }
}

export function themePref(): ThemePref {
  const v = read(THEME_KEY);
  return v === "light" || v === "system" ? v : "dark";
}

function applyTheme(pref: ThemePref) {
  const light = pref === "light" || (pref === "system" && systemLight.matches);
  const root = document.documentElement;
  root.classList.toggle("light", light);
  root.classList.toggle("dark", !light);
  // The phone's status and navigation bars follow the theme too.
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", light ? "#eef1f6" : "#06070a");
  // Canvas-based views (ECharts, the terminal) re-read their palette on this.
  window.dispatchEvent(new Event("pulse-theme"));
}

export function setThemePref(pref: ThemePref) {
  write(THEME_KEY, pref);
  applyTheme(pref);
}

export function reduceMotion(): boolean {
  return read(MOTION_KEY) === "1";
}
export function setReduceMotion(on: boolean) {
  write(MOTION_KEY, on ? "1" : "0");
  document.documentElement.classList.toggle("reduce-motion", on);
}

/** Called once before mount so there is no flash of the wrong theme. */
export function initAppearance() {
  applyTheme(themePref());
  document.documentElement.classList.toggle("reduce-motion", reduceMotion());
  systemLight.addEventListener("change", () => {
    if (themePref() === "system") applyTheme("system");
  });
}
