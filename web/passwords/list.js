// What the list shows, without the page (tested in web/test).

import { fold } from "../js/tools.js";

/** Adds what is searched to the items: everything that isn't secret (PUI-2). */
export function index(items) {
  for (const it of items) {
    it.hay = fold([it.title, it.type, it.vault, it.folder, ...(it.files || []),
      ...it.fields.flatMap((f) => (f.kind === "text" ? [f.name, f.value] : [f.name]))].filter(Boolean).join("\n"));
  }
  return items;
}

/** Items of the vault ("" = all) matching every word of query. */
export function filter(items, { query = "", vault = "", trash = false } = {}) {
  const words = fold(query).split(/\s+/).filter(Boolean);
  return items.filter((it) => (trash || !it.trashed) && (!vault || it.vault === vault) && words.every((w) => it.hay.includes(w)));
}

export const DAY = 86400000;

/** Whole days since the export; 0 for today, or a clock that is wrong. */
export function age(made, now) { return Math.max(0, Math.floor((now - made) / DAY)); }

/** "123456" → "123 456" */
export function spaced(code) {
  const half = Math.ceil(code.length / 2);
  return `${code.slice(0, half)} ${code.slice(half)}`;
}

/** Why the page has to lock now (PUI-6), or "". Times in ms; hiddenAt is 0
 * while the window can be seen. Compared with the clock rather than counted,
 * so that a sleep counts, too. */
export function lockReason({ now, input, hiddenAt }) {
  if (hiddenAt && now - hiddenAt >= 60000) return "hidden";
  if (now - input >= 5 * 60000) return "idle";
  return "";
}
