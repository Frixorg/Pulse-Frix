<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from "vue";

// The one dropdown used everywhere. The menu is drawn over the page, so a
// panel or dialog that clips its content cannot cut it off.
type Opt = { value: string; label: string };
const props = defineProps<{
  modelValue: string;
  options: readonly (Opt | string)[];
  placeholder?: string;
  minWidth?: string;
  /** What is being chosen, for screen readers. */
  label?: string;
  disabled?: boolean;
}>();
const emit = defineEmits<{ (e: "update:modelValue", v: string): void }>();

const open = ref(false);
const root = ref<HTMLElement | null>(null);
const menu = ref<HTMLElement | null>(null);
const active = ref(0);
const id = useId();

const norm = computed<Opt[]>(() => props.options.map((o) => (typeof o === "string" ? { value: o, label: o } : o)));
const current = computed(() => norm.value.find((o) => o.value === props.modelValue));

const place = ref<Record<string, string>>({});
const up = ref(false);
function position() {
  const r = root.value!.getBoundingClientRect();
  const below = innerHeight - r.bottom - 14;
  const need = Math.min(320, norm.value.length * 38 + 14);
  up.value = below < need && r.top > below;
  place.value = {
    left: `${Math.max(8, Math.min(r.left, innerWidth - r.width - 8))}px`,
    minWidth: `${r.width}px`,
    maxHeight: `${Math.min(320, up.value ? r.top - 14 : below)}px`,
    ...(up.value ? { bottom: `${innerHeight - r.top + 6}px` } : { top: `${r.bottom + 6}px` }),
  };
}
async function show() {
  if (props.disabled) return;
  active.value = Math.max(0, norm.value.findIndex((o) => o.value === props.modelValue));
  position();
  open.value = true;
  await reveal();
}
async function reveal() {
  await nextTick();
  menu.value?.children[active.value]?.scrollIntoView({ block: "nearest" });
}
function pick(v: string) {
  open.value = false;
  if (v !== props.modelValue) emit("update:modelValue", v);
}

let typed = "";
let typedAt = 0;
function onKey(e: KeyboardEvent) {
  const n = norm.value.length;
  if (!open.value) {
    if (["ArrowDown", "ArrowUp", "Enter", " "].includes(e.key)) {
      e.preventDefault();
      void show();
    }
    return;
  }
  const to = { ArrowDown: active.value + 1, ArrowUp: active.value - 1, Home: 0, End: n - 1 }[e.key];
  if (to !== undefined) {
    e.preventDefault();
    active.value = Math.max(0, Math.min(n - 1, to));
    void reveal();
  } else if (e.key === "Enter" || e.key === " ") {
    e.preventDefault();
    if (norm.value[active.value]) pick(norm.value[active.value].value);
  } else if (e.key === "Escape") {
    e.preventDefault();
    e.stopPropagation();
    open.value = false;
  } else if (e.key === "Tab") {
    open.value = false;
  } else if (e.key.length === 1) {
    typed = Date.now() - typedAt > 700 ? e.key : typed + e.key;
    typedAt = Date.now();
    const hit = norm.value.findIndex((o) => o.label.toLowerCase().startsWith(typed.toLowerCase()));
    if (hit >= 0) active.value = hit;
    void reveal();
  }
}
function outside(e: Event) {
  const t = e.target as Node;
  if (!root.value?.contains(t) && !menu.value?.contains(t)) open.value = false;
}
// Only a scroll that moves the button. Something else scrolling, like live logs, leaves the menu open.
const scrolled = (e: Event) => (e.target as Node).contains(root.value) && (open.value = false);
const shut = () => (open.value = false);
function listen(on: boolean) {
  const f = on ? "addEventListener" : "removeEventListener";
  document[f]("pointerdown", outside);
  window[f]("scroll", scrolled, true);
  window[f]("resize", shut);
}
watch(open, listen);
onBeforeUnmount(() => listen(false));
</script>

<template>
  <div ref="root" class="cs" :style="{ minWidth: minWidth || '180px' }">
    <button
      class="cs-btn"
      :class="{ open }"
      type="button"
      role="combobox"
      aria-haspopup="listbox"
      :aria-label="label ? `${label}: ${current?.label ?? 'nothing chosen'}` : undefined"
      :aria-expanded="open"
      :aria-controls="open ? id : undefined"
      :aria-activedescendant="open ? `${id}-${active}` : undefined"
      :disabled="disabled"
      @click="open ? (open = false) : show()"
      @keydown="onKey"
    >
      <span class="cs-label" :class="{ empty: !current }">{{ current?.label ?? placeholder ?? "Select…" }}</span>
      <svg class="cs-caret" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="m6 9 6 6 6-6" />
      </svg>
    </button>
    <Teleport to="body">
      <Transition name="cs">
        <div v-if="open" :id="id" ref="menu" class="cs-menu" :class="{ up }" :style="place" role="listbox" :aria-label="label">
          <div
            v-for="(o, i) in norm"
            :id="`${id}-${i}`"
            :key="o.value"
            class="cs-item"
            :class="{ sel: o.value === modelValue, at: i === active }"
            role="option"
            :aria-selected="o.value === modelValue"
            @pointermove="active = i"
            @click="pick(o.value)"
          >
            <span class="cs-item-label">{{ o.label }}</span>
            <svg v-if="o.value === modelValue" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M20 6 9 17l-5-5" />
            </svg>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<style scoped>
.cs {
  position: relative;
}
.cs-btn {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  box-sizing: border-box;
  padding: 7px 12px;
  border-radius: 10px;
  background: var(--pulse-solid-2);
  border: 1px solid var(--pulse-border);
  color: var(--pulse-text);
  font-family: var(--pulse-font-mono);
  font-size: 13px;
  cursor: pointer;
  transition: border-color 0.15s;
}
.cs-btn:hover,
.cs-btn.open {
  border-color: color-mix(in srgb, var(--pulse-accent) 55%, transparent);
}
.cs-label {
  flex: 1;
  text-align: left;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.cs-caret {
  color: var(--pulse-text-muted);
  transition: transform 0.18s;
  flex-shrink: 0;
}
.cs-btn.open .cs-caret {
  transform: rotate(180deg);
}
.cs-menu {
  position: fixed;
  z-index: 200;
  max-width: calc(100vw - 16px);
  box-sizing: border-box;
  transform-origin: 50% 0;
  padding: 6px;
  border-radius: 12px;
  background: var(--pulse-solid);
  border: 1px solid var(--pulse-border);
  box-shadow: var(--pulse-shadow);
  overflow-y: auto;
}
.cs-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 10px;
  border-radius: 9px;
  color: var(--pulse-text);
  font-family: var(--pulse-font-mono);
  font-size: 13px;
  cursor: pointer;
  text-align: left;
  transition: background 0.12s;
}
.cs-item.at {
  background: var(--pulse-surface-2);
}
.cs-item.sel {
  color: var(--pulse-accent);
}
.cs-item-label {
  flex: 1;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.cs-label.empty {
  color: var(--pulse-text-muted);
}
.cs-btn:disabled {
  opacity: 0.5;
  cursor: default;
}
.cs-menu.up {
  transform-origin: 50% 100%;
}
.cs-enter-active {
  transition: opacity 0.16s ease-out, transform 0.2s cubic-bezier(0.22, 1, 0.36, 1);
}
.cs-leave-active {
  transition: opacity 0.1s;
}
.cs-enter-from {
  opacity: 0;
  transform: scale(0.97) translateY(-4px);
}
.cs-enter-from.up {
  transform: scale(0.97) translateY(4px);
}
.cs-leave-to {
  opacity: 0;
}
</style>
