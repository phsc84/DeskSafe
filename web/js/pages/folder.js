// Folder mode of Archive (PDF/A) and Convert (docs/SPEC-folders.md): the
// source switch, the folder's options and scan, and starting the run.

import * as api from "../api.js";
import { ResultLine, short } from "../result.js";
import { runDialog } from "../rundialog.js";
import { scanLine, totals, heading } from "../foldertext.js";
import { deleteOriginals } from "../features.js";
import { S } from "../strings.js";
import { count } from "../format.js";

export class FolderPanel {
  /** Adds folder mode to a page; page.source is the panel from then on. */
  constructor(page, tool) {
    this.page = page;
    this.app = page.app;
    this.tool = tool;
    this.active = false;
    this.noDrop = true; // browsers give no path (FR-1)
    this.folder = this.outFolder = null;
    this.found = null; // the last scan's result
    this.scanning = false;
    this.stale = false; // the options changed since the last scan
    this.stop = false; // the scan was cancelled
    this.scanId = null;

    // The page's own parts for files, hidden in folder mode.
    this.filesParts = [...page.el.querySelectorAll(":scope > .view-bar, :scope > .body, :scope > .img-out, :scope > .bar, :scope > .result, [data-files-only]")];
    const clone = (id) => document.getElementById(id).content.firstElementChild.cloneNode(true);
    const sw = clone("folder-switch");
    page.el.querySelector(":scope > .desc").after(sw);
    this.switch = [...sw.querySelectorAll("input")];
    const el = this.el = clone("folder-panel");
    page.el.append(el);
    for (const x of el.querySelectorAll("[data-only]")) if (x.dataset.only !== tool) x.remove();
    if (!deleteOriginals) el.querySelector("[data-delete-line]").remove(); // FR-8a

    this.info = el.querySelector("[data-info]");
    this.result = new ResultLine(el.querySelector("[data-result]"));
    this.path = el.querySelector("[data-path]");
    this.outPath = el.querySelector("[data-out-folder]");
    this.out = [...el.querySelectorAll("[data-out]")];
    this.filter = [...el.querySelectorAll("[data-filter]")];
    this.box = {};
    for (const b of ["subfolders", "skip", "also", "gps", "delete"]) this.box[b] = el.querySelector(`input[data-${b}]`);
    const group = (list, name) => { for (const r of list) r.name = `${tool}-${name}`; };
    group(this.switch, "source");
    group(this.out, "folder-out");
    group(this.filter, "filter");

    this.actions = { choose: this.choose, chooseOut: this.chooseOut, run: this.run, cancel: this.cancelScan };
    this.buttons = {};
    for (const b of el.querySelectorAll("button[data-action]")) {
      this.buttons[b.dataset.action] = b;
      b.addEventListener("click", () => this.do(b.dataset.action));
    }
    for (const r of this.switch) r.addEventListener("change", () => this.setActive(r.value === "folder"));
    // Options that change which files a run has scan again (FR-4).
    const rescan = [...this.filter, ...this.out, this.box.subfolders, this.box.skip, ...page.el.querySelectorAll('[data-opt="format"]')];
    for (const i of rescan) i.addEventListener("change", () => this.scan());
    this.box.delete?.addEventListener("change", () => this.update());

    const update = page.update;
    page.update = () => { update.call(page); this.update(); };
    page.source = this;
    this.update();
  }

  openAction() { return "choose"; }
  primaryAction() { return "run"; }

  do(action) { if (!this.app.busy) this.actions[action]?.call(this); }

  drop() { this.result.error(S.failDropFolder); }

  /** Back to files, which another page hands over. */
  toFiles() {
    if (!this.active) return;
    this.switch.find((r) => r.value !== "folder").checked = true;
    this.setActive(false);
  }

  setActive(on) {
    this.active = on;
    for (const p of this.filesParts) p.hidden = on;
    this.el.hidden = !on;
    if (on) this.shown();
    else this.left();
  }

  /** The page is shown, or folder mode switched on. */
  shown() {
    if (this.box.delete) this.box.delete.checked = false; // FR-8: never remembered
    if (this.active && this.stale) this.scan();
    else this.update();
  }

  /** The page is left: an unfinished scan would block other tools (API-1);
   * it starts over when the page is shown again. */
  left() {
    if (!this.scanning) return;
    this.cancelScan();
    this.stale = true;
  }

  deleting() { return !!this.box.delete?.checked; }

  /** The output choice for the server, or null while its folder is missing. */
  output() { return this.out[0].checked ? "beside" : this.outFolder?.handle || null; }

  update() {
    const busy = this.app.busy;
    for (const r of this.switch) r.disabled = busy;
    for (const i of this.el.querySelectorAll("input")) i.disabled = busy;
    const show = (el, text) => {
      const bdi = document.createElement("bdi");
      bdi.textContent = text;
      el.replaceChildren(bdi);
      el.title = text;
    };
    show(this.path, this.folder?.folder || S.noFolder);
    show(this.outPath, this.outFolder?.folder || S.noFolder);

    if (!this.folder) this.info.textContent = S.noFolderYet;
    else if (!this.output()) this.info.textContent = S.needOutFolder;
    else if (this.found) this.info.textContent = scanLine(this.found);
    this.info.title = this.info.textContent;

    this.buttons.choose.disabled = this.buttons.chooseOut.disabled = busy;
    const run = this.buttons.run;
    run.disabled = busy || this.scanning || !this.found?.files || !this.output();
    const label = this.deleting() ? S.runFolderDelete : S.runFolder; // FR-12
    if (run.dataset.label !== label) {
      run.dataset.label = label;
      const i = label.indexOf("v"); // the access key
      const u = document.createElement("u");
      u.textContent = "v";
      run.replaceChildren(label.slice(0, i), u, label.slice(i + 1));
    }
    this.buttons.cancel.hidden = !this.scanning;
    this.buttons.cancel.disabled = !this.scanning;
  }

  async choose() {
    const r = await this.dialog(() => api.folderDialog(S.titleInFolder, "input"));
    if (!r) return;
    this.folder = r.folder;
    this.result.clear();
    await this.scan();
  }

  async chooseOut() {
    const r = await this.dialog(() => api.folderDialog(S.titleOutFolder));
    if (!r) return;
    this.outFolder = r.folder;
    this.out[1].checked = true;
    await this.scan();
  }

  async dialog(f) {
    this.app.setBusy(true);
    try {
      const r = await f();
      return r?.cancelled ? null : r;
    } catch (e) {
      this.fail(S.failDialog, e);
      return null;
    } finally {
      this.app.setBusy(false);
    }
  }

  /** What a scan and a run have in common (section 8). */
  request() {
    return {
      tool: this.tool, inputFolder: this.folder.handle, output: this.output(),
      subfolders: this.box.subfolders.checked, skipExisting: this.box.skip.checked,
      ...(this.box.also ? { alsoPdfa: this.box.also.checked } : {}),
      ...(this.filter.length ? { filter: this.filter.find((r) => r.checked).value } : {}),
      options: { ...this.page.options?.(), ...(this.box.gps ? { stripGPS: this.box.gps.checked } : {}) },
    };
  }

  /** Scans the folder (FR-4). Called again while scanning, it starts over
   * with the current options. */
  async scan() {
    this.found = null;
    this.stale = true;
    this.stop = false;
    if (this.scanning) { this.cancelJob(); return; }
    if (!this.active || !this.folder || !this.output()) { this.update(); return; }
    this.scanning = true;
    this.info.textContent = S.scanning("0");
    this.update();
    try {
      while (this.stale && !this.stop && this.output()) {
        this.stale = false;
        const job = await api.runJob(this.request(),
          (id) => { this.scanId = id; if (this.stale || this.stop) this.cancelJob(); },
          (j) => { if (j.progress) this.info.textContent = S.scanning(count(j.progress.done)); },
          { path: "scan" });
        this.scanId = null;
        if (this.stale) continue;
        if (job.state === "done") this.found = job.result;
        else if (job.error === "Cancelled.") this.info.textContent = S.scanCancelled;
        else {
          this.info.textContent = "";
          this.result.error(`${S.failScan} ${short(job.error)}`, job.error);
        }
      }
    } catch (e) {
      this.info.textContent = "";
      this.fail(S.failScan, e);
    } finally {
      this.scanning = false;
      this.scanId = null;
      this.update();
    }
  }

  cancelScan() { this.stop = true; this.cancelJob(); }

  cancelJob() { if (this.scanId) api.cancelJob(this.scanId).catch(() => {}); }

  async run() {
    if (this.buttons.run.disabled) return;
    const scan = this.found, deleting = this.deleting(), dlg = runDialog();
    this.result.clear();
    this.app.setBusy(true); // FR-14
    let job = null;
    try {
      let permanently = false;
      if (deleting) {
        const answer = await dlg.confirm(this.tool, scan);
        if (!answer) return;
        permanently = answer.permanently;
      }
      job = await dlg.run(this.tool, { ...this.request(), deleteOriginals: deleting, deletePermanently: permanently });
      const text = `${heading(job)}: ${totals(job, deleting).join(" · ")}`; // FR-23
      if (job.state === "done" && (job.progress.converted || !job.progress.failed)) this.result.ok(text, job.output);
      else this.result.error(text, job.error);
      this.el.querySelector("[data-result] .text").title = text; // it may be cut off
    } catch (e) {
      this.fail(S.failFolder, e);
    } finally {
      if (job && this.box.delete) this.box.delete.checked = false; // FR-8: off after each run
      this.app.setBusy(false);
      this.buttons.choose.focus();
    }
    if (job) await this.scan(); // what is left now
  }

  fail(text, e) {
    if (e?.status === 0) return this.app.gone();
    this.result.error(`${text} ${short(e?.message)}`.trim(), e?.message);
  }
}
