// The tool registry (SPEC-webui UI-2a): dashboard, sidebar, breadcrumbs and
// Alt+digit shortcuts are generated from it. To add a tool: add an entry
// here, its <section id="page-<id>"> to index.html, and its page class in
// app.js.
//
// Tools marked experimental are shown only when DeskSafe runs with
// -experimental (or DESKSAFE_EXPERIMENTAL=1): they wait for tests.

import { experimental } from "./features.js";

export const categories = [
  { id: "pdf", name: "PDF" },
  { id: "files", name: "Files" },
];

const allTools = [
  {
    id: "merge", category: "pdf", glyph: "", name: "Merge",
    desc: "Combine PDF files into one, in the order you set.",
    keywords: "combine join append concatenate",
  },
  {
    id: "pages", category: "pdf", glyph: "", name: "Sort and delete pages",
    desc: "Reorder or remove pages and save a new PDF.",
    keywords: "reorder rearrange order remove delete reverse",
  },
  {
    id: "compress", category: "pdf", glyph: "", name: "Compress",
    desc: "Make a PDF smaller by optimizing it and re-encoding photos.",
    keywords: "shrink reduce size smaller optimize",
  },
  {
    id: "pdfa", category: "pdf", glyph: "\uE7B8", name: "Archive (PDF/A)", experimental: true,
    desc: "Convert a PDF to PDF/A-2b for long-term storage.",
    keywords: "pdf/a pdfa archive long-term long term version convert iso 19005 ghostscript",
  },
  {
    id: "rename", category: "files", glyph: "", name: "Rename",
    desc: "Rename many files and folders at once, with a live preview.",
    keywords: "bulk batch mass rename powerrename regex replace counter enumerate folder",
  },
];

export const tools = allTools.filter((t) => experimental || !t.experimental);

export const categoryOf = (tool) => categories.find((c) => c.id === tool.category);
export const toolsIn = (category) => tools.filter((t) => t.category === category.id);

/** Lowercase without accents, for search (DB-3). */
export const fold = (s) => s.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLowerCase();

/** Tools matching every word of query, in registry order. */
export function search(query) {
  const words = fold(query).split(/\s+/).filter(Boolean);
  return tools.filter((t) => {
    const hay = fold([t.name, t.desc, categoryOf(t).name, t.keywords].join(" "));
    return words.every((w) => hay.includes(w));
  });
}
