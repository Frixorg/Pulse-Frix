<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useAuthStore } from "@/stores/auth";

// The photo from whichever account they signed in with, or their initial.
withDefaults(defineProps<{ size?: number }>(), { size: 34 });

const auth = useAuthStore();
const src = computed(() => auth.session?.avatar_url ?? "");
const failed = ref(false);
watch(src, () => (failed.value = false));
const initial = computed(() => ([...(auth.session?.name || auth.session?.email || "P")][0] ?? "P").toUpperCase());
</script>

<template>
  <span class="avatar" :style="{ width: `${size}px`, height: `${size}px`, fontSize: `${size * 0.44}px` }">
    <img v-if="src && !failed" :src="src" alt="" @error="failed = true" />
    <template v-else>{{ initial }}</template>
  </span>
</template>

<style scoped>
.avatar {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  overflow: hidden;
  border-radius: 30%;
  background: color-mix(in srgb, var(--pulse-accent) 16%, transparent);
  color: var(--pulse-accent);
  font-family: var(--pulse-font-display);
  font-weight: 700;
}
img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
</style>
