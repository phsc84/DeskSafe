// Archive (PDF/A) page (docs/SPEC-pdfa.md section 7): open a PDF, see what
// the analysis found, convert, cancel.

import * as api from "../api.js";
import { Page, showPath } from "./base.js";
import { S } from "../strings.js";
import { short } from "../result.js";
import { size, plural, duration } from "../format.js";

const NOTE_KEY = "desksafe-pdfa-note"; // PU-6: dismissed for this session

export class ArchivePage extends Page {
  constructor(app) {
    super(app, "pdfa");
    this.file = null;
    this.analysis = null;
    this.jobId = null;
    this.fileName = this.el.querySelector("[data-file-name]");
    this.filePath = this.el.querySelector("[data-file-path]");
    this.fileInfo = this.el.querySelector("[data-file-info]");
    this.notes = this.el.querySelector("[data-notes]");
    this.actions = { open: this.open, run: this.convert, cancel: this.cancel };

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

  /** Cancel works while the page is busy; every other action doesn't. */
  do(action) {
    if (action === "cancel") return this.cancel();
    return super.do(action);
  }

  update() {
    if (this.file) {
      this.fileName.textContent = S.fileLine(this.file.name, plural(this.analysis?.pages || this.file.pages || 0, S.unitPage), size(this.file.size));
      showPath(this.filePath, this.file);
    }
    const blocked = !!this.analysis?.blocking?.length;
    this.enable({ open: true, run: !!this.file && !!this.analysis && !blocked });
    const c = this.buttons.cancel;
    c.hidden = !this.jobId;
    c.disabled = !this.jobId;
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
    const r = await this.dialog(() => api.saveDialog(S.titleSavePdfa, this.file.handle, { suffix: "pdfa" })); // PU-3
    if (!r) return;
    this.result.running(S.runPdfa); // PU-4
    this.app.setBusy(true);
    try {
      const job = await api.runJob(
        { tool: "pdfa", inputs: [this.file.handle], output: r.output.handle },
        (id) => { this.jobId = id; this.update(); });
      if (job.state === "done") { // PU-5, CK-2
        const res = job.result;
        let text = S.donePdfa(size(res.before), size(res.after), plural(res.pages, S.unitPage), duration(job.ms));
        text += res.failed?.length ? S.pdfaChecksFailed(res.failed.join(", ")) : S.pdfaChecksPassed;
        this.result.ok(text, job.output);
      } else if (job.error === "Cancelled.") {
        this.result.error(S.cancelled);
      } else {
        this.result.error(`${S.failPdfa} ${short(job.error)}`, job.error);
      }
    } catch (e) {
      this.fail(S.failPdfa, e);
    } finally {
      this.jobId = null;
      this.app.setBusy(false);
    }
  }

  cancel() {
    if (this.jobId) api.cancelJob(this.jobId).catch(() => {});
  }
}
