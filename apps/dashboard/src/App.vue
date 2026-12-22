<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import BrandMark from "@/components/BrandMark.vue";

// The first navigation waits for the session check and the page's code, which
// is a blank screen on a slow connection. Show the logo until it settles.
const ready = ref(false);
const router = useRouter();
onMounted(() => router.isReady().finally(() => (ready.value = true)));
</script>

<template>
  <RouterView />
  <Transition name="boot">
    <div v-if="!ready" class="boot" role="status">
      <BrandMark :size="64" motion="loading" />
      <span class="sr-only">Loading PulseFrix…</span>
    </div>
  </Transition>
</template>

<style scoped>
.boot {
  position: fixed;
  inset: 0;
  z-index: 100;
  display: grid;
  place-items: center;
  background: var(--pulse-bg);
}
/* Held back briefly so a fast load never flashes a splash screen. */
.boot > * {
  animation: boot-in 0.25s 0.2s ease-out backwards;
}
.boot-leave-active {
  transition: opacity 0.2s ease-out;
  pointer-events: none;
}
.boot-leave-to {
  opacity: 0;
}
@keyframes boot-in {
  from { opacity: 0; }
}
</style>
