<script setup lang="ts">
import { tintOf } from "@/lib/tint";

// A language runtime drawn as a chip.
defineProps<{ name: string; count: number }>();
</script>

<template>
  <div class="chip" :style="{ '--c': tintOf(name) }">
    <div class="die">
      <b>{{ name }}</b>
      <span>{{ count }} {{ count === 1 ? "process" : "processes" }}</span>
    </div>
  </div>
</template>

<style scoped>
.chip {
  --pin: color-mix(in srgb, var(--c) 45%, var(--pulse-solid));
  padding: 9px;
  /* Pins on all four sides. */
  background:
    repeating-linear-gradient(90deg, transparent 0 7px, var(--pin) 7px 11px, transparent 11px 18px) center top / calc(100% - 44px) 9px no-repeat,
    repeating-linear-gradient(90deg, transparent 0 7px, var(--pin) 7px 11px, transparent 11px 18px) center bottom / calc(100% - 44px) 9px no-repeat,
    repeating-linear-gradient(0deg, transparent 0 7px, var(--pin) 7px 11px, transparent 11px 18px) left center / 9px calc(100% - 44px) no-repeat,
    repeating-linear-gradient(0deg, transparent 0 7px, var(--pin) 7px 11px, transparent 11px 18px) right center / 9px calc(100% - 44px) no-repeat;
}
.die {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  min-height: 112px;
  padding: 14px 16px;
  border-radius: 9px;
  border: 1.5px solid var(--pin);
  background: color-mix(in srgb, var(--c) 9%, var(--pulse-solid));
}
.die::before {
  content: "";
  position: absolute;
  top: 12px;
  left: 14px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  border: 1.5px solid var(--c);
}
b {
  font-family: var(--pulse-font-display);
  font-size: 17px;
}
span {
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
</style>
