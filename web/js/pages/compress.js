// Compress page (SPEC-webui 6.3, CP-1 to CP-6): one PDF with a Save dialog, or
// several with an output folder, like the image pages.

import * as api from "../api.js";
import { BatchPage } from "./batch.js";
import { folderOf } from "./base.js";
import { experimental } from "../features.js";
import { S } from "../strings.js";
import { size, plural, count, change, duration } from "../format.js";

const pdfs = {
  noun: "PDFs", unit: S.unitFile, table: S.tableCompress,
  accept: /\.pdf$/i, dropText: S.dropPdfs, failDropText: S.failDrop, droppedNeedFolder: S.droppedPdfsNeedFolder,
  open: () => api.openDialog(S.titleAdd, true),
  upload: (f) => api.upload(f),
  columns: [
    { title: S.colNumber, width: 40, num: true },
    { title: S.colFile, width: 190 },
    { title: S.colPages, width: 56, num: true },
    { title: S.colSize, width: 70, num: true },
    { title: S.colResult, width: 150 },
    { title: S.colFolder, muted: true },
  ],
  cells: (f, i, result) => [String(i + 1), f.name, f.pages ? count(f.pages) : "", size(f.size), result, folderOf(f)],
  grid: experimental, // PD-6
  tile: (f) => {
    const [w, h] = f.sizes?.[0] || [];
    return { page: 1, w, h, sub: plural(f.pages || 0, S.unitPage) };
  },
};

export class CompressPage extends BatchPage {
  constructor(app) {
    super(app, "compress", pdfs);
    this.note = this.el.querySelector("[data-level-note]");
    this.rememberInputs();
  }

  level() { return this.el.querySelector('[data-opt="level"]:checked'); }

  options() { return { level: this.level().value }; }

  single() { return this.usable().length === 1; }

  moreInfo(files) {
    const signed = files.filter((f) => f.signed).length;
    return signed ? S.mergeSigned(plural(signed, S.unitFile), signed === 1) : "";
  }

  update() {
    super.update();
    this.outBox.hidden = this.usable().length < 2;
    if (this.note) this.note.textContent = this.level().dataset.detail;
  }

  /** One file: the Save dialog, and more about the result (CP-3, CP-4). */
  async run() {
    if (!this.single()) return super.run();
    const [f] = this.usable();
    this.results = null;
    await this.runJob({
      saveTitle: S.titleSaveCompressed, near: f.handle, save: { suffix: "compressed" },
      request: { tool: "compress", inputs: [f.handle], options: this.options() },
      running: S.runCompress, failText: S.failCompress,
      onPoll: ({ progress: p }) => { if (p?.total > 1) this.result.progress(p.done / p.total, S.runPictures(p.done, p.total)); },
      done: (j) => {
        const r = j.result;
        this.results = new Map([[f.handle, { after: r.after }]]);
        this.table.set(this.files, this.table.selection());
        let t = S.doneCompress(size(r.before), size(r.after), change(r.before, r.after), r.rewritten, r.seen, duration(j.ms));
        if (r.after >= r.before) t += S.doneNoGain;
        return t;
      },
    });
  }
}
