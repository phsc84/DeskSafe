// A page that makes one output per listed file (docs/SPEC-images.md section 5):
// the list, the output choice and the run. The image pages and Compress add
// what they list and their options.

import * as api from "../api.js";
import * as L from "../lists.js";
import { Views } from "../views.js";
import { Page } from "./base.js";
import { S } from "../strings.js";
import { short } from "../result.js";
import { size, plural, duration } from "../format.js";

/** Puts the shared parts (#batch-common) into a page's section and the
 * tool's label on its run button; returns the id for Page. */
function build(id, noun) {
  const el = document.getElementById("page-" + id);
  const slot = el.querySelector("[data-common]");
  slot.replaceWith(document.getElementById("batch-common").content.cloneNode(true));
  for (const n of el.querySelectorAll("[data-noun]")) n.textContent = noun;
  const run = el.querySelector('button[data-action="run"]');
  run.append(el.querySelector("template[data-run-label]").content.cloneNode(true));
  run.dataset.key = run.querySelector("u").textContent.toLowerCase();
  // Radio groups need names unique to the page.
  for (const r of el.querySelectorAll("input[data-out]")) r.name = `${id}-out`;
  return id;
}

export class BatchPage extends Page {
  /**
   * @param kind what is listed: {noun, unit, table, accept, dropText,
   *   failDropText, droppedNeedFolder, open() → promise of {files}, upload(file) → promise,
   *   columns, cells(f, i, result) → cells, tile(f) → {w, h, page, sub}, grid: whether there are tiles}
   */
  constructor(app, id, kind) {
    super(app, build(id, kind.noun));
    this.kind = kind;
    this.tool = id;
    this.files = [];
    this.results = null; // per handle, after a run (IU-3)
    this.folder = null; // output folder {handle, folder}
    this.accept = kind.accept;
    this.dropText = kind.dropText;
    this.failDropText = kind.failDropText;

    this.hint = this.el.querySelector("[data-hint]");
    this.folderLabel = this.el.querySelector("[data-folder]");
    this.outBox = this.el.querySelector("[data-out-box]");
    this.out = [...this.el.querySelectorAll("input[data-out]")];
    for (const r of this.out) r.addEventListener("change", () => this.update());
    for (const i of this.el.querySelectorAll("[data-opt]")) i.addEventListener("input", () => this.update());

    const tip = (f) => {
      const r = this.results?.get(f.handle);
      const path = f.folder ? `${f.folder}\\${f.name}` : f.name;
      return [path, f.error, r?.error, r?.output && `→ ${r.output}`].filter(Boolean).join("\n");
    };
    this.table = new Views(this.el.querySelector("[data-table]"), {
      name: kind.table, columns: kind.columns,
      cells: (f, i) => kind.cells(f, i, this.resultCell(f)),
      tip, onChange: () => this.update(),
    }, kind.grid && { // SPEC-preview VU-13
      tile: (f) => {
        const r = this.results?.get(f.handle);
        const t = kind.tile(f);
        return {
          ...t, handle: f.handle, caption: f.name, error: f.error,
          mark: r ? (r.error ? "bad" : "ok") : "", tip: tip(f),
          label: [f.name, t.sub, f.error || r?.error].filter(Boolean).join(", "),
        };
      },
    });
    this.actions = {
      add: this.add, choose: this.choose, run: this.run,
      remove: () => this.edit((it, sel) => [L.remove(it, sel), []]),
      clear: () => this.edit(() => [[], []]),
    };
    this.update();
  }

  openAction() { return "add"; }
  primaryAction() { return "run"; }

  /** The Result column: an error, or what became of the file. */
  resultCell(f) {
    const r = this.results?.get(f.handle);
    if (f.error || r?.error) return { text: f.error || r.error, cls: "bad" };
    return r ? size(r.after) + (r.note ? ` · ${r.note}` : "") : "";
  }

  edit(f) {
    const [files, sel] = f(this.files, this.table.selection());
    this.release(this.files, files);
    this.files = files;
    this.table.set(files, sel);
    this.update();
  }

  /** Readable files: the ones a run processes (IU-2). */
  usable() { return this.files.filter((f) => !f.error); }

  /** Remembers the inputs marked with data-opt. */
  rememberInputs() {
    const by = {};
    for (const x of this.el.querySelectorAll("[data-opt]")) (by[x.dataset.opt] ||= []).push(x);
    this.remember(by);
    this.update();
  }

  /** The page's tool options for the job (section 5). */
  options() { return {}; }

  /** Whether the tool options are valid. */
  optionsValid() { return true; }

  update() {
    const n = this.files.length, sel = this.table.selection().length > 0;
    const ok = this.usable();
    this.hint.hidden = n > 0;
    this.table.host.hidden = n === 0;

    // OUT-2: dropped files need a folder.
    const dropped = this.files.some((f) => !f.folder);
    const [beside, inFolder] = this.out;
    beside.disabled = dropped || this.app.busy;
    inFolder.disabled = this.app.busy;
    if (dropped) inFolder.checked = true;
    this.folderLabel.textContent = this.folder?.folder || (dropped ? this.kind.droppedNeedFolder : S.noFolder);
    this.folderLabel.title = this.folder?.folder || "";
    for (const i of this.el.querySelectorAll("[data-opt]")) i.disabled = this.app.busy;

    const bad = n - ok.length;
    const total = ok.reduce((a, f) => a + f.size, 0);
    this.info.textContent = n ? S.infoImages(plural(ok.length, this.kind.unit), size(total)) + (bad ? S.infoUnreadable(bad) : "") + this.moreInfo(ok) : "";
    const outReady = beside.checked || !!this.folder;
    this.enable({
      add: true, remove: sel, clear: n > 0, choose: true,
      run: ok.length > 0 && (outReady || this.single()) && this.optionsValid(),
    });
  }

  /** More for the info line. */
  moreInfo() { return ""; }

  /** Whether the output is chosen in a Save dialog instead (CP-5). */
  single() { return false; }

  /** What other pages hand over (UX-3, UX-4). */
  take(files) { this.addFiles(files); }

  addFiles(infos, failed = []) {
    for (const f of failed) infos.push({ ...f, handle: `failed-${Math.random()}`, size: 0 });
    this.files.push(...infos);
    this.results = null;
    this.table.set(this.files, this.table.selection());
    this.update();
    this.result.clear();
  }

  async add() {
    const r = await this.dialog(() => this.kind.open());
    if (r) this.addFiles(r.files);
  }

  async drop(files) {
    this.app.setBusy(true);
    this.result.running(S.runOpen);
    const ok = [], bad = [];
    try {
      for (const f of files) {
        try { ok.push(await this.kind.upload(f)); } catch (e) {
          if (e.status === 0) { this.app.gone(); break; }
          bad.push({ name: f.name, error: e.message });
        }
      }
    } finally {
      this.app.setBusy(false);
    }
    this.addFiles(ok, bad);
  }

  async choose() {
    const r = await this.dialog(() => api.folderDialog(S.titleOutFolder));
    if (!r) return;
    this.folder = r.folder;
    this.out[1].checked = true;
    this.update();
  }

  async run() {
    const files = this.usable();
    if (!files.length) return;
    const output = this.out[0].checked ? "beside" : this.folder?.handle;
    if (!output) return;
    this.results = null;
    this.table.set(this.files, this.table.selection());
    this.result.progress(0, S.runImages(0, files.length));
    const job = await this.job({ tool: this.tool, inputs: files.map((f) => f.handle), output, options: this.options() },
      S.failImages(this.kind.noun), (j) => {
        const p = j.progress;
        if (p) this.result.progress(p.done / p.total, S.runImages(p.done, p.total, p.done < p.total ? p.current : ""));
      });
    if (job) this.show(job, files);
  }

  /** Result column and summary line (IU-3). */
  show(job, files) {
    const results = job.results || [];
    // Results come in input order; a cancelled run returns only the
    // finished ones, matched by name and order.
    this.results = new Map();
    let k = 0;
    for (const f of files) {
      if (k < results.length && results[k].name === f.name) this.results.set(f.handle, results[k++]);
    }
    this.table.set(this.files, this.table.selection());
    const res = job.result || {};
    if (job.state === "done") {
      let text = S.doneImages(res.processed, S.verb[this.tool], size(res.before), size(res.after), duration(job.ms));
      let tip;
      if (res.failed) {
        text += S.doneImagesFailed(res.failed);
        tip = results.filter((r) => r.error).map((r) => `${r.name}: ${r.error}`).join("\n");
      }
      if (res.processed) this.result.ok(text, job.output, { several: res.processed > 1 });
      else this.result.error(text, tip);
      if (tip && res.processed) this.el.querySelector("[data-result] .text").title = tip;
    } else if (job.error === "Cancelled.") {
      this.result.error(S.cancelledImages(res.processed || 0, this.kind.unit));
    } else {
      this.result.error(`${S.failImages(this.kind.noun)} ${short(job.error)}`, job.error);
    }
  }
}
