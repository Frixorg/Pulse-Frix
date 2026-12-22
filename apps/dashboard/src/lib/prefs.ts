import { reactive, watch, computed, type Ref } from "vue";
import { api } from "@/api/client";

// How this person set up the dashboard: views, ranges, groups. The account
// holds the truth so every device agrees; a copy in this browser fills the
// first paint and carries changes made while offline.

const CACHE = "pulse-prefs";
const values = reactive<Record<string, unknown>>({});
const unsent = new Set<string>();
let who = "";
let known = false; // the account's own values have arrived at least once
let timer: number | undefined;
let sending = false;
let loadedAt = 0;

function readCache(user: string) {
  try {
    const c = JSON.parse(localStorage.getItem(CACHE) ?? "{}");
    if (c.who !== user) return;
    Object.assign(values, c.values);
    for (const k of c.unsent ?? []) unsent.add(k);
  } catch {
    /* start from the account */
  }
}
function writeCache() {
  if (!who) return;
  try {
    localStorage.setItem(CACHE, JSON.stringify({ who, values, unsent: [...unsent] }));
  } catch {
    /* storage blocked: the account still has it */
  }
}

async function pull() {
  const user = who;
  const got = await api.preferences();
  if (user !== who) return;
  for (const k of Object.keys(values)) if (!(k in got) && !unsent.has(k)) delete values[k];
  for (const [k, v] of Object.entries(got)) {
    // Only touch what differs, so nothing on screen redraws for no reason.
    if (!unsent.has(k) && JSON.stringify(values[k]) !== JSON.stringify(v)) values[k] = v;
  }
  known = true;
  loadedAt = Date.now();
  writeCache();
  if (unsent.size) send();
}

/** Called when someone is signed in, before the first page shows. */
export async function openPrefs(user: string) {
  if (user !== who) {
    closePrefs();
    who = user;
    readCache(user);
  }
  // A slow answer must not hold the page back; it is applied when it comes.
  await Promise.race([pull().catch(() => undefined), new Promise((r) => setTimeout(r, 1200))]);
}
export function closePrefs() {
  clearTimeout(timer);
  who = "";
  known = false;
  unsent.clear();
  for (const k of Object.keys(values)) delete values[k];
}

function send(wait = 400) {
  clearTimeout(timer);
  timer = window.setTimeout(flush, wait);
}
async function flush(leaving = false) {
  if (!who || !unsent.size || (sending && !leaving)) return;
  const user = who;
  const keys = [...unsent];
  const change = Object.fromEntries(keys.map((k) => [k, values[k] ?? null]));
  const sent = JSON.stringify(change);
  sending = true;
  try {
    await api.savePreferences(change, leaving);
    if (user !== who) return;
    for (const k of keys) if (JSON.stringify(values[k] ?? null) === JSON.stringify(change[k])) unsent.delete(k);
    writeCache();
    if (unsent.size && sent) send();
  } catch {
    if (user === who) send(30_000);
  } finally {
    sending = false;
  }
}
document.addEventListener("visibilitychange", () => {
  if (!who) return;
  if (document.visibilityState === "hidden") void flush(true);
  // Coming back to a tab: another device may have changed something.
  else if (Date.now() - loadedAt > 5000) pull().catch(() => undefined);
});

function put(key: string, v: unknown) {
  if (JSON.stringify(values[key]) === JSON.stringify(v)) return;
  if (v === undefined) delete values[key];
  else values[key] = v;
  unsent.add(key);
  writeCache();
  if (who) send();
}

/** A setting that follows the account. Values that fail `ok` are ignored. */
export function pref<T>(key: () => string, fallback: T, ok: (v: unknown) => boolean): Ref<T> {
  return computed<T>({
    get: () => {
      const v = values[key()];
      return ok(v) ? (v as T) : fallback;
    },
    set: (v) => put(key(), v),
  });
}

/** One choice out of a few that follows the account; the first is the default. */
export function choice<T extends string>(key: string, allowed: readonly T[]): Ref<T> {
  adopt(key, `pulse-${key}`, (raw) => raw);
  return pref<T>(() => key, allowed[0], (v) => allowed.includes(v as T));
}

/** Takes over a value an older version kept in this browser only, once. */
export function adopt(key: string, old: string, parse: (raw: string) => unknown = JSON.parse) {
  const take = () => {
    try {
      const raw = localStorage.getItem(old);
      if (raw === null) return;
      if (values[key] === undefined) put(key, parse(raw));
      localStorage.removeItem(old);
    } catch {
      /* unreadable: leave it */
    }
  };
  // Not before the account has answered, or this browser would overrule it.
  if (known) take();
}

/** Runs now and whenever a setting changes here or on another device. */
export function onPref(key: string, fn: (v: unknown) => void) {
  watch(() => values[key], fn);
}
export const setPref = put;
export const getPref = (key: string) => values[key];
