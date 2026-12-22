import { ref, watch, type Ref } from "vue";

/** A choice remembered in this browser. Unknown stored values are ignored. */
export function persisted<T extends string>(key: string, allowed: readonly T[]): Ref<T> {
  let start = allowed[0];
  try {
    const saved = localStorage.getItem(key) as T | null;
    if (saved && allowed.includes(saved)) start = saved;
  } catch {
    /* storage blocked: use the default */
  }
  const value = ref(start) as Ref<T>;
  watch(value, (v) => {
    try {
      localStorage.setItem(key, v);
    } catch {
      /* lasts until reload */
    }
  });
  return value;
}
