import { basename } from "node:path";
import { marked, type Token, type Tokens } from "marked";
import type { Plugin } from "vite";

// Turns the repository's docs/*.md into data at build time, so every guide has
// a page here and the Markdown files stay the only place the text lives.
//
//   import doc  from "docs/X.md"        title, blocks and headings
//   import meta from "docs/X.md?meta"   title and headings only, for the index

const REPO = "https://github.com/Frixorg/Pulse-Frix/blob/main/";

export const slugOf = (file: string) => basename(file, ".md").toLowerCase().replace(/_/g, "-");

// The same anchors GitHub gives a heading.
const anchor = (text: string) =>
  text.toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, "").trim().replace(/\s/g, "-");

function plain(tokens: Token[]): string {
  return tokens.map((t) => ("tokens" in t && t.tokens ? plain(t.tokens) : "text" in t ? String(t.text) : "")).join("")
    .replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&amp;/g, "&");
}

function link(href: string): string {
  if (/^([a-z]+:|#|\/)/i.test(href)) return href;
  const doc = /^(?:\.\/)?([\w-]+)\.md(#.*)?$/.exec(href);
  if (doc) return `/docs/${slugOf(doc[1])}${doc[2] ?? ""}`;
  // Anything else is a file elsewhere in the repository, seen from docs/.
  return new URL(href, `${REPO}docs/`).href;
}

function parse(source: string) {
  const tokens = marked.lexer(source);
  marked.walkTokens(tokens, (t) => {
    if (t.type === "link") t.href = link(t.href);
  });

  let title = "";
  const headings: { id: string; text: string; depth: number }[] = [];
  const blocks: Record<string, unknown>[] = [];
  const seen = new Map<string, number>();
  let html: Token[] = [];
  const flush = () => {
    if (html.some((t) => t.type !== "space" && t.type !== "hr")) {
      const body = marked.parser(html).replace(/<table>/g, '<div class="scroll" tabindex="0"><table>').replace(/<\/table>/g, "</table></div>");
      blocks.push({ html: body });
    }
    html = [];
  };
  for (const t of tokens) {
    if (t.type === "heading") {
      const h = t as Tokens.Heading;
      const text = plain(h.tokens);
      if (h.depth === 1 && !title) {
        title = text;
        continue;
      }
      flush();
      const base = anchor(text);
      const n = seen.get(base) ?? 0;
      seen.set(base, n + 1);
      const id = n ? `${base}-${n}` : base;
      headings.push({ id, text, depth: h.depth });
      blocks.push({ heading: marked.parser([{ type: "paragraph", raw: h.raw, text: h.text, tokens: h.tokens }]).replace(/^<p>|<\/p>\s*$/g, ""), id, depth: h.depth });
    } else if (t.type === "code") {
      flush();
      blocks.push({ code: t.text, lang: (t.lang ?? "").split(/\s/)[0] });
    } else {
      html.push(t);
    }
  }
  flush();
  return { title, headings, blocks };
}

export function docs(): Plugin {
  return {
    name: "pulse-docs",
    enforce: "pre",
    transform(source, id) {
      const [file, query] = id.split("?");
      if (!file.endsWith(".md")) return;
      const { title, headings, blocks } = parse(source);
      const out = query?.startsWith("meta") ? { title, headings } : { title, headings, blocks };
      return { code: `export default ${JSON.stringify(out)}`, map: null };
    },
  };
}
