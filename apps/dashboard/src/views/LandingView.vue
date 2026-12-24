<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { useAuthStore } from "@/stores/auth";
import ThemeToggle from "@/components/ThemeToggle.vue";
import BrandMark from "@/components/BrandMark.vue";
import BrandHorizon from "@/components/BrandHorizon.vue";
import TrafficFlow from "@/components/network/TrafficFlow.vue";
import TileField from "@/components/landing/TileField.vue";
import FoundWave from "@/components/landing/FoundWave.vue";
import CommandBlock from "@/components/CommandBlock.vue";
import DiskBar from "@/components/storage/DiskBar.vue";

const auth = useAuthStore();
const isAuthed = computed(() => auth.isAuthenticated);

const REPO = "https://github.com/Frixorg/Pulse-Frix";
const CLONE = `git clone ${REPO}\ncd Pulse-Frix\n`;
const cloud = `${CLONE}sudo PULSE_API_URL=https://pulse.frix.me \\\n  bash installer/install.sh --mode cloud \\\n  --enrollment-token <your-key>`;
const own = `${CLONE}sudo bash installer/install.sh --mode local`;

// The commands type themselves out once they come into view.
const ways = ref<HTMLElement | null>(null);
const typing = ref(false);
let watcher: IntersectionObserver | undefined;

// Example readings for the real dashboard parts shown below.
const GB = 1024 ** 3;
const SAMPLES = [
  [1.8e6, 6.4e6],
  [4.2e5, 2.1e6],
  [7.6e6, 9.2e5],
  [2.4e6, 1.3e7],
];
const at = ref(0);
let timer: number | undefined;
onMounted(() => {
  if (!auth.checked) auth.fetchSession();
  watcher = new IntersectionObserver((e) => {
    if (!e.some((x) => x.isIntersecting)) return;
    typing.value = true;
    watcher?.disconnect();
  }, { threshold: 0.35 });
  if (ways.value) watcher.observe(ways.value);
  if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  timer = window.setInterval(() => (at.value = (at.value + 1) % SAMPLES.length), 6000);
});
onBeforeUnmount(() => {
  clearInterval(timer);
  watcher?.disconnect();
});
const parts = [
  { label: "Docker images", bytes: 38 * GB, slot: 1 },
  { label: "Docker volumes", bytes: 21 * GB, slot: 2 },
  { label: "Container layers", bytes: 4 * GB, slot: 3 },
  { label: "Everything else", bytes: 33 * GB, slot: 4 },
];
</script>

<template>
  <div class="lp">
    <TileField />
    <a class="skip" href="#main">Skip to content</a>
    <header>
      <a class="brand" href="#main"><BrandMark motion="once" />PulseFrix</a>
      <nav>
        <RouterLink class="gh" to="/docs">Docs</RouterLink>
        <a class="gh" :href="REPO">GitHub</a>
        <ThemeToggle :show-label="false" />
        <RouterLink class="btn line" :to="isAuthed ? '/app' : '/login'">
          <svg v-if="isAuthed" class="tiles" viewBox="0 0 18 18" aria-hidden="true">
            <rect x="1" y="1" width="7" height="9" rx="2" /><rect x="10" y="1" width="7" height="5" rx="2" />
            <rect x="1" y="12" width="7" height="5" rx="2" /><rect x="10" y="8" width="7" height="9" rx="2" />
          </svg>
          {{ isAuthed ? "Dashboard" : "Sign in" }}
        </RouterLink>
      </nav>
    </header>

    <main id="main" tabindex="-1">
      <section class="hero">
        <BrandHorizon :size="250" />
        <h1>Observe everything.<br />Change nothing.</h1>
        <p>PulseFrix finds everything running on your server, shows it on one screen, and tells you when something breaks.</p>
        <div class="cta">
          <RouterLink class="btn" :to="isAuthed ? '/app' : '/login'">{{ isAuthed ? "Open dashboard" : "Add your server" }}</RouterLink>
          <a class="btn line" href="#host">Host it yourself</a>
        </div>
        <a class="more" href="#found">
          Scroll to see more
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
        </a>
      </section>

      <section id="found" class="found">
        <h2>Nothing to set up. It looks around by itself.</h2>
        <FoundWave />
      </section>

      <section class="show">
        <div class="text">
          <h2>See traffic move</h2>
          <p>What comes in, what goes out, and which ports the internet can reach.</p>
        </div>
        <TrafficFlow :rate-in="SAMPLES[at][0]" :rate-out="SAMPLES[at][1]" name="Your server" />
        <small>Example data</small>
      </section>

      <section class="show">
        <div class="text">
          <h2>Know what fills the disk</h2>
          <p>Down to the project that put it there, with a warning before it runs out.</p>
        </div>
        <div class="panel"><DiskBar title="System disk" subtitle="ext4 · 160 GB" :total="160 * GB" :parts="parts" /></div>
        <small>Example data</small>
      </section>

      <section class="safe">
        <h2>It looks. It doesn't touch.</h2>
        <dl>
          <div><dt>Shows its plan first</dt><dd>The installer lists every change it wants to make and waits for your yes.</dd></div>
          <div><dt>Leaves your services alone</dt><dd>No restarts, no edited configs, no firewall changes.</dd></div>
          <div><dt>Acts only when you do</dt><dd>Deploy routines and the SSH console run when you start them, never by themselves.</dd></div>
        </dl>
      </section>

      <section id="host" ref="ways" class="ways">
        <h2>Two ways to run it</h2>
        <div>
          <article>
            <h3>On pulse.frix.me</h3>
            <p>Sign in, create a key, and run the agent on your server. It connects out to us, so you don't open a port.</p>
            <CommandBlock :key="`c${typing}`" title="Your server" :code="cloud" :typed="typing" />
            <RouterLink class="btn" :to="isAuthed ? '/app' : '/login'">{{ isAuthed ? "Open dashboard" : "Get your key" }}</RouterLink>
          </article>
          <article>
            <h3>On your own server</h3>
            <p>The dashboard and all its data stay on your machine. Free and open source under GPL-3.0.</p>
            <CommandBlock :key="`o${typing}`" title="Your server" :code="own" :typed="typing" />
            <RouterLink class="btn line" to="/docs/self-hosting">Read the guide</RouterLink>
          </article>
        </div>
      </section>
    </main>

    <footer>
      <span class="brand"><BrandMark :size="20" motion="still" />PulseFrix</span>
      <a :href="REPO">Source code</a>
      <RouterLink to="/docs">Documentation</RouterLink>
      <RouterLink to="/docs/safety-model">How it stays safe</RouterLink>
    </footer>
  </div>
</template>

<style scoped>
.lp {
  min-height: 100vh;
  overflow-x: clip;
  background: var(--pulse-bg);
  color: var(--pulse-text);
  font-family: var(--pulse-font-display);
}
header,
main,
footer {
  position: relative;
  z-index: 1;
}
header,
main > section:not(.hero),
footer {
  max-width: 1080px;
  margin: 0 auto;
  padding-inline: 24px;
}
.skip {
  position: absolute;
  left: 16px;
  top: -60px;
  z-index: 2;
  padding: 10px 16px;
  border-radius: 10px;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
}
.skip:focus {
  top: 12px;
}
main {
  outline: none;
}
header,
nav,
.brand {
  display: flex;
  align-items: center;
}
header {
  justify-content: space-between;
  height: 76px;
}
nav {
  gap: 14px;
}
.brand {
  gap: 9px;
  font-size: 18px;
  font-weight: 700;
  letter-spacing: -0.02em;
}
a {
  color: inherit;
  text-decoration: none;
}
.gh,
footer a {
  font-size: 15px;
  color: var(--pulse-text-muted);
}
.gh:hover,
footer a:hover {
  color: var(--pulse-text);
}
a:focus-visible,
button:focus-visible {
  outline: 2px solid var(--pulse-accent);
  outline-offset: 3px;
}
.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 46px;
  padding: 0 22px;
  border: 1px solid var(--pulse-accent);
  border-radius: 23px;
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
  font: inherit;
  font-size: 15.5px;
  font-weight: 700;
  white-space: nowrap;
  cursor: pointer;
  transition: background 0.2s, border-color 0.2s;
}
.btn:not(.line):hover {
  background: color-mix(in srgb, var(--pulse-accent) 86%, var(--pulse-text));
}
.line {
  border-color: var(--pulse-border);
  background: transparent;
  color: var(--pulse-text);
  font-weight: 500;
}
.line:hover {
  border-color: var(--pulse-text-muted);
}
nav .btn {
  gap: 8px;
  min-height: 40px;
  padding: 0 18px;
  background: var(--pulse-solid);
}
.tiles {
  width: 18px;
  height: 18px;
  margin-left: -4px;
  fill: var(--pulse-accent);
}
/* Two tones, swapped on hover. */
.tiles rect {
  transition: opacity 0.2s;
}
.tiles rect:nth-child(2),
.tiles rect:nth-child(3),
.btn:hover .tiles rect {
  opacity: 0.45;
}
.btn:hover .tiles rect:nth-child(2),
.btn:hover .tiles rect:nth-child(3) {
  opacity: 1;
}
h1,
h2,
h3,
p {
  margin: 0;
}
.hero {
  display: flex;
  flex-direction: column;
  align-items: center;
  /* The first screen, less the header: the rest of the page starts below it. */
  min-height: calc(100svh - 76px);
  padding: 20px 0;
  text-align: center;
}
/* Auto margins centre the content and keep the scroll hint at the bottom. */
.hero > :first-child {
  margin-top: auto;
}
.more {
  display: grid;
  justify-items: center;
  gap: 2px;
  margin-top: auto;
  padding: 16px 12px 0;
  font-size: 14px;
  color: var(--pulse-text-muted);
}
.more:hover {
  color: var(--pulse-text);
}
.more svg {
  width: 20px;
  height: 20px;
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
  animation: nudge 2.4s cubic-bezier(0.77, 0, 0.175, 1) infinite;
}
@keyframes nudge {
  50% { transform: translateY(5px); }
}
@media (prefers-reduced-motion: reduce) {
  .more svg { animation: none; }
}
h1 {
  margin-top: clamp(18px, 4.5svh, 40px);
  font-size: clamp(38px, min(7.4vw, 11svh), 84px);
  font-weight: 700;
  line-height: 1.02;
  letter-spacing: -0.04em;
}
h2 {
  font-size: clamp(27px, 4vw, 42px);
  font-weight: 700;
  line-height: 1.1;
  letter-spacing: -0.03em;
  text-wrap: balance;
}
.hero p {
  max-width: 34em;
  margin: 22px 0 30px;
  padding: 0 24px;
}
p,
dd {
  font-size: 17.5px;
  line-height: 1.55;
  color: var(--pulse-text-muted);
  text-wrap: pretty;
}
.cta {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 12px;
}
main > section:not(.hero) {
  padding-top: clamp(88px, 13vw, 150px);
}
.found h2 {
  text-align: center;
}
.text {
  display: grid;
  gap: 10px;
  margin-bottom: 26px;
}
.panel {
  padding: 26px;
  border: 1px solid var(--pulse-border);
  border-radius: 18px;
  background: var(--pulse-solid);
}
small {
  display: block;
  margin-top: 10px;
  font-size: 13px;
  color: var(--pulse-text-muted);
}
dl {
  margin: 30px 0 0;
}
dl div {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
  gap: 6px 32px;
  padding: 20px 0;
  border-top: 1px solid var(--pulse-border);
}
dt {
  font-size: 20px;
  font-weight: 700;
  letter-spacing: -0.01em;
}
dd {
  margin: 0;
}
.ways > div {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr));
  gap: 20px;
  margin-top: 34px;
}
article {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 16px;
  min-width: 0;
  padding: clamp(18px, 3vw, 30px);
  border: 1px solid var(--pulse-border);
  border-radius: 28px;
  background: var(--pulse-solid);
}
article .term {
  flex: 1;
}
article .btn {
  margin-top: 6px;
}
h3 {
  font-size: 23px;
  font-weight: 700;
  letter-spacing: -0.02em;
}
footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 14px 28px;
  margin-top: 130px;
  padding-block: 30px;
}
footer .brand {
  margin-right: auto;
  font-size: 16px;
}
@media (max-width: 640px) {
  .gh {
    display: none;
  }
  dl div {
    grid-template-columns: 1fr;
  }
  .panel {
    padding: 18px;
  }
  footer {
    margin-top: 90px;
  }
  footer .brand {
    width: 100%;
  }
}
</style>
