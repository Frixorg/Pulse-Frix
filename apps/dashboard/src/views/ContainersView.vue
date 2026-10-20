<script setup lang="ts">
import CategorizedResourceView from "@/components/CategorizedResourceView.vue";
import { api } from "@/api/client";
</script>

<template>
  <CategorizedResourceView
    title="Containers"
    subtitle="Containers, grouped by project."
    :loader="api.containers"
    :attr-keys="['image', 'state', 'cpu_percent', 'memory_bytes']"
    storage-key="containers"
  />
</template>
