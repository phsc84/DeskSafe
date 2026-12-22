// Archive (PDF/A) page (docs/SPEC-pdfa.md section 7): open a PDF, see what
// the analysis found, convert, cancel.

import * as api from "../api.js";
import { Page, showPath } from "./base.js";
import { S } from "../strings.js";
import { size, plural, duration } from "../format.js";

const NOTE_KEY = "desksafe-pdfa-note"; // PU-6: dismissed for this session

export class ArchivePage extends Page {
  constructor(app) {
    super(app, "pdfa");
    this.file = null;
    this.analysis = null;
    this.fileName = this.el.querySelector("[data-file-name]");
    this.filePath = this.el.querySelector("[data-file-path]");
    this.fileInfo = this.el.querySelector("[data-file-info]");
    this.notes = this.el.querySelector("[data-notes]");
    this.actions = { open: this.open, run: this.convert };

    const note = this.el.querySelector("[data-note]");
    try { note.hidden = sessionStorage.getItem(NOTE_KEY) === "1"; } catch { /* storage unavailable */ }
    note.querySelector("button").addEventListener("click", () => {
      note.hidden = true;
      try { sessionStorage.setItem(NOTE_KEY, "1"); } catch { /* storage unavailable */ }
    });
    this.update();
  }

  openAction() { return "open"; }
  primaryAction() { return "run"; }

  update() {
    if (this.file) {
      this.fileName.textContent = S.fileLine(this.file.name, plural(this.analysis?.pages || this.file.pages || 0, S.unitPage), size(this.file.size));
      showPath(this.filePath, this.file);
    }
    const blocked = !!this.analysis?.blocking?.length;
    this.enable({ open: true, run: !!this.file && !!this.analysis && !blocked });
  }

  /** PU-1, PU-2: file line, analysis line, warnings or the blocking reason. */
  render() {
    const a = this.analysis;
    this.fileInfo.textContent = a ? S.pdfaLine(a.version, a.pdfa && S.pdfaClaim(a.pdfa)) : "";
    const items = a ? (a.blocking.length ? a.blocking : a.warnings) : [];
    this.notes.replaceChildren(...items.map((text) => {
      const li = document.createElement("li");
      li.textContent = text;
      return li;
    }));
    this.notes.classList.toggle("blocking", !!a?.blocking.length);
    this.notes.hidden = !items.length;
  }

  async load(info) {
    // A file pdfcpu can't read is still offered: Ghostscript repairs many (AN-2).
    this.release([this.file]);
    this.file = info;
    this.analysis = null;
    this.render();
    this.result.running(S.runAnalyze);
    this.app.setBusy(true);
    try {
      this.analysis = await api.analyze(info.handle);
      this.result.clear();
    } catch (e) {
      this.file = null;
      this.fail(S.failAnalyze, e);
    } finally {
      this.app.setBusy(false);
      this.render();
    }
  }

  async open() {
    const r = await this.dialog(() => api.openDialog(S.titleOpen, false));
    if (r) await this.load(r.files[0]);
  }

  async drop(files) {
    const [ok, bad] = await this.uploadAll(files.slice(0, 1));
    if (ok.length) await this.load(ok[0]);
    else if (bad.length) this.result.error(S.failOpen(bad[0].name), bad[0].error);
  }

  async convert() {
    if (!this.file || !this.analysis) return;
    await this.runJob({
      saveTitle: S.titleSavePdfa, near: this.file.handle, save: { suffix: "pdfa" }, // PU-3
      request: { tool: "pdfa", inputs: [this.file.handle] },
      running: S.runPdfa, failText: S.failPdfa, // PU-4
      done: (job) => { // PU-5, CK-2
        const res = job.result;
        return S.donePdfa(size(res.before), size(res.after), plural(res.pages, S.unitPage), duration(job.ms)) +
          (res.failed?.length ? S.pdfaChecksFailed(res.failed.join(", ")) : S.pdfaChecksPassed);
      },
    });
  }

  /** What other pages hand over (UX-3, UX-4). */
  take(files) { return this.load(files[0]); }
}
