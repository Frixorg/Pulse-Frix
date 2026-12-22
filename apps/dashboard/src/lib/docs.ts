// Every guide in docs/, in the order people need them. A file that is not
// listed here still gets a page, at the end of the last group.
export interface DocHeading {
  id: string;
  text: string;
  depth: number;
}
export type DocBlock = { html: string } | { heading: string; id: string; depth: number } | { code: string; lang: string };
export interface Doc {
  title: string;
  headings: DocHeading[];
  blocks: DocBlock[];
}
export interface DocEntry {
  slug: string;
  title: string;
  about: string;
  headings: DocHeading[];
}

const GROUPS: [string, [string, string, string][]][] = [
  ["Get started", [
    ["self-hosting", "Host it yourself", "Run the whole of Pulse on your own server"],
    ["install", "What the installer does", "Its phases, options and what happens when it fails"],
    ["updates", "Updates", "Get new versions with one click, and go back"],
    ["troubleshooting", "Troubleshooting", "Common problems and their fixes"],
  ]],
  ["Use it", [
    ["discovery", "What it finds", "How Pulse recognises what runs on a server"],
    ["monitoring", "Metrics and history", "What is measured and how long it is kept"],
    ["telegram", "Telegram alerts", "Alerts and status reports in a chat"],
    ["routines", "Routines", "Run saved commands with one click"],
    ["ssh-console", "SSH console", "A terminal on your server, in the browser"],
  ]],
  ["Safety and privacy", [
    ["safety-model", "How it stays safe", "What Pulse will never do to your server"],
    ["privacy", "Privacy", "Exactly what is collected and sent"],
    ["threat-model", "Threat model", "Attacks we planned for, and the defences"],
  ]],
  ["How it is built", [
    ["architecture", "Architecture", "The parts and how they talk"],
    ["cloud-mode", "Pulse Cloud", "How the hosted version connects to a server"],
    ["api", "REST API", "Every endpoint, with permissions"],
    ["agent-protocol", "Agent protocol", "The messages an agent sends"],
    ["data-model", "Data model", "What the database holds"],
    ["deployment", "Deploy Pulse Cloud", "Run the control plane yourself"],
    ["development", "Development", "Build, test and contribute"],
    ["ui-ia", "Dashboard structure", "Why the pages are arranged as they are"],
    ["roadmap", "Roadmap", "What is done and what is next"],
  ]],
];

const slugOf = (path: string) => path.split("/").pop()!.replace(/\.md.*$/, "").toLowerCase().replace(/_/g, "-");
const metas = import.meta.glob<{ title: string; headings: DocHeading[] }>("../../../../docs/*.md", { query: "?meta", import: "default", eager: true });
const files = import.meta.glob<Doc>("../../../../docs/*.md", { import: "default" });
const meta = new Map(Object.entries(metas).map(([p, m]) => [slugOf(p), m]));
const load = new Map(Object.entries(files).map(([p, f]) => [slugOf(p), f]));

const listed = new Set(GROUPS.flatMap(([, d]) => d.map(([slug]) => slug)));
const rest = [...meta].filter(([slug]) => !listed.has(slug)).map(([slug, m]): [string, string, string] => [slug, m.title, ""]);

export const docGroups: { name: string; docs: DocEntry[] }[] = GROUPS.map(([name, docs], i) => ({
  name,
  docs: [...docs, ...(i === GROUPS.length - 1 ? rest : [])]
    .filter(([slug]) => meta.has(slug))
    .map(([slug, title, about]) => ({ slug, title, about, headings: meta.get(slug)!.headings })),
}));
export const allDocs = docGroups.flatMap((g) => g.docs);
export const findDoc = (slug: string) => allDocs.find((d) => d.slug === slug);
export const loadDoc = (slug: string) => load.get(slug)?.();
