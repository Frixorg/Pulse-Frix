<script setup lang="ts">
defineProps<{ title: string }>();
</script>

<template>
  <div class="ph">
    <h1><slot name="title">{{ title }}</slot></h1>
    <slot name="actions" />
  </div>
</template>

<style scoped>
.ph {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  min-height: 44px;
  margin-bottom: 20px;
}
h1 {
  min-width: 0;
  max-width: 100%;
  margin: 0;
  font-size: 34px;
  font-weight: 700;
  line-height: 1.1;
  letter-spacing: -0.04em;
}
@media (max-width: 640px) {
  .ph {
    margin-bottom: 14px;
  }
  h1 {
    font-size: 30px;
  }
}
</style>
