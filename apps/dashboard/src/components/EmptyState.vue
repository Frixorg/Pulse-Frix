<script setup lang="ts">
import BrandMark from "@/components/BrandMark.vue";
defineProps<{ title: string; message?: string }>();
</script>

<template>
  <div class="card text-center py-12">
    <BrandMark class="empty-mark" :size="36" />
    <div class="text-sm font-medium text-text">{{ title }}</div>
    <p v-if="message" class="text-sm text-muted mt-1 max-w-md mx-auto">{{ message }}</p>
    <div class="mt-3"><slot /></div>
  </div>
</template>

<style scoped>
.empty-mark {
  margin: 0 auto 14px;
  color: var(--pulse-text-muted);
  opacity: 0.7;
}
</style>
