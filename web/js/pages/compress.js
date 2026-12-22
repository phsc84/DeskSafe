// Compress page (SPEC-webui 6.3; behavior as SPEC-gui CP-1 to CP-4).

import * as api from "../api.js";
import { Page, showNotes, showPath } from "./base.js";
import { S } from "../strings.js";
import { size, plural, change, duration } from "../format.js";

export class CompressPage extends Page {
  constructor(app) {
    super(app, "compress");
    this.file = null;
    this.fileName = this.el.querySelector("[data-file-name]");
    this.filePath = this.el.querySelector("[data-file-path]");
    this.radios = [...this.el.querySelectorAll('input[name="level"]')];
    this.actions = { open: this.open, run: this.compress };
    this.update();
  }

  openAction() { return "open"; }
  primaryAction() { return "run"; }

  update() {
    if (this.file) {
      this.fileName.textContent = S.fileLine(this.file.name, plural(this.file.pages, S.unitPage), size(this.file.size));
      showPath(this.filePath, this.file);
      showNotes(this.el.querySelector("[data-file-notes]"), this.file);
    }
    for (const r of this.radios) r.disabled = this.app.busy;
    this.enable({ open: true, run: !!this.file });
  }

  load(info) {
    if (info.error) return this.result.error(S.failOpen(info.name), info.error);
    this.release([this.file]);
    this.file = info;
    this.result.clear();
    this.update();
  }

  async open() {
    const r = await this.dialog(() => api.openDialog(S.titleOpen, false));
    if (r) this.load(r.files[0]);
  }

  async drop(files) {
    const [ok, bad] = await this.uploadAll(files.slice(0, 1));
    if (ok.length) this.load(ok[0]);
    else if (bad.length) this.result.error(S.failOpen(bad[0].name), bad[0].error);
  }

  compress() {
    if (!this.file) return;
    const level = this.radios.find((r) => r.checked)?.value || "medium";
    this.runJob({
      saveTitle: S.titleSaveCompressed, near: this.file.handle, save: { suffix: "compressed" },
      request: { tool: "compress", inputs: [this.file.handle], options: { level } },
      running: S.runCompress, failText: S.failCompress,
      done: (j) => { // CP-4
        const r = j.result;
        let t = S.doneCompress(size(r.before), size(r.after), change(r.before, r.after), r.rewritten, r.seen, duration(j.ms));
        if (r.after >= r.before) t += S.doneNoGain;
        return t;
      },
    });
  }
}
