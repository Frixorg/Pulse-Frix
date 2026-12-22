<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from "vue";
import { RouterLink } from "vue-router";
import SafeScene from "@/components/docs/SafeScene.vue";
import HomeScene from "@/components/docs/HomeScene.vue";
import ConnectScene from "@/components/onboarding/ConnectScene.vue";
import { allDocs, docGroups, loadDoc } from "@/lib/docs";
import { useAuthStore } from "@/stores/auth";

const auth = useAuthStore();
const q = ref("");
const words = computed(() => q.value.toLowerCase().split(/\s+/).filter(Boolean));
const has = (text: string) => words.value.every((w) => text.toLowerCase().includes(w));

// The text of every section, fetched the first time someone goes to search.
interface Part { to: string; title: string; note: string; text: string }
const parts = shallowRef<Part[]>([]);
let fetched = false;
async function fetchText() {
  if (fetched) return;
  fetched = true;
  const plain = document.createElement("template");
  const all = await Promise.all(allDocs.map(async (d) => ({ d, doc: await loadDoc(d.slug)?.catch(() => null) })));
  parts.value = all.flatMap(({ d, doc }) => {
    const out: Part[] = [{ to: `/docs/${d.slug}`, title: d.title, note: d.about, text: "" }];
    for (const b of doc?.blocks ?? []) {
      if ("heading" in b) out.push({ to: `/docs/${d.slug}#${b.id}`, title: d.headings.find((h) => h.id === b.id)?.text ?? "", note: d.title, text: "" });
      else if ("code" in b) out[out.length - 1].text += ` ${b.code}`;
      else {
        plain.innerHTML = b.html;
        out[out.length - 1].text += ` ${plain.content.textContent}`;
      }
    }
    return out;
  });
}
// Guides by name first, then sections by name, then what the text says.
const hits = computed(() => {
  if (!words.value.length) return [];
  const rank = (p: Part) => (has(`${p.title} ${p.to.includes("#") ? "" : p.note}`) ? (p.to.includes("#") ? 1 : 0) : has(`${p.title} ${p.note} ${p.text}`) ? 2 : 9);
  return parts.value.map((p) => ({ p, r: rank(p) })).filter((x) => x.r < 9).sort((x, y) => x.r - y.r).slice(0, 12).map((x) => x.p);
});
onMounted(() => (document.title = "Docs · PulseFrix"));
</script>

<template>
  <main id="doc" tabindex="-1">
    <section class="top">
      <h1>What do you want to do?</h1>
      <div class="find">
        <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="6.5" /><path d="M16 16l4.5 4.5" /></svg>
        <input v-model="q" type="search" placeholder="Search the docs" aria-label="Search the docs" autocomplete="off" spellcheck="false" @focus="fetchText" />
      </div>
    </section>

    <section v-if="words.length" class="hits" aria-live="polite">
      <RouterLink v-for="h in hits" :key="h.to" :to="h.to"><b>{{ h.title }}</b><span>{{ h.note }}</span></RouterLink>
      <p v-if="!hits.length && parts.length">Nothing matches "{{ q }}". Try one word, such as "nginx" or "password".</p>
    </section>

    <template v-else>
      <section class="big">
        <RouterLink class="card-a" :to="auth.isAuthenticated ? '/app/servers' : '/login'">
          <div class="art"><ConnectScene :stage="4" :loads="[34, 58, 41]" /></div>
          <h2>Connect a server</h2>
          <p>Sign in and Pulse walks you through it. It takes three short steps.</p>
        </RouterLink>
        <RouterLink to="/docs/self-hosting">
          <div class="art"><HomeScene small /></div>
          <h2>Host it yourself</h2>
          <p>The dashboard and all its data on your own server.</p>
        </RouterLink>
        <RouterLink to="/docs/safety-model">
          <div class="art"><SafeScene :phase="2" small /></div>
          <h2>How it stays safe</h2>
          <p>What Pulse does on your server, and what it never will.</p>
        </RouterLink>
      </section>

      <section class="all">
        <div v-for="g in docGroups" :key="g.name">
          <h2>{{ g.name }}</h2>
          <ul>
            <li v-for="d in g.docs" :key="d.slug">
              <RouterLink :to="`/docs/${d.slug}`"><b>{{ d.title }}</b><span>{{ d.about }}</span></RouterLink>
            </li>
          </ul>
        </div>
      </section>
    </template>
  </main>
</template>

<style scoped>
main {
  position: relative;
  z-index: 1;
  max-width: 1128px;
  margin: 0 auto;
  padding: 0 24px 110px;
  outline: none;
}
h1,
h2,
p,
ul {
  margin: 0;
}
a {
  color: inherit;
  text-decoration: none;
}
.top {
  display: grid;
  justify-items: center;
  gap: 26px;
  padding: clamp(48px, 9vw, 92px) 0 clamp(40px, 6vw, 60px);
  text-align: center;
}
h1 {
  font-size: clamp(38px, 6.4vw, 68px);
  font-weight: 700;
  line-height: 1.04;
  letter-spacing: -0.04em;
}
.find {
  position: relative;
  width: min(100%, 520px);
}
.find svg {
  position: absolute;
  left: 20px;
  top: 50%;
  width: 21px;
  transform: translateY(-50%);
  fill: none;
  stroke: var(--pulse-text-muted);
  stroke-width: 2;
  stroke-linecap: round;
}
.find input {
  width: 100%;
  height: 56px;
  padding: 0 20px 0 52px;
  border: 1px solid var(--pulse-border);
  border-radius: 28px;
  background: var(--pulse-solid);
  color: var(--pulse-text);
  font: 17px var(--pulse-font-display);
  transition: border-color 0.15s ease;
}
.find input::placeholder {
  color: var(--pulse-text-muted);
}
.find input:focus {
  outline: none;
  border-color: var(--pulse-accent);
}
.big {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px;
}
.big a {
  display: flex;
  flex-direction: column;
  padding: 24px 26px 26px;
  border: 1px solid var(--pulse-border);
  border-radius: 28px;
  background: var(--pulse-solid);
  transition: border-color 0.2s ease;
}
.big a:hover {
  border-color: var(--pulse-accent);
}
.big .card-a {
  display: grid;
  grid-column: 1 / -1;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.25fr);
  grid-template-rows: 1fr 1fr;
  gap: 0 44px;
  padding: 30px 34px;
}
.card-a .art {
  grid-area: 1 / 2 / 3 / 3;
  margin: 0;
}
.card-a h2 {
  align-self: end;
  font-size: clamp(25px, 3vw, 32px);
}
.art {
  display: grid;
  flex: 1;
  align-items: center;
  margin-bottom: 22px;
}
.big h2 {
  font-size: 23px;
  font-weight: 700;
  letter-spacing: -0.02em;
}
p {
  margin-top: 6px;
  font-size: 16.5px;
  line-height: 1.5;
  color: var(--pulse-text-muted);
  text-wrap: pretty;
}
.all {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 64px 44px;
  margin-top: 84px;
}
/* The longest group, and the one fewest people need. */
.all > :last-child {
  grid-column: 1 / -1;
}
.all > :last-child ul {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  column-gap: 44px;
}
.all h2 {
  margin-bottom: 10px;
  font-size: 23px;
  font-weight: 700;
  letter-spacing: -0.02em;
}
ul {
  padding: 0;
  list-style: none;
}
li a,
.hits a {
  display: grid;
  gap: 2px;
  padding: 13px 0;
  border-top: 1px solid var(--pulse-border);
}
b {
  font-size: 16.5px;
  font-weight: 600;
  transition: color 0.15s ease;
}
span {
  font-size: 15px;
  color: var(--pulse-text-muted);
}
li a:hover b,
.hits a:hover b {
  color: var(--pulse-accent);
}
.hits {
  max-width: 640px;
  min-height: 40vh;
  margin: 0 auto;
}
@media (max-width: 760px) {
  main {
    padding-inline: 16px;
  }
  .big,
  .all,
  .all > :last-child ul {
    grid-template-columns: minmax(0, 1fr);
  }
  .big .card-a {
    display: flex;
    padding: 24px 22px;
  }
  .card-a h2 {
    align-self: start;
  }
  .card-a .art {
    margin-bottom: 22px;
  }
  .all {
    gap: 44px;
    margin-top: 60px;
  }
}
</style>
