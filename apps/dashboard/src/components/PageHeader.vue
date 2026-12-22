<script setup lang="ts">
defineProps<{ title: string; subtitle?: string }>();
</script>

<template>
  <div class="mb-4 sm:mb-5">
    <h1 class="text-base sm:text-lg font-semibold tracking-tight"><slot name="title">{{ title }}</slot></h1>
    <p v-if="subtitle" class="text-xs sm:text-sm text-muted mt-0.5">{{ subtitle }}</p>
    <div class="mt-2 sm:mt-3 empty:hidden"><slot name="actions" /></div>
  </div>
</template>
