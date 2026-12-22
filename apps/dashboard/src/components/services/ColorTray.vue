<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { TINTS } from "@/lib/tint";

// A small paint tray: the shared colours, plus any hue from a rainbow strip.
// The container behind it recolours while you try.
const props = defineProps<{ color: string; painted: boolean; name: string }>();
const emit = defineEmits<{ (e: "try", c: string): void; (e: "pick", c: string): void; (e: "close"): void }>();

const root = ref<HTMLElement | null>(null);
const hex = (h: number) => {
  const f = (n: number) => {
    const k = (n + h / 30) % 12;
    return Math.round(255 * (0.63 - 0.27 * Math.max(-1, Math.min(k - 3, 9 - k, 1)))).toString(16).padStart(2, "0");
  };
  return `#${f(0)}${f(8)}${f(4)}`;
};
const hue = computed(() => {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(props.color.slice(i, i + 2), 16) / 255);
  const max = Math.max(r, g, b);
  const d = max - Math.min(r, g, b);
  if (!d) return 0;
  const h = max === r ? ((g - b) / d + 6) % 6 : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return Math.round(h * 60);
});
const outside = (e: Event) => root.value && !root.value.contains(e.target as Node) && emit("close");
onMounted(() => {
  root.value?.querySelector<HTMLElement>(".on, button")?.focus({ preventScroll: true });
  setTimeout(() => document.addEventListener("pointerdown", outside));
});
onBeforeUnmount(() => document.removeEventListener("pointerdown", outside));
</script>

<template>
  <div ref="root" class="tray" role="dialog" :aria-label="`Colour of ${name}`" @pointerleave="emit('try', '')" @keydown.esc.stop="emit('close')">
    <div class="dots">
      <button
        v-for="(t, i) in TINTS"
        :key="t"
        type="button"
        :class="{ on: t === color }"
        :style="{ '--t': t, '--i': i }"
        :aria-label="`Colour ${i + 1}`"
        :aria-pressed="t === color"
        @pointerenter="emit('try', t)"
        @click="emit('pick', t)"
      ></button>
    </div>
    <input
      type="range"
      min="0"
      max="359"
      :value="hue"
      aria-label="Any colour"
      @input="emit('try', hex(Number(($event.target as HTMLInputElement).value)))"
      @change="emit('pick', hex(Number(($event.target as HTMLInputElement).value)))"
    />
    <button v-if="painted" type="button" class="auto" @click="emit('pick', '')">Automatic</button>
  </div>
</template>

<style scoped>
.tray {
  position: absolute;
  top: 46px;
  right: 88px;
  z-index: 5;
  width: 196px;
  padding: 12px;
  border-radius: 16px;
  border: 1px solid var(--pulse-border);
  background: var(--pulse-solid);
  box-shadow: 0 18px 44px -12px rgb(0 0 0 / 0.5);
  transform-origin: 100% 0;
  animation: tray 0.22s cubic-bezier(0.22, 1, 0.36, 1);
}
@keyframes tray {
  from { opacity: 0; transform: scale(0.92) translateY(-6px); }
}
.dots {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 6px;
  justify-items: center;
}
.dots button {
  position: relative;
  width: 36px;
  height: 36px;
  border: 0;
  border-radius: 50%;
  background: none;
  cursor: pointer;
}
.dots button::before {
  content: "";
  position: absolute;
  inset: 6px;
  border-radius: 50%;
  background: var(--t);
  transition: inset 0.2s cubic-bezier(0.22, 1, 0.36, 1);
  animation: dot 0.32s calc(var(--i) * 18ms) cubic-bezier(0.22, 1, 0.36, 1) backwards;
}
.dots button:hover::before {
  inset: 3px;
}
.dots .on {
  box-shadow: inset 0 0 0 2px var(--t);
}
@keyframes dot {
  from { transform: scale(0.3); opacity: 0; }
}
input {
  appearance: none;
  display: block;
  width: 100%;
  height: 14px;
  margin: 12px 0 0;
  border-radius: 7px;
  background: linear-gradient(90deg, #e65c5c, #e6e65c, #5ce65c, #5ce6e6, #5c5ce6, #e65ce6, #e65c5c);
  cursor: pointer;
}
input::-webkit-slider-thumb {
  appearance: none;
  width: 20px;
  height: 20px;
  border: 3px solid #fff;
  border-radius: 50%;
  background: v-bind(color);
  box-shadow: 0 1px 5px rgb(0 0 0 / 0.45);
}
input::-moz-range-thumb {
  width: 14px;
  height: 14px;
  border: 3px solid #fff;
  border-radius: 50%;
  background: v-bind(color);
}
.auto {
  width: 100%;
  margin-top: 10px;
  padding: 7px;
  border: 0;
  border-radius: 9px;
  background: var(--pulse-surface-2);
  color: var(--pulse-text);
  font-size: 12.5px;
  cursor: pointer;
}
@media (prefers-reduced-motion: reduce) {
  .tray,
  .dots button::before {
    animation: none;
  }
}
</style>
