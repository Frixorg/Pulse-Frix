<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from "vue";

// Commands or configuration, drawn like the terminal or file they belong in.
const props = defineProps<{
  /** What gets copied: one command per line, or a snippet. */
  code: string;
  /** Shown in the title bar, e.g. a file name. */
  title?: string;
  /** Configuration rather than commands: no prompt in front of the lines. */
  file?: boolean;
  /** Lets the lines appear one after another. */
  typed?: boolean;
}>();
const emit = defineEmits<{ (e: "copied"): void }>();

type Bit = { t: string; c: string };
const WORDS =
  /(#.*$)|("[^"]*"|'[^']*')|(https?:\/\/\S+)|(&lt;[^&]*&gt;|<[^>]*>)|((?<=^|\s)--?[a-zA-Z][\w-]*)|(\b[A-Z][A-Z0-9_]{2,}(?==))/g;
function split(line: string): Bit[] {
  const out: Bit[] = [];
  let at = 0;
  const plain = (t: string, first: boolean) => {
    const m = first ? /^(\s*)(\S+)([\s\S]*)$/.exec(t) : null;
    if (m) out.push({ t: m[1], c: "" }, { t: m[2], c: "cmd" }, { t: m[3], c: "" });
    else if (t) out.push({ t, c: "" });
  };
  for (const m of line.matchAll(WORDS)) {
    if (m.index > at) plain(line.slice(at, m.index), at === 0 && !/^\s/.test(line));
    out.push({ t: m[0], c: ["note", "str", "url", "hole", "flag", "var"][m.slice(1).findIndex((g) => g !== undefined)] });
    at = m.index + m[0].length;
  }
  if (at < line.length) plain(line.slice(at), at === 0 && !/^\s/.test(line));
  return out;
}
const lines = computed(() => props.code.split("\n").map(split));

const state = ref<"" | "ok" | "no">("");
let timer: number | undefined;
async function copy() {
  try {
    await navigator.clipboard.writeText(props.code);
    state.value = "ok";
    emit("copied");
  } catch {
    state.value = "no";
  }
  clearTimeout(timer);
  timer = window.setTimeout(() => (state.value = ""), 2000);
}
onBeforeUnmount(() => clearTimeout(timer));
</script>

<template>
  <div class="term" :class="{ typed }">
    <div class="top">
      <span v-if="!file" class="dots" aria-hidden="true"><i></i><i></i><i></i></span>
      <span class="title">{{ title ?? "Terminal" }}</span>
      <button type="button" :class="{ ok: state === 'ok' }" :aria-label="state === 'ok' ? 'Copied' : `Copy ${title ?? 'commands'}`" @click="copy">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path v-if="state === 'ok'" class="tick" d="M5 12.5l4.5 4.5L19 7.5" />
          <path v-else d="M9 9h10v11H9zM15 9V5H5v11h4" />
        </svg>
        {{ state === "ok" ? "Copied" : state === "no" ? "Select to copy" : "Copy" }}
      </button>
    </div>
    <pre tabindex="0"><code><span v-for="(l, i) in lines" :key="i" class="line" :class="{ sh: !file, more: i > 0 && code.split('\n')[i - 1].endsWith('\\') }" :style="{ '--i': i }"><span v-for="(b, k) in l" :key="k" :class="b.c">{{ b.t }}</span>
</span></code></pre>
  </div>
</template>

<style scoped>
/* A terminal is dark in either theme. */
.term {
  width: 100%;
  min-width: 0;
  overflow: hidden;
  border-radius: 16px;
  border: 1px solid #262d38;
  background: #0c1016;
  color: #dbe3ee;
  text-align: left;
}
.top {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 42px;
  padding: 0 7px 0 15px;
  background: #131922;
}
.dots {
  display: flex;
  gap: 6px;
}
.dots i {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: #323b49;
}
.dots i:last-child {
  background: #c7f542;
}
.title {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12.5px;
  color: #8e9bad;
}
button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 29px;
  padding: 0 11px;
  border: 0;
  border-radius: 10px;
  background: transparent;
  color: #b3bfce;
  font-size: 12.5px;
  cursor: pointer;
  transition: background 0.15s, color 0.15s;
}
button:hover {
  background: #222b37;
  color: #fff;
}
.ok,
.ok:hover {
  color: #c7f542;
}
button:focus-visible,
pre:focus-visible {
  outline: 2px solid #c7f542;
  outline-offset: -2px;
}
svg {
  width: 15px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.8;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.tick {
  stroke-width: 2.6;
  stroke-dasharray: 22;
  animation: tick 0.35s cubic-bezier(0.22, 1, 0.36, 1);
}
@keyframes tick {
  from { stroke-dashoffset: 22; }
}
pre {
  margin: 0;
  padding: 15px 17px;
  overflow-x: auto;
  font-family: var(--pulse-font-mono);
  font-size: 13px;
  line-height: 1.85;
  scrollbar-width: thin;
  scrollbar-color: #323b49 transparent;
}
code {
  font: inherit;
  color: inherit;
}
.line {
  display: block;
  height: 1.85em;
  white-space: pre;
}
.sh::before {
  content: "❯ ";
  color: #c7f542;
  user-select: none;
}
/* A command that goes on from the line above. */
.more::before {
  content: "  ";
}
.cmd {
  color: #fff;
  font-weight: 600;
}
.flag { color: #7fb4ff; }
.str { color: #8fdcb4; }
.url { color: #8fdcb4; }
.var { color: #cbb4ff; }
.hole { color: #ffc66d; }
.note { color: #7c899b; }
.typed .line {
  animation: type 0.5s calc(var(--i) * 0.28s + 0.15s) steps(24) backwards;
}
@keyframes type {
  from { clip-path: inset(0 100% 0 0); }
  to { clip-path: inset(0 0 0 0); }
}
@media (prefers-reduced-motion: reduce) {
  .typed .line,
  .tick {
    animation: none;
  }
}
</style>
