<script setup lang="ts">
import BrandMark from "@/components/BrandMark.vue";

// The logo on its horizon. A signal comes in along the line, travels through
// the mark (its own "beat") and leaves on the other side. The timing follows
// BrandMark: 1.8 s to draw, then a 6 s cycle whose last third is the beat.
defineProps<{ size?: number }>();
</script>

<template>
  <div class="horizon" aria-hidden="true">
    <span class="line in"><i></i></span>
    <BrandMark :size="size ?? 260" motion="beat" />
    <span class="line out"><i></i></span>
  </div>
</template>

<style scoped>
.horizon {
  --h: v-bind("`${size ?? 260}px`");
  display: flex;
  align-items: flex-start;
  justify-content: center;
  width: 100%;
  overflow: hidden;
}
.horizon :deep(svg) {
  width: min(var(--h), 56vw);
  height: auto;
}
/* The still water sits a little under the middle of the mark. */
.line {
  position: relative;
  flex: 1;
  height: 2px;
  margin-top: calc(min(var(--h), 56vw) * 0.565);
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
.in i {
  animation: arrive 6s 1.8s infinite;
}
.out i {
  animation: leave 6s 1.8s infinite;
}
@keyframes grow {
  from { transform: scaleX(0); }
}
@keyframes arrive {
  0%, 38% {
    transform: translateX(-101%);
    animation-timing-function: cubic-bezier(0.5, 0, 0.9, 0.7);
  }
  78%, 100% { transform: translateX(230%); }
}
@keyframes leave {
  0% {
    transform: translateX(-60%);
    animation-timing-function: cubic-bezier(0.1, 0.4, 0.4, 1);
  }
  36%, 90% { transform: translateX(230%); animation-timing-function: step-end; }
  91% { transform: translateX(-101%); animation-timing-function: ease-in; }
  100% { transform: translateX(-60%); }
}
@media (prefers-reduced-motion: reduce) {
  .line, i { animation: none !important; }
}
</style>
