<script setup lang="ts">
import { ref } from "vue";
import BrandMark from "@/components/BrandMark.vue";

// The logo on its horizon. A signal comes in along the line, becomes the next
// wave in the mark and leaves on the other side. BrandMark says when.
defineProps<{ size?: number }>();

const incoming = ref<HTMLElement | null>(null);
const outgoing = ref<HTMLElement | null>(null);
const run = (el: HTMLElement | null, duration: number, easing: string) =>
  el?.animate({ transform: ["translateX(-101%)", "translateX(230%)"] }, { duration, easing });
</script>

<template>
  <div class="horizon" aria-hidden="true">
    <span class="line in"><i ref="incoming"></i></span>
    <BrandMark
      :size="size ?? 260"
      motion="beat"
      @arrive="run(incoming, 1500, 'cubic-bezier(0.5, 0, 0.9, 0.7)')"
      @leave="run(outgoing, 2200, 'cubic-bezier(0.1, 0.4, 0.4, 1)')"
    />
    <span class="line out"><i ref="outgoing"></i></span>
  </div>
</template>

<style scoped>
.horizon {
  /* Never so tall that it pushes the headline off a short screen. */
  --h: min(v-bind("`${size ?? 260}px`"), 56vw, 30svh);
  display: flex;
  align-items: flex-start;
  justify-content: center;
  width: 100%;
  overflow: hidden;
}
.horizon :deep(svg) {
  width: var(--h);
  height: auto;
}
/* The still water sits a little under the middle of the mark. */
.line {
  position: relative;
  flex: 1;
  height: 2px;
  margin-top: calc(var(--h) * 0.565);
  overflow: hidden;
  background: linear-gradient(90deg, transparent, color-mix(in srgb, var(--pulse-accent) 45%, transparent));
  animation: grow 1.6s cubic-bezier(0.22, 1, 0.36, 1);
}
.in {
  transform-origin: right;
}
.out {
  transform-origin: left;
  background: linear-gradient(270deg, transparent, color-mix(in srgb, var(--pulse-accent) 45%, transparent));
}
i {
  position: absolute;
  inset: 0 auto 0 0;
  width: 45%;
  background: linear-gradient(90deg, transparent, var(--pulse-accent));
  border-radius: 2px;
  transform: translateX(-101%);
}
@keyframes grow {
  from { transform: scaleX(0); }
}
@media (prefers-reduced-motion: reduce) {
  .line { animation: none; }
}
</style>
