<script setup lang="ts">
import ResourceListView from "@/components/ResourceListView.vue";
import { api } from "@/api/client";
</script>

<template>
  <ResourceListView
    title="Runtimes"
    subtitle="Runtimes detected from running processes."
    :loader="api.applications"
    :attr-keys="['process_count', 'signal']"
  />
</template>
