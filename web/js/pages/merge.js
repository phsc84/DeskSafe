// Merge page (SPEC-webui 6.1; behavior as SPEC-gui MG-1 to MG-6).

import * as api from "../api.js";
import * as L from "../lists.js";
import { Views } from "../views.js";
import { experimental } from "../features.js";
import { ListPage } from "./listpage.js";
import { folderOf } from "./base.js";
import { S } from "../strings.js";
import { size, plural, count, duration } from "../format.js";

export class MergePage extends ListPage {
  constructor(app) {
    super(app, "merge");
    this.known = []; // files the server keeps for this page
    this.merged = null; // the list that was merged last
    this.hint = this.el.querySelector("[data-hint]");
    this.optimize = this.el.querySelector("[data-optimize]"); // MG-7
    this.table = new Views(this.el.querySelector("[data-table]"), {
      name: S.tableFiles,
      columns: [
        { title: S.colNumber, width: 40, num: true },
        { title: S.colFile, width: 230 },
        { title: S.colPages, width: 64, num: true },
        { title: S.colSize, width: 80, num: true },
        { title: S.colFolder, muted: true },
      ],
      cells: (f, i) => [String(i + 1), f.name, count(f.pages), size(f.size), folderOf(f)],
      tip: (f) => (f.folder ? `${f.folder}\\${f.name}` : f.name),
      onChange: () => this.update(),
    }, experimental && { // SPEC-preview VU-12
      tile: (f, i) => {
        const [w, h] = f.sizes?.[0] || [];
        const pages = plural(f.pages, S.unitPage);
        return {
          handle: f.handle, page: 1, w, h, caption: S.tileFile(i + 1, f.name), sub: pages,
          label: S.tileFileLabel(f.name, i + 1, pages), tip: f.folder ? `${f.folder}\\${f.name}` : f.name,
        };
      },
      onReorder: (sel, to) => { if (!this.app.busy) this.edit((o) => L.moveTo(o, sel, to)); },
    });
    this.actions = {
      add: this.add, undo: () => this.step("undo"), redo: () => this.step("redo"), up: () => this.edit(L.moveUp), down: () => this.edit(L.moveDown),
      remove: () => this.edit((it, sel) => [L.remove(it, sel), []]),
      clear: () => this.edit(() => [[], []]), run: this.merge,
    };
    this.remember({ optimize: [this.optimize] });
    this.update();
  }

  openAction() { return "add"; }
  primaryAction() { return "run"; }

  show(list, sel) {
    super.show(list, sel);
    // Files in no state that Undo or Redo could bring back.
    const kept = [...new Set([list, ...this.history.states().map(([l]) => l)].flat())];
    this.release(this.known, kept);
    this.known = kept;
  }

  /** Closing asks first while there are files that weren't merged. */
  unsaved() { return this.list.length >= 2 && this.list !== this.merged; }

  update() {
    const n = this.list.length, sel = this.table.selection().length > 0;
    this.hint.hidden = n > 0;
    this.table.host.hidden = n === 0;
    const pages = this.list.reduce((a, f) => a + f.pages, 0);
    const signed = this.list.filter((f) => f.signed).length;
    this.info.textContent = n ? S.infoMerge(plural(n, S.unitFile), plural(pages, S.unitPage)) +
      (signed ? S.mergeSigned(plural(signed, S.unitFile), signed === 1) : "") : "";
    this.info.title = this.info.textContent;
    this.optimize.disabled = this.app.busy;
    this.enable({ ...this.steps(), add: true, up: sel, down: sel, remove: sel, clear: n > 0, run: n >= 2 }); // MG-4
  }

  /** Appends readable files; names the unreadable ones (MG-2). */
  addFiles(infos, failed = []) {
    for (const f of infos) if (f.protected) f.error = S.protectedPdf;
    for (const f of infos) if (f.error) failed.push({ name: f.name, error: f.error });
    this.edit((list, sel) => [[...list, ...infos.filter((f) => !f.error)], sel]);
    if (failed.length) {
      this.result.error(S.failSkipped(plural(failed.length, S.unitFile), failed.length === 1),
        failed.map((f) => `${f.name}: ${f.error}`).join("\n"));
    } else this.result.clear();
  }

  /** What other pages hand over (UX-3, UX-4). */
  take(files) { this.addFiles(files); }

  async add() {
    const r = await this.dialog(() => api.openDialog(S.titleAdd, true));
    if (r) this.addFiles(r.files);
  }

  async drop(files) {
    const [ok, bad] = await this.uploadAll(files);
    this.addFiles(ok, bad);
  }

  merge() {
    const files = this.list;
    if (files.length < 2) return;
    this.runJob({
      saveTitle: S.titleSaveMerged, near: files[0].handle, save: { name: "merged.pdf" },
      request: { tool: "merge", inputs: files.map((f) => f.handle), options: { optimize: this.optimize.checked } },
      running: S.runMerge, failText: S.failMerge,
      done: (j) => {
        this.merged = files;
        return S.doneMerge(plural(files.length, S.unitFile), j.output.name, duration(j.ms));
      },
    });
  }
}
