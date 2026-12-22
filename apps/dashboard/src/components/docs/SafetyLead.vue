<script setup lang="ts">
import { ref } from "vue";
import { RouterLink } from "vue-router";
import SafeScene from "@/components/docs/SafeScene.vue";

const phase = ref(0);
const PHASES = [
  { name: "Look", text: "Pulse reads what is running: containers, ports, disks and config files. It opens them for reading only and writes nothing." },
  { name: "Plan", text: "It lists what it wants to add and what it will leave alone. Then it stops and waits. Without your yes, nothing happens." },
  { name: "Install", text: "It adds exactly what the plan said, in containers, a network and a folder of its own. It keeps a list of all of it, so it can remove itself and nothing else." },
];
const YOURS = [
  { name: "SSH console", to: "/docs/ssh-console", what: "A terminal where you type the commands yourself.", off: "set PULSE_SSH_CONSOLE=false" },
  { name: "Routines", to: "/docs/routines", what: "Commands you saved. They run when you press Run, here or in Telegram.", off: "disconnect the server" },
  { name: "Updates", to: "/docs/updates", what: "Replaces Pulse's own containers. It saves a backup first and goes back if the new version does not start.", off: "" },
];
</script>

<template>
  <div>
    <h1>It looks. It doesn't touch.</h1>
    <p class="lede">Pulse is made to be put on a server that is already doing something important. This is what it does there, and what it never does.</p>

    <section id="see-it">
      <div class="tabs" role="tablist" aria-label="Phases of an installation" @keydown.right.prevent="phase = (phase + 1) % 3" @keydown.left.prevent="phase = (phase + 2) % 3">
        <button v-for="(p, i) in PHASES" :id="`ph-${i}`" :key="p.name" type="button" role="tab" :aria-selected="phase === i" aria-controls="ph" @click="phase = i"><i>{{ i + 1 }}</i>{{ p.name }}</button>
      </div>
      <div id="ph" class="stage" role="tabpanel" :aria-labelledby="`ph-${phase}`">
        <SafeScene :phase="phase" />
        <p>{{ PHASES[phase].text }}</p>
      </div>
    </section>

    <section id="you">
      <h2>Changes happen only when you start them</h2>
      <p>The agent on your server has no way to receive a command. Three features do change things. They sign in over SSH, with access you gave, and only an owner or admin can use them.</p>
      <dl>
        <div v-for="y in YOURS" :key="y.name">
          <dt><RouterLink :to="y.to">{{ y.name }}</RouterLink></dt>
          <dd>{{ y.what }} <span v-if="y.off">To rule it out, {{ y.off }}.</span></dd>
        </div>
      </dl>
    </section>
  </div>
</template>

<style scoped>
p.lede {
  margin-bottom: 38px;
  font-size: clamp(18px, 2.2vw, 21px);
  line-height: 1.5;
}
.tabs {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
}
button {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-height: 48px;
  border: 1px solid var(--pulse-border);
  border-radius: 24px;
  background: transparent;
  color: var(--pulse-text-muted);
  font: 600 16.5px var(--pulse-font-display);
  cursor: pointer;
  transition: background 0.2s ease, color 0.2s ease, transform 0.16s ease-out;
}
button:hover {
  color: var(--pulse-text);
}
button:active {
  transform: scale(0.98);
}
button[aria-selected="true"] {
  border-color: var(--pulse-accent);
  background: var(--pulse-accent);
  color: var(--pulse-accent-ink);
}
i {
  font-style: normal;
  opacity: 0.65;
}
.stage {
  margin-top: 14px;
}
.stage p {
  min-height: 5em;
  margin: 18px 4px 0;
}
dl {
  margin: 24px 0 0;
}
dl div {
  display: grid;
  grid-template-columns: 170px minmax(0, 1fr);
  gap: 4px 24px;
  padding: 18px 0;
  border-top: 1px solid var(--pulse-border);
}
dt {
  font-size: 19px;
  font-weight: 700;
}
dt a {
  color: var(--pulse-text);
  text-decoration: underline;
  text-decoration-color: var(--pulse-accent);
  text-underline-offset: 4px;
}
dd {
  margin: 0;
  font-size: 17px;
  line-height: 1.55;
}
dd span {
  color: var(--pulse-text-muted);
}
@media (max-width: 640px) {
  dl div {
    grid-template-columns: 1fr;
  }
}
</style>
