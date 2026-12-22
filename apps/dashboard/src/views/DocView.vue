<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, ref, shallowRef, watch } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import CommandBlock from "@/components/CommandBlock.vue";
import { allDocs, docGroups, findDoc, loadDoc, type Doc, type DocBlock } from "@/lib/docs";

const props = defineProps<{ slug: string }>();
const route = useRoute();
const router = useRouter();

// Two guides open with something to see and try. `covers` lists the sections
// of their Markdown that it replaces.
const LEADS: Record<string, { is: unknown; covers: string[]; sections: [string, string][] }> = {
  "self-hosting": {
    is: defineAsyncComponent(() => import("@/components/docs/SelfHostLead.vue")),
    covers: ["requirements", "install", "with-a-domain"],
    sections: [["install", "Set it up"]],
  },
  "safety-model": {
    is: defineAsyncComponent(() => import("@/components/docs/SafetyLead.vue")),
    covers: [],
    sections: [["see-it", "What happens on your server"], ["you", "What only you can start"]],
  },
};
const lead = computed(() => LEADS[props.slug]);
const entry = computed(() => findDoc(props.slug));
const at = computed(() => allDocs.findIndex((d) => d.slug === props.slug));

const doc = shallowRef<Doc | null>(null);
const failed = ref(false);
const menu = ref(false);
const current = ref("");
let watcher: IntersectionObserver | undefined;
const blocks = computed<DocBlock[]>(() => {
  const covers = lead.value?.covers;
  if (!doc.value || !covers) return doc.value?.blocks ?? [];
  let skipping: boolean = true; // the introduction, which the lead replaces
  return doc.value.blocks.filter((b) => {
    if ("heading" in b && b.depth === 2) skipping = covers.includes(b.id);
    return !skipping;
  });
});
const toc = computed(() => [
  ...(lead.value?.sections ?? []).map(([id, text]) => ({ id, text })),
  ...(doc.value?.headings ?? []).filter((h) => h.depth === 2 && !lead.value?.covers.includes(h.id)),
]);

const SHELL = new Set(["bash", "sh", "shell", "console"]);
// Prompts only in front of lines that are all commands.
const isFile = (b: { code: string; lang: string }) => !SHELL.has(b.lang) || /^\s*(#|$)|<</m.test(b.code);
const diagram = (b: { lang: string }) => !b.lang || b.lang === "text";

function toHash(smooth = false) {
  const el = route.hash && document.getElementById(decodeURIComponent(route.hash.slice(1)));
  if (el) el.scrollIntoView({ behavior: smooth ? "smooth" : "auto" });
}
watch(
  () => props.slug,
  async (slug) => {
    doc.value = null;
    failed.value = false;
    menu.value = false;
    const got = await loadDoc(slug)?.catch(() => null);
    if (slug !== props.slug) return;
    doc.value = got ?? null;
    failed.value = !got;
    document.title = `${entry.value?.title ?? "Not found"} · PulseFrix`;
    await nextTick();
    toHash();
    observe();
  },
  { immediate: true },
);
watch(() => route.hash, () => toHash());

// Which section is on screen.
function observe() {
  watcher?.disconnect();
  current.value = "";
  watcher = new IntersectionObserver(
    (es) => es.forEach((e) => e.isIntersecting && (current.value = e.target.id)),
    { rootMargin: "-80px 0px -70% 0px" },
  );
  toc.value.forEach((h) => {
    const el = document.getElementById(h.id);
    if (el) watcher!.observe(el);
  });
}
onBeforeUnmount(() => watcher?.disconnect());

// Links inside the text are plain HTML; keep the ones to other guides in the app.
function follow(e: MouseEvent) {
  const a = (e.target as HTMLElement).closest("a");
  const href = a?.getAttribute("href");
  if (!a || !href || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey) return;
  if (!href.startsWith("/") && !href.startsWith("#")) return;
  e.preventDefault();
  void router.push(href.startsWith("#") ? { hash: href } : href);
}
</script>

<template>
  <div class="page">
    <aside :class="{ open: menu }">
      <button type="button" class="menu" :aria-expanded="menu" @click="menu = !menu">
        {{ entry?.title ?? "All guides" }}
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
      </button>
      <nav aria-label="Guides">
        <div v-for="g in docGroups" :key="g.name">
          <strong>{{ g.name }}</strong>
          <RouterLink v-for="d in g.docs" :key="d.slug" :to="`/docs/${d.slug}`">{{ d.title }}</RouterLink>
        </div>
      </nav>
    </aside>

    <main id="doc" tabindex="-1">
      <article v-if="doc" :key="slug" @click="follow">
        <component :is="lead.is" v-if="lead" @vue:mounted="toHash(); observe()" />
        <h1 v-else>{{ doc.title }}</h1>
        <template v-for="(b, i) in blocks" :key="i">
          <!-- eslint-disable-next-line vue/no-v-html -- our own Markdown, built into the bundle -->
          <component :is="`h${b.depth}`" v-if="'heading' in b" :id="b.id"><span v-html="b.heading"></span> <a class="hash" :href="`#${b.id}`" :aria-label="`Link to this section`">#</a></component>
          <template v-else-if="'code' in b">
            <pre v-if="diagram(b)" class="drawing" tabindex="0">{{ b.code }}</pre>
            <CommandBlock v-else :code="b.code" :file="isFile(b)" :title="SHELL.has(b.lang) ? 'Terminal' : b.lang" />
          </template>
          <!-- eslint-disable-next-line vue/no-v-html -->
          <div v-else class="text" v-html="b.html"></div>
        </template>
        <nav class="turn" aria-label="More guides">
          <RouterLink v-if="at > 0" :to="`/docs/${allDocs[at - 1].slug}`"><span>Previous</span>{{ allDocs[at - 1].title }}</RouterLink>
          <RouterLink v-if="at < allDocs.length - 1" class="next" :to="`/docs/${allDocs[at + 1].slug}`"><span>Next</span>{{ allDocs[at + 1].title }}</RouterLink>
        </nav>
      </article>
      <article v-else-if="failed">
        <h1>This guide is not here</h1>
        <p>{{ entry ? "It could not be loaded. Check your connection and reload the page." : "It may have moved. All guides are listed on one page." }}</p>
        <p><RouterLink to="/docs">See all guides</RouterLink></p>
      </article>
    </main>

    <nav v-if="toc.length > 1" class="toc" aria-label="On this page">
      <strong>On this page</strong>
      <RouterLink v-for="h in toc" :key="h.id" :to="{ hash: `#${h.id}` }" :class="{ on: current === h.id }">{{ h.text }}</RouterLink>
    </nav>
  </div>
</template>

<style scoped>
.page {
  position: relative;
  z-index: 1;
  display: grid;
  grid-template-columns: 224px minmax(0, 1fr) 190px;
  gap: 56px;
  max-width: 1320px;
  margin: 0 auto;
  padding: 0 24px;
}
aside,
.toc {
  position: sticky;
  top: 64px;
  align-self: start;
  max-height: calc(100vh - 64px);
  overflow-y: auto;
  padding: 38px 0;
  scrollbar-width: none;
}
aside a,
.toc a {
  display: block;
  padding: 6px 0;
  font-size: 15px;
  line-height: 1.35;
  color: var(--pulse-text-muted);
  text-decoration: none;
  transition: color 0.15s ease;
}
aside a:hover,
.toc a:hover {
  color: var(--pulse-text);
}
aside a.router-link-active,
.toc .on {
  color: var(--pulse-accent);
}
strong {
  display: block;
  margin-bottom: 6px;
  font-size: 15px;
  font-weight: 700;
}
aside div + div {
  margin-top: 26px;
}
.menu {
  display: none;
}
main {
  min-width: 0;
  padding: 44px 0 110px;
  outline: none;
}
article {
  max-width: 760px;
  margin: 0 auto;
  animation: in 0.25s ease-out;
}
@keyframes in {
  from { opacity: 0; }
}
h1,
article :deep(h1) {
  margin: 0 0 18px;
  font-size: clamp(34px, 4.6vw, 52px);
  font-weight: 700;
  line-height: 1.06;
  letter-spacing: -0.038em;
  text-wrap: balance;
}
article :deep(h2) {
  margin: 60px 0 14px;
  font-size: 29px;
  font-weight: 700;
  line-height: 1.15;
  letter-spacing: -0.03em;
}
article :deep(h3) {
  margin: 38px 0 10px;
  font-size: 21px;
  font-weight: 700;
  letter-spacing: -0.02em;
}
article :deep(h4) {
  margin: 28px 0 8px;
  font-size: 17px;
  font-weight: 700;
}
article :deep(:is(h2, h3, h4, section)[id]) {
  scroll-margin-top: 92px;
}
.hash {
  color: var(--pulse-text-muted);
  text-decoration: none;
  opacity: 0;
}
:is(h2, h3, h4):hover .hash,
.hash:focus-visible {
  opacity: 1;
}
article :deep(:is(p, li)) {
  font-size: 17px;
  line-height: 1.65;
  color: color-mix(in srgb, var(--pulse-text) 80%, var(--pulse-text-muted));
  text-wrap: pretty;
}
article :deep(p) {
  margin: 0 0 16px;
}
.text :deep(:is(ul, ol)) {
  margin: 0 0 18px;
  padding-left: 22px;
}
.text :deep(ul) {
  list-style: disc;
}
.text :deep(ol) {
  list-style: decimal;
}
.text :deep(li) {
  margin: 7px 0;
}
.text :deep(li::marker) {
  color: var(--pulse-accent);
}
.text :deep(:is(strong)) {
  display: inline;
  font-size: inherit;
  color: var(--pulse-text);
}
.text :deep(a),
article > p a {
  color: var(--pulse-text);
  text-decoration: underline;
  text-decoration-color: var(--pulse-accent);
  text-underline-offset: 4px;
}
.text :deep(a:hover) {
  color: var(--pulse-accent);
}
article :deep(:is(p, li, td, th, h2, h3, h4, span) > code) {
  padding: 2px 6px;
  border-radius: 6px;
  background: var(--pulse-solid-2);
  font-family: var(--pulse-font-mono);
  font-size: 0.86em;
  color: var(--pulse-text);
  overflow-wrap: anywhere;
}
.text :deep(blockquote) {
  margin: 0 0 18px;
  padding: 18px 22px 2px;
  border-radius: 16px;
  background: color-mix(in srgb, var(--pulse-accent) 9%, var(--pulse-solid));
}
.text :deep(.scroll) {
  margin: 0 0 22px;
  overflow-x: auto;
}
.text :deep(table) {
  width: 100%;
  border-collapse: collapse;
  font-size: 15.5px;
}
.text :deep(:is(th, td)) {
  min-width: 110px;
  padding: 11px 16px 11px 0;
  border-bottom: 1px solid var(--pulse-border);
  text-align: left;
  vertical-align: top;
  line-height: 1.5;
}
.text :deep(td) {
  color: color-mix(in srgb, var(--pulse-text) 80%, var(--pulse-text-muted));
}
article > :deep(.term),
.drawing {
  margin: 0 0 22px;
}
.drawing,
.text :deep(pre) {
  margin: 0 0 22px;
  padding: 18px 20px;
  overflow-x: auto;
  border: 1px solid var(--pulse-border);
  border-radius: 16px;
  background: var(--pulse-solid);
  color: var(--pulse-text);
  font: 13px/1.6 var(--pulse-font-mono);
  white-space: pre;
}
.turn {
  display: flex;
  gap: 18px;
  margin-top: 76px;
  padding-top: 22px;
  border-top: 1px solid var(--pulse-border);
}
.turn a {
  flex: 1;
  font-size: 18px;
  font-weight: 600;
  color: var(--pulse-text);
  text-decoration: none;
}
.turn a:hover {
  color: var(--pulse-accent);
}
.turn span {
  display: block;
  margin-bottom: 2px;
  font-size: 14.5px;
  font-weight: 400;
  color: var(--pulse-text-muted);
}
.next {
  text-align: right;
}
@media (max-width: 1180px) {
  .page {
    grid-template-columns: 210px minmax(0, 1fr);
    gap: 44px;
  }
  .toc {
    display: none;
  }
}
@media (max-width: 860px) {
  .page {
    display: block;
    padding: 0 16px;
  }
  aside {
    z-index: 3;
    max-height: calc(100dvh - 64px);
    margin: 0 -16px;
    padding: 0 16px;
    border-bottom: 1px solid var(--pulse-border);
    background: var(--pulse-bg);
  }
  .menu {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    min-height: 48px;
    border: 0;
    background: none;
    color: var(--pulse-text);
    font: 600 16px var(--pulse-font-display);
  }
  .menu svg {
    width: 20px;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    transition: transform 0.2s ease-out;
  }
  .open .menu svg {
    transform: rotate(180deg);
  }
  aside nav {
    display: none;
    padding: 10px 0 26px;
  }
  aside.open nav {
    display: block;
  }
  aside a {
    padding: 9px 0;
    font-size: 16px;
  }
  main {
    padding: 30px 0 80px;
  }
  article :deep(:is(h2, h3, h4, section)[id]) {
    scroll-margin-top: 130px;
  }
}
@media (prefers-reduced-motion: reduce) {
  article {
    animation: none;
  }
}
</style>
