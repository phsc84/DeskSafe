// The tool registry (SPEC-webui UI-2a): dashboard, sidebar, breadcrumbs and
// Alt+digit shortcuts are generated from it. To add a tool: add an entry
// here, its <section id="page-<id>"> to index.html, and its page class in
// app.js. A tool with href has its own document instead.
//
// key is its Alt+digit (UI-3). It belongs to the tool, so it stays the same
// when tools are added or released; there are ten digits, so not every tool
// has one. takes, min and max say which files the page can be given (UX-3):
// the kind, and how many.
//
// Tools marked experimental are shown only when DeskSafe runs with
// -experimental (or DESKSAFE_EXPERIMENTAL=1): they wait for tests.

import { experimental } from "./features.js";

const allCategories = [
  { id: "pdf", name: "PDF" },
  { id: "images", name: "Images" },
  { id: "files", name: "Files" },
  { id: "passwords", name: "Passwords" },
  { id: "audio", name: "Audio" },
];

const allTools = [
  {
    id: "merge", key: 1, takes: "pdf", min: 2, category: "pdf", glyph: "", name: "Merge",
    desc: "Combine PDF files into one, in the order you set.",
    keywords: "combine join append concatenate",
  },
  {
    id: "pages", key: 2, takes: "pdf", max: 1, category: "pdf", glyph: "", name: "Edit pages",
    desc: "Reorder, rotate or remove pages and save a new PDF.",
    keywords: "sort reorder rearrange order remove delete reverse rotate turn extract split select",
  },
  {
    id: "compress", key: 3, takes: "pdf", category: "pdf", glyph: "", name: "Compress",
    desc: "Make a PDF smaller by optimizing it and re-encoding photos.",
    keywords: "shrink reduce size smaller optimize",
  },
  {
    id: "pdfa", key: 4, takes: "pdf", max: 1, category: "pdf", glyph: "\uE7B8", name: "Archive (PDF/A)", experimental: true,
    desc: "Convert a PDF to PDF/A-2b for long-term storage.",
    keywords: "pdf/a pdfa archive long-term long term version convert iso 19005 ghostscript",
  },
  {
    id: "convert", key: 5, takes: "image", category: "images", glyph: "\uE8AB", name: "Convert", experimental: true,
    desc: "Turn iPhone HEIC, WebP and other pictures into JPEG or PNG.",
    keywords: "heic heif iphone webp jpeg jpg png picture photo image format change",
  },
  {
    id: "resize", key: 6, takes: "image", category: "images", glyph: "\uE740", name: "Resize", experimental: true,
    desc: "Make pictures smaller in proportion, by a percentage.",
    keywords: "scale shrink smaller pixels dimensions picture photo image",
  },
  {
    id: "imgcompress", key: 7, takes: "image", category: "images", glyph: "\uE73F", name: "Compress", experimental: true,
    desc: "Make pictures smaller by saving them again as JPEG.",
    keywords: "shrink reduce size smaller jpeg quality picture photo image",
  },
  {
    id: "rename", key: 8, category: "files", glyph: "", name: "Rename",
    desc: "Rename many files and folders at once, with a live preview.",
    keywords: "bulk batch mass rename powerrename regex replace counter enumerate folder",
  },
  {
    id: "passwords", key: 9, category: "passwords", glyph: "\uE8D7", name: "Proton Pass export", experimental: true,
    href: "/passwords.html", // a document of its own (docs/SPEC-passwords.md PW-2)
    desc: "Read an encrypted Proton Pass export offline.",
    keywords: "password passwords proton pass login secret totp 2fa otp vault emergency offline pgp zip viewer",
  },
  {
    id: "tagclean", category: "audio", glyph: "\uE8D6", name: "Clean up tags", experimental: true,
    desc: "Tidy MP3 and FLAC tags, choose tag types and make files smaller.",
    keywords: "mp3 flac id3 id3v1 id3v2 ape vorbis tag tags metadata music sanitize tidy optimize padding foobar",
  },
  {
    id: "replaygain", category: "audio", glyph: "\uE767", name: "ReplayGain", experimental: true,
    desc: "Measure MP3 and FLAC files and write their track gain and peak.",
    keywords: "replay gain replaygain loudness volume normalize normalise level ebu r128 lufs peak mp3 flac music foobar",
  },
  {
    id: "tags", category: "audio", glyph: "\uE70F", name: "Edit tags", experimental: true,
    desc: "Show and change the tags and cover art of MP3 and FLAC files.",
    keywords: "tag tags edit editor metadata title artist album track number cover art picture genre mp3tag id3 vorbis music",
  },
];

export const tools = allTools.filter((t) => experimental || !t.experimental);

/** Categories that have tools to show. */
export const categories = allCategories.filter((c) => tools.some((t) => t.category === c.id));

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

const kinds = { pdf: /\.pdf$/i, image: /\.(heic|heif|webp|jpe?g|png|gif|bmp|tiff?)$/i };

/** Tools that take all the files with these names together; "Use in" (more)
 * also offers Merge for one, to add others. */
export function toolsFor(names, more = false) {
  const kind = Object.keys(kinds).find((k) => names.every((n) => kinds[k].test(n)));
  return names.length ? tools.filter((t) => t.takes === kind && kind && (more || names.length >= (t.min || 1)) && names.length <= (t.max || Infinity)) : [];
}
