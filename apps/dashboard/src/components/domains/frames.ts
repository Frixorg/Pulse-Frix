import { ref } from "vue";

// A proxy in front of Pulse may add its own Content-Security-Policy that
// forbids frames. The browser reports it here, and previews fall back.
export const framesBlocked = ref(false);

document.addEventListener("securitypolicyviolation", (e) => {
  if (/^(frame|child|default)-src/.test(e.effectiveDirective)) framesBlocked.value = true;
});
