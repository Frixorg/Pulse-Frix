<script setup lang="ts">
const model = defineModel<boolean>({ required: true });
defineProps<{ label: string; disabled?: boolean }>();
</script>

<template>
  <button type="button" role="switch" class="sw" :class="{ on: model }" :aria-checked="model" :aria-label="label" :disabled="disabled" @click="model = !model">
    <i></i>
  </button>
</template>

<style scoped>
.sw {
  position: relative;
  width: 44px;
  height: 26px;
  flex-shrink: 0;
  padding: 0;
  border: 0;
  border-radius: 999px;
  background: color-mix(in srgb, var(--pulse-text-muted) 38%, transparent);
  cursor: pointer;
  transition: background 0.18s;
}
.sw i {
  position: absolute;
  top: 3px;
  left: 3px;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.35);
  transition: transform 0.18s;
}
.sw.on {
  background: var(--pulse-accent);
}
.sw.on i {
  transform: translateX(18px);
}
:root:not(.light) .sw.on i {
  background: var(--pulse-accent-ink);
}
.sw:disabled {
  opacity: 0.5;
  cursor: default;
}
</style>
