<script setup lang="ts">
import ResourceListView from "@/components/ResourceListView.vue";
import { api } from "@/api/client";
</script>

<template>
  <ResourceListView
    title="Databases"
    subtitle="Databases found by ports and images."
    :loader="api.databases"
    :attr-keys="['engine', 'image', 'exposure']"
  />
</template>
