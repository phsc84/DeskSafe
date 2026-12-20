// Clean up tags (docs/SPEC-audio.md 5.0, 5.1): list MP3 and FLAC files,
// preview what the rules change (CL-6), clean up in place, Undo (AU-9).

import * as api from "../api.js";
import { Table } from "../table.js";
import { AudioPage, tagsCell } from "./audiobase.js";
import { S } from "../strings.js";
import { size, plural, duration } from "../format.js";
import { short } from "../result.js";

export class TagCleanPage extends AudioPage {
  constructor(app) {
    super(app, "tagclean");
    this.previewing = null; // {id, done}
    this.timer = 0;
    this.inputs = [...this.el.querySelectorAll("[data-opt]")];

    this.table = new Table(this.el.querySelector("[data-table]"), {
      name: S.tableAudio,
      columns: [
        { title: S.colNumber, width: 48, num: true },
        { title: S.colFile, width: 220 },
        { title: S.colFormat, width: 56 },
        { title: S.colTags, width: 150 },
        { title: S.colSize, width: 72, num: true },
        { title: S.colResult, width: 170 },
        { title: S.colFolder, muted: true },
      ],
      cells: (f) => [String(this.files.indexOf(f) + 1), f.name, f.format || "", tagsCell(f), size(f.size),
        this.resultCell(f), { text: `\u200E${f.folder}\u200E`, cls: "rn-folder" }],
      tip: (f) => [`${f.folder}\\${f.name}`, f.error, ...(f.warnings || []), this.rows.get(f.handle)?.error]
        .filter(Boolean).join("\n"),
      onChange: () => { this.showChanges(); this.update(); },
    });

    for (const el of this.inputs) {
      el.addEventListener(el.type === "text" ? "input" : "change", () => this.schedule(el.type === "text" ? 400 : 0));
    }
    this.actions = { ...this.baseActions(), run: this.run };
    this.loadOptions();
    this.update();
  }

  setOptions(o) {
    for (const el of this.inputs) {
      const v = o[el.dataset.opt];
      if (el.type === "checkbox") el.checked = !!v;
      else if (Array.isArray(v)) el.value = v.join(", ");
      else el.value = String(v ?? "");
    }
  }

  /** The page's options as CleanOptions (CL-1 to CL-5). */
  options() {
    const o = { tags: this.tags() };
    for (const el of this.inputs) {
      const k = el.dataset.opt;
      if (el.type === "checkbox") o[k] = el.checked;
      else if (k === "removeFields") o[k] = el.value.split(",").map((s) => s.trim()).filter(Boolean);
      else if (k === "id3v1") o[k] = el.value === "true";
      else o[k] = el.value;
    }
    return o;
  }

  listChanged() { this.ran = false; this.show(); this.schedule(0); }
  tagsSaved() { this.schedule(0); }

  resultCell(f) {
    if (f.error) return { text: f.error, cls: "bad" };
    const r = this.rows.get(f.handle);
    if (!r) return "";
    if (r.error) return { text: r.error, cls: "bad" };
    if (!r.changed) return { text: S.unchanged, cls: "muted" };
    if (this.ran) {
      const d = r.after - r.before;
      return S.audioChanged(d === 0 ? S.sameSize : `${d > 0 ? "+" : "−"}${size(Math.abs(d))}`);
    }
    return plural(r.changes?.length || 1, S.unitChange);
  }

  update() {
    const ok = this.usable(), sel = this.table.selection().length > 0;
    this.updateCommon(this.inputs);
    const toChange = ok.filter((f) => this.rows.get(f.handle)?.changed).length;
    this.info.textContent = this.infoText(this.previewing ? S.infoPreviewing : this.ran ? "" : S.infoToChange(toChange));
    this.enable({
      add: true, addFolder: true, remove: sel, clear: this.files.length > 0, undo: this.undoCount > 0,
      run: !this.ran && !this.previewing && toChange > 0,
    });
  }

  /** Previews again after a pause (CL-6); changes on the list or options
   * make the shown rows stale at once. */
  schedule(ms) {
    clearTimeout(this.timer);
    this.ran = false;
    this.timer = setTimeout(() => this.preview(), ms);
  }

  async preview() {
    if (this.app.busy) return this.schedule(300);
    await this.stopPreview();
    const files = this.usable();
    this.rows.clear();
    if (!files.length) return this.show();
    const mine = { id: null };
    this.previewing = mine;
    this.update();
    try {
      const job = await api.runJob({ handles: files.map((f) => f.handle), options: this.options() },
        (id) => { mine.id = id; },
        null,
        { path: "audio/clean/preview" });
      if (this.previewing !== mine) return;
      for (const r of job.audio || []) if (r.handle) this.rows.set(r.handle, r);
      if (job.state === "failed" && job.error !== "Cancelled.") this.result.error(`${S.failPreviewAudio} ${short(job.error)}`, job.error);
    } catch (e) {
      if (this.previewing === mine) {
        if (e.status === 409) return this.schedule(500); // another job is running
        this.fail(S.failPreviewAudio, e);
      }
    } finally {
      if (this.previewing === mine) {
        this.previewing = null;
        this.table.set(this.shown, this.table.selection());
        this.showChanges();
        this.update();
      }
    }
  }

  async stopPreview() {
    const p = this.previewing;
    if (!p) return;
    this.previewing = null;
    if (p.id) await api.cancelJob(p.id).catch(() => {});
  }

  async run() {
    const files = this.usable().filter((f) => this.rows.get(f.handle)?.changed);
    if (!files.length) return;
    clearTimeout(this.timer);
    await this.stopPreview();
    const job = await this.runFiles("audio/clean", files, { options: this.options() }, S.failAudio);
    if (job) {
      await this.finish(job, files, S.failAudio,
        (res, j) => S.doneAudio(res.changed || 0, size(res.before || 0), size(res.after || 0), duration(j.ms)));
    }
  }
}
