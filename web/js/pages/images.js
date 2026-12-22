// The image pages Convert, Resize and Compress (docs/SPEC-images.md
// section 5). They share the list, output choice and batch run; each adds
// its own options.

import * as api from "../api.js";
import * as L from "../lists.js";
import { Views } from "../views.js";
import { Page, folderOf } from "./base.js";
import { S } from "../strings.js";
import { short } from "../result.js";
import { size, plural, duration } from "../format.js";

const IMAGE_FILES = /\.(heic|heif|webp|jpe?g|png|gif|bmp|tiff?)$/i; // IU-1

/** Puts the shared parts (#image-common) into a page's section and the
 * tool's label on its run button; returns the id for Page. */
function build(id) {
  const el = document.getElementById("page-" + id);
  const slot = el.querySelector("[data-common]");
  slot.replaceWith(document.getElementById("image-common").content.cloneNode(true));
  const run = el.querySelector('button[data-action="run"]');
  run.append(el.querySelector("template[data-run-label]").content.cloneNode(true));
  run.dataset.key = run.querySelector("u").textContent.toLowerCase();
  // Radio groups need names unique to the page.
  for (const r of el.querySelectorAll("input[data-out]")) r.name = `${id}-out`;
  return id;
}

class ImagePage extends Page {
  constructor(app, id) {
    super(app, build(id));
    this.tool = id;
    this.files = [];
    this.results = null; // per handle, after a run (IU-3)
    this.folder = null; // output folder {handle, folder}
    this.jobId = null;
    this.accept = IMAGE_FILES;
    this.dropText = S.dropImages;
    this.failDropText = S.failDropImages;

    this.hint = this.el.querySelector("[data-hint]");
    this.folderLabel = this.el.querySelector("[data-folder]");
    this.gps = this.el.querySelector("[data-gps]");
    this.out = [...this.el.querySelectorAll("input[data-out]")];
    for (const r of this.out) r.addEventListener("change", () => this.update());
    for (const i of this.el.querySelectorAll("[data-opt]")) i.addEventListener("input", () => this.update());

    const tip = (f) => {
      const r = this.results?.get(f.handle);
      const path = f.folder ? `${f.folder}\\${f.name}` : f.name;
      return [path, f.error, r?.error, r?.output && `→ ${r.output}`].filter(Boolean).join("\n");
    };
    this.table = new Views(this.el.querySelector("[data-table]"), {
      name: S.tableImages,
      columns: [
        { title: S.colNumber, width: 40, num: true },
        { title: S.colFile, width: 200 },
        { title: S.colFormat, width: 64 },
        { title: S.colPixels, width: 96, num: true },
        { title: S.colFileSize, width: 76, num: true },
        { title: S.colResult, width: 150 },
        { title: S.colFolder, muted: true },
      ],
      cells: (f, i) => {
        const r = this.results?.get(f.handle);
        let result = "";
        if (f.error) result = { text: f.error, cls: "bad" };
        else if (r?.error) result = { text: r.error, cls: "bad" };
        else if (r) result = size(r.after) + (r.note ? ` · ${r.note}` : "");
        return [String(i + 1), f.name, f.format || "", f.width ? `${f.width}×${f.height}` : "",
          size(f.size), result, folderOf(f)];
      },
      tip,
      onChange: () => this.update(),
    }, { // SPEC-preview VU-13
      tile: (f) => {
        const r = this.results?.get(f.handle);
        const sub = [f.format, f.width && `${f.width}×${f.height}`].filter(Boolean).join(" · ");
        return {
          handle: f.handle, w: f.width, h: f.height, caption: f.name, sub, error: f.error,
          mark: r ? (r.error ? "bad" : "ok") : "", tip: tip(f),
          label: [f.name, sub, f.error || r?.error].filter(Boolean).join(", "),
        };
      },
    });
    this.actions = {
      add: this.add, choose: this.choose, run: this.run, cancel: this.cancel,
      remove: () => this.edit((it, sel) => [L.remove(it, sel), []]),
      clear: () => this.edit(() => [[], []]),
    };
    this.update();
  }

  openAction() { return "add"; }
  primaryAction() { return "run"; }

  /** Cancel works while the page is busy (IU-4); nothing else does. */
  do(action) {
    if (action === "cancel") return this.cancel();
    return super.do(action);
  }

  edit(f) {
    const [files, sel] = f(this.files, this.table.selection());
    this.release(this.files, files);
    this.files = files;
    this.table.set(files, sel);
    this.update();
  }

  /** Readable pictures: the ones a run processes (IU-2). */
  usable() { return this.files.filter((f) => !f.error); }

  /** The page's tool options for the job (section 5). */
  options() { return {}; }

  /** Whether the tool options are valid. */
  optionsValid() { return true; }

  update() {
    const n = this.files.length, sel = this.table.selection().length > 0;
    const ok = this.usable();
    this.hint.hidden = n > 0;
    this.table.host.hidden = n === 0;

    // OUT-2: dropped pictures need a folder.
    const dropped = this.files.some((f) => !f.folder);
    const [beside, inFolder] = this.out;
    beside.disabled = dropped || this.app.busy;
    inFolder.disabled = this.app.busy;
    if (dropped) inFolder.checked = true;
    this.folderLabel.textContent = this.folder?.folder || (dropped ? S.droppedNeedFolder : S.noFolder);
    this.folderLabel.title = this.folder?.folder || "";
    this.gps.disabled = this.app.busy;
    for (const i of this.el.querySelectorAll("[data-opt]")) i.disabled = this.app.busy;

    const bad = n - ok.length;
    const total = ok.reduce((a, f) => a + f.size, 0);
    this.info.textContent = n ? S.infoImages(plural(ok.length, S.unitPicture), size(total)) + (bad ? S.infoUnreadable(bad) : "") : "";
    const outReady = beside.checked || !!this.folder;
    this.enable({
      add: true, remove: sel, clear: n > 0, choose: true,
      run: ok.length > 0 && outReady && this.optionsValid(),
    });
    const c = this.buttons.cancel;
    c.hidden = !this.jobId;
    c.disabled = !this.jobId;
  }

  addFiles(infos, failed = []) {
    for (const f of failed) infos.push({ ...f, handle: `failed-${Math.random()}`, size: 0 });
    this.files.push(...infos);
    this.results = null;
    this.table.set(this.files, this.table.selection());
    this.update();
    this.result.clear();
  }

  async add() {
    const r = await this.dialog(() => api.openImages(S.titleAddImages));
    if (r) this.addFiles(r.files);
  }

  async drop(files) {
    this.app.setBusy(true);
    this.result.running(S.runOpen);
    const ok = [], bad = [];
    try {
      for (const f of files) {
        try { ok.push(await api.upload(f, "image")); } catch (e) {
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
    this.app.setBusy(true);
    this.update();
    try {
      const job = await api.runJob(
        {
          tool: this.tool, inputs: files.map((f) => f.handle), output,
          options: { ...this.options(), stripGPS: this.gps.checked },
        },
        (id) => { this.jobId = id; this.update(); },
        (j) => {
          const p = j.progress;
          if (p) this.result.progress(p.done / p.total, S.runImages(p.done, p.total, p.done < p.total ? p.current : ""));
        });
      this.show(job, files);
    } catch (e) {
      this.fail(S.failImages, e);
    } finally {
      this.jobId = null;
      this.app.setBusy(false);
      this.update();
    }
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
      if (res.processed) this.result.ok(text, job.output);
      else this.result.error(text, tip);
      if (tip && res.processed) this.el.querySelector("[data-result] .text").title = tip;
    } else if (job.error === "Cancelled.") {
      this.result.error(S.cancelledImages(res.processed || 0));
    } else {
      this.result.error(`${S.failImages} ${short(job.error)}`, job.error);
    }
  }

  cancel() {
    if (this.jobId) api.cancelJob(this.jobId).catch(() => {});
  }
}

const checked = (el, name) => el.querySelector(`input[data-opt="${name}"]:checked`)?.value;

export class ConvertPage extends ImagePage {
  constructor(app) { super(app, "convert"); }

  options() {
    return { format: checked(this.el, "format"), quality: Number(checked(this.el, "quality")) };
  }

  update() {
    super.update();
    // CV-2: quality only for JPEG.
    const png = checked(this.el, "format") === "png";
    for (const q of this.el.querySelectorAll('input[data-opt="quality"]')) q.disabled ||= png;
    this.el.querySelector("[data-quality-label]").classList.toggle("muted", png);
  }
}

export class ResizePage extends ImagePage {
  constructor(app) { super(app, "resize"); }

  percent() { return Number(this.el.querySelector('input[data-opt="percent"]').value); }

  optionsValid() {
    const p = this.percent();
    return Number.isInteger(p) && p >= 1 && p <= 99; // RS-1
  }

  options() { return { percent: this.percent() }; }

  update() {
    super.update();
    // RS-2: preview of the first readable row.
    const f = this.usable()[0], pv = this.el.querySelector("[data-preview]");
    if (f && this.optionsValid()) {
      const k = (100 - this.percent()) / 100;
      pv.textContent = S.preview(f.width, f.height,
        Math.max(1, Math.round(f.width * k)), Math.max(1, Math.round(f.height * k)));
    } else pv.textContent = "";
  }
}

export class ImageCompressPage extends ImagePage {
  constructor(app) { super(app, "imgcompress"); }

  options() { return { level: checked(this.el, "level") }; }
}
