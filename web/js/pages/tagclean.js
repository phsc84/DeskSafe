// Clean up tags (docs/SPEC-audio.md 5.0, 5.1): list MP3 and FLAC files,
// preview what the rules change (CL-6), clean up in place, Undo (AU-9).

import * as api from "../api.js";
import { Table } from "../table.js";
import { Page } from "./base.js";
import { S } from "../strings.js";
import { size, plural, duration } from "../format.js";
import { short } from "../result.js";

const TOOL = "tagclean";

export class TagCleanPage extends Page {
  constructor(app) {
    super(app, TOOL);
    this.noDrop = true; // the browser gives no paths for dropped files (AU-2)
    this.files = [];
    this.shown = [];
    this.rows = new Map(); // handle → preview or run row
    this.ran = false; // rows are from a run, not a preview
    this.jobId = null;
    this.previewing = null; // {id, done}
    this.timer = 0;
    this.undoCount = 0;
    this.hint = this.el.querySelector("[data-hint]");
    this.changes = this.el.querySelector("[data-changes]");
    this.onlyProblems = this.el.querySelector("[data-only-problems]");
    this.keepDate = this.el.querySelector("[data-keep-date]");
    this.inputs = [...this.el.querySelectorAll("[data-opt]")];
    this.tagInputs = [...this.el.querySelectorAll("[data-tag]")];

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
    for (const el of this.tagInputs) el.addEventListener("change", () => this.saveTags());
    this.onlyProblems.addEventListener("change", () => this.show());
    this.actions = {
      add: () => this.add(false), addFolder: () => this.add(true),
      remove: this.removeSelected, clear: this.clear, undo: this.undo, run: this.run, cancel: this.cancel,
    };
    this.loadOptions();
    this.update();
  }

  openAction() { return "add"; }
  primaryAction() { return "run"; }
  drop() { this.result.error(S.failDropAudio); }

  /** Cancel works while the page is busy (AU-15). */
  do(action) {
    if (action === "cancel") return this.cancel();
    return super.do(action);
  }

  async loadOptions() {
    try {
      const o = await api.audioOptions();
      this.setOptions(o.defaults[TOOL]);
      this.setTags(o.tags);
      this.undoCount = o.undo?.[TOOL] || 0;
      this.update();
    } catch (e) {
      this.fail(S.failAudioOptions, e);
    }
  }

  setOptions(o) {
    for (const el of this.inputs) {
      const v = o[el.dataset.opt];
      if (el.type === "checkbox") el.checked = !!v;
      else if (Array.isArray(v)) el.value = v.join(", ");
      else el.value = String(v ?? "");
    }
  }

  setTags(t) {
    for (const el of this.tagInputs) {
      const v = t[el.dataset.tag];
      if (el.type === "checkbox") el.checked = !!v;
      else el.value = String(v);
    }
  }

  tags() {
    const t = {};
    for (const el of this.tagInputs) t[el.dataset.tag] = el.type === "checkbox" ? el.checked : Number(el.value);
    return t;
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

  async saveTags() {
    try {
      await api.audioOptions(this.tags());
    } catch (e) {
      this.fail(S.failAudioOptions, e);
    }
    this.schedule(0);
  }

  usable() { return this.files.filter((f) => !f.error); }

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

  show() {
    const only = this.onlyProblems.checked;
    this.shown = only ? this.files.filter((f) => f.error || this.rows.get(f.handle)?.error || f.warnings?.length) : this.files;
    this.table.set(this.shown, []);
    this.showChanges();
    this.update();
  }

  /** What the selected file's row says (CL-6). */
  showChanges() {
    const sel = this.table.selection();
    const f = sel.length ? this.shown[sel[0]] : null;
    const r = f && this.rows.get(f.handle);
    this.changes.replaceChildren();
    if (!f) return;
    const lines = [...(f.warnings || []).map((w) => `⚠ ${w}`), ...(r?.changes || [])];
    if (r?.error || f.error) lines.push(r?.error || f.error);
    if (!lines.length) lines.push(r ? S.unchanged : "");
    const h = document.createElement("p");
    h.className = "au-changes-title";
    h.textContent = this.ran ? S.changedIn(f.name) : S.changesIn(f.name);
    const ul = document.createElement("ul");
    for (const l of lines.filter(Boolean)) {
      const li = document.createElement("li");
      li.textContent = l;
      ul.append(li);
    }
    this.changes.append(h, ul);
  }

  update() {
    const n = this.files.length, ok = this.usable(), sel = this.table.selection().length > 0;
    this.hint.hidden = n > 0;
    this.table.host.hidden = n === 0;
    for (const el of [...this.inputs, ...this.tagInputs, this.keepDate]) el.disabled = this.app.busy;
    const toChange = ok.filter((f) => this.rows.get(f.handle)?.changed).length;
    const bad = n - ok.length;
    this.info.textContent = n
      ? S.infoAudio(plural(ok.length, S.unitFile), size(ok.reduce((a, f) => a + f.size, 0))) +
        (this.previewing ? S.infoPreviewing : this.ran ? "" : S.infoToChange(toChange)) + (bad ? S.infoUnreadable(bad) : "")
      : "";
    this.enable({
      add: true, addFolder: true, remove: sel, clear: n > 0, undo: this.undoCount > 0,
      run: !this.ran && !this.previewing && toChange > 0,
    });
    const c = this.buttons.cancel;
    c.hidden = !this.jobId;
    c.disabled = !this.jobId;
  }

  async add(folders) {
    this.result.running(S.runListAudio);
    const r = await this.dialog(() => api.audioAdd(folders, folders ? S.titleAddAudioFolders : S.titleAddAudio, this.files.length));
    this.result.clear();
    if (!r) return;
    const known = new Set(this.files.map((f) => f.handle));
    let added = 0;
    for (const it of r.items) {
      if (known.has(it.handle)) continue;
      known.add(it.handle);
      this.files.push(it);
      added++;
    }
    if (!added && r.items.length) this.result.error(S.alreadyListed);
    if (!r.items.length) this.result.error(S.noAudioFound);
    this.ran = false;
    this.show();
    this.schedule(0);
  }

  removeSelected() {
    const gone = new Set(this.table.selection().map((i) => this.shown[i]));
    this.files = this.files.filter((f) => !gone.has(f));
    this.show();
    this.schedule(0);
  }

  clear() {
    this.files = [];
    this.rows.clear();
    this.ran = false;
    this.show();
    this.result.clear();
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
    this.result.progress(0, S.runAudio(0, files.length));
    this.app.setBusy(true);
    this.update();
    try {
      const job = await api.runJob(
        { handles: files.map((f) => f.handle), options: this.options(), keepModTime: this.keepDate.checked },
        (id) => { this.jobId = id; this.update(); },
        (j) => {
          const p = j.progress;
          if (p) this.result.progress(p.done / p.total, S.runAudio(p.done, p.total, p.done < p.total ? p.current : ""));
        },
        { path: "audio/clean" });
      await this.finish(job, files);
    } catch (e) {
      this.fail(S.failAudio, e);
    } finally {
      this.jobId = null;
      this.app.setBusy(false);
      this.update();
    }
  }

  /** Result column and summary line (AU-14), then the refreshed list. */
  async finish(job, files) {
    this.rows.clear();
    for (const r of job.audio || []) if (r.handle) this.rows.set(r.handle, r);
    for (const f of this.usable()) if (!this.rows.has(f.handle)) this.rows.set(f.handle, { handle: f.handle, changed: false });
    this.ran = true;
    const res = job.result || {};
    this.undoCount = res.undo ? res.changed : 0;
    await this.refresh(files);
    const failed = (job.audio || []).filter((r) => r.error);
    let text = S.doneAudio(res.changed || 0, size(res.before || 0), size(res.after || 0), duration(job.ms));
    if (res.failed) text += S.doneAudioFailed(res.failed);
    if (job.state === "failed") text = job.error === "Cancelled." ? S.cancelledAudio(res.changed || 0) : `${S.failAudio} ${short(job.error)}`;
    if (!res.undo && res.changed) text += S.noUndo;
    const tip = failed.map((r) => `${this.files.find((f) => f.handle === r.handle)?.name}: ${r.error}`).join("\n");
    const first = files.find((f) => this.rows.get(f.handle)?.changed);
    if (job.state === "done" && res.changed) this.result.ok(text, first);
    else this.result.error(text, tip);
    if (tip && res.changed) this.el.querySelector("[data-result] .text").title = tip;
    this.show();
  }

  /** Reloads sizes and tag types of listed files from the server. */
  async refresh(files) {
    try {
      const r = await api.audioItems(files.map((f) => f.handle));
      const byHandle = new Map(r.items.map((it) => [it.handle, it]));
      this.files = this.files.map((f) => byHandle.get(f.handle) || f);
    } catch { /* the list keeps its old values */ }
  }

  async cancel() {
    if (this.jobId) await api.cancelJob(this.jobId).catch(() => {});
  }

  async undo() {
    if (!this.undoCount) return;
    this.result.progress(0, S.runUndoAudio(0, this.undoCount));
    this.app.setBusy(true);
    this.update();
    try {
      const job = await api.runJob({ tool: TOOL }, null,
        (j) => { const p = j.progress; if (p) this.result.progress(p.done / p.total, S.runUndoAudio(p.done, p.total)); },
        { path: "audio/undo" });
      const res = job.result || {};
      this.undoCount = 0;
      await this.refresh(this.files);
      const failed = (job.audio || []).filter((r) => r.error);
      const tip = failed.map((r) => `${this.files.find((f) => f.handle === r.handle)?.name}: ${r.error}`).join("\n");
      if (res.failed) this.result.error(S.undoneAudio(res.restored) + S.doneAudioFailed(res.failed), tip);
      else this.result.ok(S.undoneAudio(res.restored));
    } catch (e) {
      this.fail(S.failUndoAudio, e);
    } finally {
      this.app.setBusy(false);
      this.ran = false;
      this.schedule(0);
    }
  }
}

/** The Tags column (AU-13): types found, with a mark for warnings. */
function tagsCell(f) {
  const t = (f.tags || []).join(" · ") || (f.error ? "" : S.noTags);
  return f.warnings?.length ? { text: `⚠ ${t}`, cls: "au-warn" } : t;
}
