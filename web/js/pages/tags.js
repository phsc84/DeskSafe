// Edit tags (docs/SPEC-audio.md 5.0, 5.3): show and change the tags of one
// or many MP3 and FLAC files, including cover art. Changes stay on the page
// until Save (ED-7), which writes the changed files in place (section 4).

import * as api from "../api.js";
import { Table } from "../table.js";
import { AudioPage } from "./audiobase.js";
import { S } from "../strings.js";
import { duration } from "../format.js";

/** The standard fields of the panel, in order (ED-2); pairs share a row. */
const STANDARD = [
  ["TITLE"], ["ARTIST"], ["ALBUM"], ["ALBUM ARTIST"], ["DATE"],
  ["TRACKNUMBER", "TOTALTRACKS"], ["DISCNUMBER", "TOTALDISCS"],
  ["GENRE"], ["COMPOSER"], ["COMMENT"],
];
const STANDARD_NAMES = new Set(STANDARD.flat());
const NAME_RE = /^[A-Z0-9 _]{1,64}$/;
const SEP = "; "; // multiple values of one file (ED-2)
const FRONT = 3;

/** Columns (ED-1): what each shows, from the effective values. */
const COLUMNS = [
  { key: "#" }, { key: "file" }, { key: "TITLE" }, { key: "ARTIST" }, { key: "ALBUM" },
  { key: "track" }, { key: "DATE" }, { key: "folder" },
];

export class TagsPage extends AudioPage {
  constructor(app) {
    super(app, "tags");
    this.tagsOf = new Map(); // handle → {fields, pictures, id3v2, id3v1, error}
    this.edits = new Map(); // handle → {fields: Map NAME → values ([] removes), cover, removePictures, removeTypes: Set}
    this.sort = { k: -1, dir: 1 };
    this.images = new Map(); // picture key → object URL
    this.panel = this.el.querySelector("[data-editor]");
    this.numberDialog = this.el.querySelector("[data-number-dialog]");

    this.table = new Table(this.el.querySelector("[data-table]"), {
      name: S.tableAudio,
      columns: [
        { title: S.colNumber, width: 48, num: true, sort: true },
        { title: S.colFile, width: 200, sort: true },
        { title: S.colTitle, width: 170, sort: true },
        { title: S.colArtist, width: 140, sort: true },
        { title: S.colAlbum, width: 140, sort: true },
        { title: S.colTrack, width: 64, num: true, sort: true },
        { title: S.colDate, width: 84, sort: true },
        { title: S.colFolder, muted: true, sort: true },
      ],
      cells: (f) => COLUMNS.map((c) => this.cell(f, c.key)),
      tip: (f) => [`${f.folder}\\${f.name}`, f.error || this.tagsOf.get(f.handle)?.error, ...(f.warnings || []),
        this.rows.get(f.handle)?.error].filter(Boolean).join("\n"),
      onChange: () => { this.renderPanel(); this.update(); },
      onSort: (k) => this.sortBy(k),
    });

    this.actions = { ...this.baseActions(), run: this.save, number: this.openNumber };
    this.setupNumberDialog();
    addEventListener("beforeunload", (e) => { if (this.unsaved()) e.preventDefault(); }); // ED-7
    this.loadOptions();
    this.update();
  }

  // --- Data -------------------------------------------------------------

  usable() { return this.files.filter((f) => !f.error && this.tagsOf.has(f.handle) && !this.tagsOf.get(f.handle).error); }

  /** The values of field name in file f, with unsaved changes. */
  values(f, name) {
    const e = this.edits.get(f.handle)?.fields;
    if (e?.has(name)) return e.get(name);
    const fl = this.tagsOf.get(f.handle)?.fields.find((x) => x.name.toUpperCase() === name);
    return fl ? fl.values : [];
  }

  value(f, name) { return this.values(f, name).join(SEP); }

  /** The pictures of f after the unsaved changes: [{type, key, info}]. */
  pictures(f) {
    const t = this.tagsOf.get(f.handle);
    const e = this.edits.get(f.handle);
    let list = (t?.pictures || []).map((p) => ({ type: p.type, key: `${f.handle}:${p.index}`, info: p }));
    if (e?.removePictures) list = [];
    if (e?.removeTypes?.size) list = list.filter((p) => !e.removeTypes.has(p.type));
    if (e?.cover) {
      list = list.filter((p) => p.type !== FRONT);
      list.unshift({ type: FRONT, key: e.cover.handle, info: e.cover.picture, pending: true });
    }
    return list;
  }

  changed(f) { return this.edits.has(f.handle); }
  unsaved() { return this.files.filter((f) => this.changed(f)).length; }

  edit(f) {
    let e = this.edits.get(f.handle);
    if (!e) {
      e = { fields: new Map(), cover: null, removePictures: false, removeTypes: new Set() };
      this.edits.set(f.handle, e);
    }
    return e;
  }

  /** Sets a field in files; an unchanged result drops the edit again. */
  setField(files, name, values) {
    for (const f of files) {
      const e = this.edit(f);
      const before = this.tagsOf.get(f.handle)?.fields.find((x) => x.name.toUpperCase() === name)?.values || [];
      if (same(before, values)) e.fields.delete(name);
      else e.fields.set(name, values);
      this.tidy(f);
    }
  }

  /** Forgets an edit that changes nothing any more. */
  tidy(f) {
    const e = this.edits.get(f.handle);
    if (e && !e.fields.size && !e.cover && !e.removePictures && !e.removeTypes.size) this.edits.delete(f.handle);
  }

  cell(f, key) {
    const mark = this.changed(f) ? "● " : "";
    switch (key) {
      case "#": return String((this.pos?.get(f.handle) ?? 0) + 1);
      case "file":
        if (f.error) return { text: f.name, cls: "bad" };
        return mark ? { text: mark + f.name, cls: "tg-changed" } : f.name;
      case "track": {
        const n = this.value(f, "TRACKNUMBER"), t = this.value(f, "TOTALTRACKS");
        return n && t ? `${n}/${t}` : n;
      }
      case "folder": return { text: `\u200E${f.folder}\u200E`, cls: "rn-folder" };
      default: return this.value(f, key);
    }
  }

  sortBy(k) {
    this.sort = { k, dir: this.sort.k === k ? -this.sort.dir : 1 };
    this.table.sorted(k, this.sort.dir > 0 ? "ascending" : "descending");
    this.show();
  }

  order(files) {
    const { k, dir } = this.sort;
    if (k < 0) return files;
    const key = COLUMNS[k].key;
    const text = (f) => {
      const c = this.cell(f, key);
      return (typeof c === "string" ? c : c.text).replace(/^● /, "");
    };
    const coll = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
    if (key === "#") return files.sort((a, b) => (this.pos.get(a.handle) - this.pos.get(b.handle)) * dir);
    return files.sort((a, b) => {
      const x = text(a), y = text(b);
      if (!x || !y) return !x - !y; // empty last
      return coll.compare(x, y) * dir;
    });
  }

  selected() {
    return this.table.selection().map((i) => this.shown[i]).filter((f) => f && !f.error && this.tagsOf.get(f.handle) && !this.tagsOf.get(f.handle).error);
  }

  /** The list with row numbers worked out once (# column). */
  show() {
    this.pos = new Map(this.files.map((f, i) => [f.handle, i]));
    super.show();
  }

  /** The panel takes the place of the changes list (ED-2). */
  showChanges() { this.renderPanel(); }

  // --- Loading ------------------------------------------------------------

  listChanged() {
    this.ran = false;
    for (const h of [...this.edits.keys()]) if (!this.files.some((f) => f.handle === h)) this.edits.delete(h);
    this.loadTags(this.files.filter((f) => !f.error && !this.tagsOf.has(f.handle)));
  }

  async loadTags(files) {
    if (files.length) {
      try {
        const r = await api.audioTags(files.map((f) => f.handle));
        for (const it of r.items) this.tagsOf.set(it.handle, it);
      } catch (e) {
        this.fail(S.failTagsLoad, e);
      }
    }
    this.show();
  }

  /** Leaving the page or Clear with unsaved changes asks first (ED-7). */
  confirmDiscard() {
    const k = this.unsaved();
    if (!k || confirm(S.discardTags(k))) {
      this.edits.clear();
      return true;
    }
    return false;
  }

  confirmLeave() {
    if (this.app.busy) return true;
    const ok = this.confirmDiscard();
    if (ok) this.show();
    return ok;
  }

  clear() {
    if (!this.confirmDiscard()) return;
    super.clear();
  }

  // --- The panel (ED-2 to ED-6) -----------------------------------------------

  renderPanel() {
    const files = this.selected();
    this.panel.replaceChildren();
    this.panel.hidden = !files.length;
    if (!files.length) return;
    const head = el("p", "au-changes-title", files.length === 1 ? S.tagsOfOne(files[0].name) : S.tagsOfMany(files.length));
    const grid = el("div", "tg-grid");
    for (const names of STANDARD) grid.append(this.fieldRow(files, names));
    const others = new Set();
    for (const f of files) {
      for (const name of this.allNames(f)) if (!STANDARD_NAMES.has(name)) others.add(name);
    }
    for (const name of [...others].sort()) grid.append(this.fieldRow(files, [name]));
    grid.append(this.addFieldRow(files, grid));
    const fields = el("div", "tg-fields");
    fields.append(head, grid);
    this.panel.append(fields, this.coverBox(files));
    this.disablePanel();
  }

  allNames(f) {
    const names = new Set((this.tagsOf.get(f.handle)?.fields || []).map((x) => x.name.toUpperCase()));
    for (const [n, v] of this.edits.get(f.handle)?.fields || []) {
      if (v.length) names.add(n);
      else names.delete(n);
    }
    return names;
  }

  /** One row: label, input(s), ✕ (ED-2, ED-3), hints (ED-4). */
  fieldRow(files, names) {
    const row = el("div", "tg-row");
    const label = el("label", "tg-label", fieldLabel(names[0]));
    const box = el("div", "tg-inputs");
    const hint = el("p", "tg-hint");
    names.forEach((name, i) => {
      const input = document.createElement("input");
      input.type = "text";
      input.spellcheck = false;
      input.autocomplete = "off";
      input.dataset.field = name;
      input.setAttribute("aria-label", fieldLabel(name));
      if (i === 0) input.id = `tg-${name.replace(/\W/g, "-")}`, label.htmlFor = input.id;
      else box.append(el("span", "tg-of", S.of));
      const vals = new Set(files.map((f) => this.value(f, name)));
      const multi = vals.size > 1;
      input.value = multi ? "" : [...vals][0];
      input.placeholder = multi ? S.multipleValues : "";
      input.className = names.length > 1 && i > 0 ? "tg-short" : names.length > 1 ? "tg-mid" : "";
      input.addEventListener("input", () => {
        const v = input.value;
        if (multi && v === "") this.revert(files, name); // untouched again: each file keeps its value
        else this.setField(files, name, split(v));
        this.showHint(hint, files, names);
        this.update();
      });
      input.addEventListener("change", () => this.refreshRows());
      box.append(input);
    });
    const x = el("button", "tg-x", "✕");
    x.type = "button";
    x.title = S.removeField(fieldLabel(names[0]));
    x.setAttribute("aria-label", x.title);
    x.addEventListener("click", () => {
      for (const name of names) this.setField(files, name, []);
      this.refreshRows();
      this.renderPanel();
    });
    row.append(label, box, x, hint);
    this.showHint(hint, files, names);
    return row;
  }

  /** Puts a field of files back to what they have (a ‹multiple values›
   * field that was typed into and emptied again). */
  revert(files, name) {
    for (const f of files) {
      this.edits.get(f.handle)?.fields.delete(name);
      this.tidy(f);
    }
  }

  /** Hints that never block saving (ED-4). */
  showHint(hint, files, names) {
    const out = [];
    for (const name of names) {
      const vals = files.map((f) => this.value(f, name)).filter(Boolean);
      if (!vals.length) continue;
      if (name === "DATE") {
        if (vals.some((v) => !/^\d{4}(-\d{2}(-\d{2})?)?$/.test(v))) out.push(S.hintDate);
        else if (vals.some((v) => v.length > 4) && files.some((f) => this.tagsOf.get(f.handle)?.id3v2 === 3)) out.push(S.hintV23Date);
      }
      if (/^(TRACKNUMBER|TOTALTRACKS|DISCNUMBER|TOTALDISCS)$/.test(name) && vals.some((v) => !/^\d+$/.test(v))) out.push(S.hintNumber);
      const v1 = { TITLE: 30, ARTIST: 30, ALBUM: 30, COMMENT: 28 }[name];
      if (v1 && files.some((f) => this.tagsOf.get(f.handle)?.id3v1 && utf8Length(this.value(f, name)) > v1)) out.push(S.hintID3v1(v1));
    }
    hint.textContent = [...new Set(out)].join(" ");
    hint.hidden = !out.length;
  }

  addFieldRow(files, grid) {
    const row = el("div", "tg-row tg-add");
    const input = document.createElement("input");
    input.type = "text";
    input.placeholder = S.newFieldName;
    input.setAttribute("aria-label", S.newFieldName);
    input.spellcheck = false;
    const b = el("button", "", S.addField);
    b.type = "button";
    const hint = el("p", "tg-hint");
    hint.hidden = true;
    const add = () => {
      const name = input.value.trim().toUpperCase();
      if (!NAME_RE.test(name)) {
        hint.textContent = S.badFieldName;
        hint.hidden = false;
        return;
      }
      const existing = this.panel.querySelector(`input[data-field="${CSS.escape(name)}"]`);
      if (existing) { existing.focus(); return; }
      const r = this.fieldRow(files, [name]);
      grid.insertBefore(r, row);
      r.querySelector("input").focus();
      input.value = "";
      hint.hidden = true;
    };
    b.addEventListener("click", add);
    input.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); add(); } });
    row.append(el("span", "tg-label", ""), input, b, hint);
    return row;
  }

  /** Cover art of the selection (ED-6). */
  coverBox(files) {
    const box = el("div", "tg-cover");
    const lists = files.map((f) => this.pictures(f));
    const shown = lists.map((l) => l.find((p) => p.type === FRONT) || l[0] || null);
    const keyOf = (p) => (p ? p.info.hash : "");
    const same = shown.every((p) => keyOf(p) === keyOf(shown[0]));
    const img = el("div", "tg-img");
    let caption;
    if (!same) {
      img.textContent = S.multipleValues;
      caption = S.multipleValues;
    } else if (!shown[0]) {
      img.textContent = S.noPicture;
      caption = "";
    } else {
      const p = shown[0];
      caption = `${pictureType(p.type)} · ${p.info.width && p.info.height ? `${p.info.width}×${p.info.height} ` : ""}${mimeName(p.info.mime)}`;
      this.showImage(img, p, files[0]);
    }
    const buttons = el("div", "tg-cover-buttons");
    const replace = button(S.replaceCover, () => this.replaceCover(files));
    const remove = button(S.removePictures, () => {
      for (const f of files) {
        const e = this.edit(f);
        e.removePictures = this.tagsOf.get(f.handle)?.pictures.length > 0;
        e.cover = null;
        e.removeTypes.clear();
        this.tidy(f);
      }
      this.refreshRows();
      this.renderPanel();
    });
    remove.disabled = lists.every((l) => !l.length);
    const saveAs = button(S.savePicture, () => this.savePicture(files[0], shown[0]));
    saveAs.disabled = !(same && shown[0] && !shown[0].pending);
    buttons.append(replace, remove, saveAs);
    box.append(img, el("p", "tg-caption", caption), buttons);

    // Other picture types, removable one by one.
    const types = new Map();
    for (const l of lists) for (const p of l) if (p.type !== FRONT) types.set(p.type, p);
    if (types.size) {
      const ul = el("ul", "tg-others");
      for (const [type, p] of types) {
        const li = el("li", "", `${pictureType(type)} · ${mimeName(p.info.mime)} `);
        const x = button("✕", () => {
          for (const f of files) { this.edit(f).removeTypes.add(type); this.tidy(f); }
          this.refreshRows();
          this.renderPanel();
        });
        x.className = "tg-x";
        x.title = S.removePictureType(pictureType(type));
        x.setAttribute("aria-label", x.title);
        li.append(x);
        ul.append(li);
      }
      box.append(ul);
    }
    return box;
  }

  async showImage(box, p, f) {
    let url = this.images.get(p.key);
    if (!url) {
      try {
        const [handle, i] = p.pending ? [p.key, ""] : [f.handle, String(p.info.index)];
        url = await api.audioPicture(handle, i);
        this.images.set(p.key, url);
      } catch {
        box.textContent = S.pictureUnreadable;
        return;
      }
    }
    const img = document.createElement("img");
    img.alt = pictureType(p.type);
    img.src = url;
    box.replaceChildren(img);
  }

  async replaceCover(files) {
    const r = await this.dialog(() => api.audioCover(S.titleCover));
    if (!r) return;
    for (const f of files) {
      const e = this.edit(f);
      e.cover = r.cover;
    }
    this.refreshRows();
    this.renderPanel();
  }

  async savePicture(f, p) {
    if (!p) return;
    const r = await this.dialog(() => api.audioPictureSave(f.handle, p.info.index, S.titleSavePicture));
    if (r) this.result.ok(S.savedPicture(r.output.name), r.output);
  }

  disablePanel() {
    for (const c of this.panel.querySelectorAll("input, button")) c.disabled = this.app.busy;
  }

  /** Redraws the rows (values and marks) but keeps the selection. */
  refreshRows() {
    this.table.set(this.shown, this.table.selection());
    this.update();
  }

  // --- Number tracks (ED-5) -----------------------------------------------

  setupNumberDialog() {
    const d = this.numberDialog;
    d.querySelector("form").addEventListener("submit", (e) => {
      e.preventDefault();
      const start = Math.max(0, parseInt(d.querySelector("[data-start]").value, 10) || 1);
      const total = d.querySelector("[data-total]").checked;
      const files = this.selected();
      files.forEach((f, i) => {
        this.setField([f], "TRACKNUMBER", [String(start + i)]);
        if (total) this.setField([f], "TOTALTRACKS", [String(files.length)]);
      });
      d.close();
      this.refreshRows();
      this.renderPanel();
    });
    d.querySelector("[data-cancel]").addEventListener("click", () => d.close());
  }

  openNumber() {
    const n = this.selected().length;
    if (!n) return;
    this.numberDialog.querySelector("[data-count]").textContent = S.numberCount(n);
    this.numberDialog.showModal();
  }

  // --- Update, Save --------------------------------------------------------

  update() {
    const sel = this.selected().length;
    this.updateCommon([]);
    const k = this.unsaved();
    this.info.textContent = this.infoText(k ? S.infoUnsaved(k) : "");
    this.enable({
      add: true, addFolder: true, remove: this.table.selection().length > 0, clear: this.files.length > 0,
      undo: this.undoCount > 0 && !k, run: k > 0, number: sel > 1,
    });
    if (this.panel) this.disablePanel();
  }

  async save() {
    const files = this.files.filter((f) => this.changed(f));
    if (!files.length) return;
    const edits = files.map((f) => {
      const e = this.edits.get(f.handle);
      return {
        handle: f.handle,
        fields: [...e.fields].map(([name, values]) => ({ name, values })),
        removePictures: e.removePictures,
        removeTypes: [...e.removeTypes],
        cover: e.cover?.handle || "",
      };
    });
    document.activeElement?.blur?.();
    const keep = new Set(this.selected().map((f) => f.handle));
    const job = await this.runFiles("audio/save", files, { edits }, S.failSaveTags);
    if (!job) return;
    // Files that were written or needed nothing keep no edit; failed ones
    // keep theirs, so nothing typed is lost.
    for (const r of job.audio || []) if (r.handle && !r.error && (r.changed || r.note)) this.edits.delete(r.handle);
    await this.finish(job, files, S.failSaveTags, (res, j) => S.doneSaveTags(res.changed || 0, duration(j.ms)));
    await this.loadTags(files);
    const sel = this.shown.flatMap((f, i) => (keep.has(f.handle) ? [i] : []));
    if (sel.length) { this.table.set(this.shown, sel); this.renderPanel(); this.update(); }
  }

  async undo() {
    if (this.unsaved()) return;
    this.tagsOf.clear(); // reloaded by listChanged after the undo
    await super.undo();
  }
}

// --- Helpers ----------------------------------------------------------------

function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

function button(text, onClick) {
  const b = el("button", "", text);
  b.type = "button";
  b.addEventListener("click", onClick);
  return b;
}

function same(a, b) { return a.length === b.length && a.every((v, i) => v === b[i]); }

/** "a; b" → ["a", "b"] (ED-2). */
function split(v) { return v.split(";").map((s) => s.trim()).filter(Boolean); }

function utf8Length(s) { return new TextEncoder().encode(s).length; }

const LABELS = {
  TITLE: "Title", ARTIST: "Artist", ALBUM: "Album", "ALBUM ARTIST": "Album artist", DATE: "Date",
  TRACKNUMBER: "Track", TOTALTRACKS: "Total tracks", DISCNUMBER: "Disc", TOTALDISCS: "Total discs",
  GENRE: "Genre", COMPOSER: "Composer", COMMENT: "Comment",
};

function fieldLabel(name) { return LABELS[name] || name; }

const TYPES = { 0: "Other", 1: "File icon", 2: "Other icon", 3: "Front cover", 4: "Back cover", 5: "Leaflet", 6: "Media",
  7: "Lead artist", 8: "Artist", 9: "Conductor", 10: "Band", 11: "Composer", 12: "Lyricist", 13: "Recording location",
  14: "During recording", 15: "During performance", 16: "Screen capture", 17: "Bright coloured fish", 18: "Illustration",
  19: "Band logo", 20: "Publisher logo" };

function pictureType(t) { return TYPES[t] || `Picture type ${t}`; }

function mimeName(m) { return (m || "").replace(/^image\//, "").toUpperCase().replace("JPG", "JPEG"); }
