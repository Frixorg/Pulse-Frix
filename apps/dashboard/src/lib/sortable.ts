import { computed, nextTick, onBeforeUnmount, ref, type Ref } from "vue";

// Drag to reorder a grid. The lifted item follows the pointer; the others
// glide out of its way from wherever they are at that moment, so a quick drag
// across the grid never jumps.

const GLIDE = "cubic-bezier(0.22, 1, 0.36, 1)";
const still = () => matchMedia("(prefers-reduced-motion: reduce)").matches || document.documentElement.classList.contains("reduce-motion");

export function useSortable(keys: Ref<string[]>, grid: Ref<HTMLElement | null>, save: (keys: string[]) => void) {
  const draft = ref<string[] | null>(null);
  const held = ref("");
  const order = computed(() => draft.value ?? keys.value);

  const cells = () => [...(grid.value?.querySelectorAll<HTMLElement>("[data-sort]") ?? [])];
  const cell = (key: string) => cells().find((el) => el.dataset.sort === key);
  const running = new Map<HTMLElement, Animation>();

  let grab = { x: 0, y: 0 }; // pointer, from the item's top left corner
  let at = { x: 0, y: 0 }; // pointer, on screen
  let frame = 0;
  let ended = 0;

  // Where an item is laid out, without whatever moves it at the moment. The
  // grid must be positioned, so offsets are measured from it.
  function home(el: HTMLElement) {
    const g = grid.value!.getBoundingClientRect();
    const p = grid.value!;
    return { left: g.left + p.clientLeft + el.offsetLeft, top: g.top + p.clientTop + el.offsetTop };
  }
  function glide(el: HTMLElement, dx: number, dy: number, ms: number) {
    running.get(el)?.cancel();
    running.delete(el);
    if (still() || (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5)) return;
    const a = el.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: "none" }], { duration: ms, easing: GLIDE });
    running.set(el, a);
    a.onfinish = () => running.delete(el);
  }
  async function arrange(next: string[]) {
    const before = new Map(cells().map((el) => [el.dataset.sort, el.getBoundingClientRect()]));
    draft.value = next;
    await nextTick();
    for (const el of cells()) {
      const was = before.get(el.dataset.sort);
      if (!was || el.dataset.sort === held.value) continue;
      const to = home(el);
      glide(el, was.left - to.left, was.top - to.top, 420);
    }
    follow();
  }
  function follow() {
    const el = cell(held.value);
    if (!el) return;
    const h = home(el);
    el.style.translate = `${at.x - grab.x - h.left}px ${at.y - grab.y - h.top}px`;
  }
  // The item goes where its middle is.
  function settle() {
    const el = cell(held.value);
    if (!el) return;
    const x = at.x - grab.x + el.offsetWidth / 2;
    const y = at.y - grab.y + el.offsetHeight / 2;
    const over = cells().find((c) => {
      const h = home(c);
      return x > h.left && x < h.left + c.offsetWidth && y > h.top && y < h.top + c.offsetHeight;
    });
    const to = over?.dataset.sort;
    if (!to || to === held.value) return;
    const next = [...order.value];
    const target = next.indexOf(to);
    next.splice(next.indexOf(held.value), 1);
    next.splice(target, 0, held.value);
    void arrange(next);
  }
  // Near the top or bottom of what scrolls, it scrolls along.
  let pane: Element | null = null;
  function scroller(): Element {
    for (let p = grid.value?.parentElement; p; p = p.parentElement) {
      if (/auto|scroll/.test(getComputedStyle(p).overflowY) && p.scrollHeight > p.clientHeight) return p;
    }
    return document.documentElement;
  }
  function tick() {
    frame = requestAnimationFrame(tick);
    const edge = 90;
    const top = Math.max(0, pane!.getBoundingClientRect().top);
    const push = at.y < top + edge ? at.y - top - edge : at.y > innerHeight - edge ? at.y - innerHeight + edge : 0;
    if (!push) return;
    const was = pane!.scrollTop;
    pane!.scrollTop = was + push / 6;
    if (pane!.scrollTop !== was) {
      follow();
      settle();
    }
  }

  function lift(key: string, e: PointerEvent, from: { x: number; y: number }) {
    const el = cell(key);
    if (!el) return;
    const r = el.getBoundingClientRect();
    grab = { x: from.x - r.left, y: from.y - r.top };
    at = { x: e.clientX, y: e.clientY };
    draft.value = [...keys.value];
    held.value = key;
    pane = scroller();
    frame = requestAnimationFrame(tick);
    follow();
  }
  function drop(keep: boolean) {
    cancelAnimationFrame(frame);
    const el = cell(held.value);
    const next = order.value;
    held.value = "";
    ended = Date.now();
    if (el) {
      const was = el.getBoundingClientRect();
      el.style.translate = "";
      const h = home(el);
      glide(el, was.left - h.left, was.top - h.top, 380);
    }
    const moved = next.join("\n") !== keys.value.join("\n");
    if (!moved) draft.value = null;
    else if (keep) {
      save(next);
      draft.value = null;
    } else void arrange([...keys.value]).then(() => (draft.value = null));
  }

  let forget: (() => void) | undefined;
  /** For pointerdown on an item, or on its handle (`now`: no need to move first). */
  function press(key: string, e: PointerEvent, now = false) {
    if (e.button !== 0 || held.value || (!now && e.pointerType !== "mouse")) return;
    const from = { x: e.clientX, y: e.clientY };
    if (now) e.preventDefault();
    const move = (m: PointerEvent) => {
      if (m.pointerId !== e.pointerId) return;
      if (!held.value) {
        if (Math.hypot(m.clientX - from.x, m.clientY - from.y) < (now ? 2 : 7)) return;
        lift(key, m, from);
      }
      at = { x: m.clientX, y: m.clientY };
      follow();
      settle();
    };
    const up = (u: PointerEvent) => u.pointerId === e.pointerId && end(true);
    const esc = (k: KeyboardEvent) => k.key === "Escape" && end(false);
    const end = (keep: boolean) => {
      forget?.();
      if (held.value) drop(keep);
    };
    const lost = () => end(false);
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
    window.addEventListener("pointercancel", lost);
    window.addEventListener("keydown", esc);
    forget = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      window.removeEventListener("pointercancel", lost);
      window.removeEventListener("keydown", esc);
    };
  }
  /** Arrow keys on a handle move the item one place. */
  async function nudge(key: string, by: number) {
    const next = [...keys.value];
    const i = next.indexOf(key);
    const to = i + by;
    if (to < 0 || to >= next.length) return;
    next.splice(i, 1);
    next.splice(to, 0, key);
    await arrange(next);
    save(next);
    draft.value = null;
  }
  onBeforeUnmount(() => {
    forget?.();
    cancelAnimationFrame(frame);
  });
  /** A click that ends a drag is not a click. */
  const wasDrag = () => Date.now() - ended < 250;
  return { order, held, press, nudge, wasDrag };
}
