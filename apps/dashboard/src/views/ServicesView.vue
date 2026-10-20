<script setup lang="ts">
import CategorizedResourceView from "@/components/CategorizedResourceView.vue";
import { api } from "@/api/client";
</script>

<template>
  <CategorizedResourceView
    title="Services"
    subtitle="Detected services and their health."
    :loader="api.services"
    :attr-keys="['engine', 'image', 'state']"
    storage-key="services"
  />
</template>
