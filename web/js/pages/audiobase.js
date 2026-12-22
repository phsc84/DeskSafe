// What the audio pages share (docs/SPEC-audio.md 5.0): the list of MP3 and
// FLAC files (AU-2, AU-13), Only problems, the per-file panel, Tag options
// (AU-8), runs with progress and Cancel (AU-11, AU-15), the summary line
// (AU-14) and Undo (AU-9). Subclasses add their table, options and actions.

import * as api from "../api.js";
import { Page } from "./base.js";
import { S } from "../strings.js";
import { size, plural } from "../format.js";
import { short } from "../result.js";

export class AudioPage extends Page {
  constructor(app, tool) {
    super(app, tool);
    this.tool = tool;
    this.noDrop = true; // the browser gives no paths for dropped files (AU-2)
    this.files = [];
    this.shown = [];
    this.rows = new Map(); // handle → preview or run row
    this.ran = false; // rows are from a run, not a preview
    this.jobId = null;
    this.undoCount = 0;
    this.hint = this.el.querySelector("[data-hint]");
    this.changes = this.el.querySelector("[data-changes]");
    this.onlyProblems = this.el.querySelector("[data-only-problems]");
    this.keepDate = this.el.querySelector("[data-keep-date]");
    this.tagInputs = [...this.el.querySelectorAll("[data-tag]")];
    for (const el of this.tagInputs) el.addEventListener("change", () => this.saveTags());
    this.onlyProblems.addEventListener("change", () => this.show());
  }

  /** The shared actions; subclasses add theirs. */
  baseActions() {
    return {
      add: () => this.add(false), addFolder: () => this.add(true),
      remove: this.removeSelected, clear: this.clear, undo: this.undo, cancel: this.cancel,
    };
  }

  openAction() { return "add"; }
  primaryAction() { return "run"; }
  drop() { this.result.error(S.failDropAudio); }

  /** Cancel works while the page is busy (AU-15). */
  do(action) {
    if (action === "cancel") return this.cancel();
    return super.do(action);
  }

  // Hooks for subclasses.
  /** The tool's default options, from GET /api/audio/options. */
  setOptions(_defaults) {}
  /** The list changed (files added or removed, or cleared). */
  listChanged() { this.ran = false; this.show(); }
  /** The Tag options were saved. */
  tagsSaved() {}
  /** Heading of the per-file panel. */
  changesTitle(f) { return this.ran ? S.changedIn(f.name) : S.changesIn(f.name); }
  /** Whether a row counts for Only problems. */
  problem(f) { return f.error || this.rows.get(f.handle)?.error || f.warnings?.length; }

  async loadOptions() {
    try {
      const o = await api.audioOptions();
      this.setOptions(o.defaults[this.tool]);
      this.setTags(o.tags);
      this.undoCount = o.undo?.[this.tool] || 0;
      this.update();
    } catch (e) {
      this.fail(S.failAudioOptions, e);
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

  async saveTags() {
    try {
      await api.audioOptions(this.tags());
    } catch (e) {
      this.fail(S.failAudioOptions, e);
    }
    this.tagsSaved();
  }

  usable() { return this.files.filter((f) => !f.error); }

  /** The shown rows, in the order the page wants (sorting, RG-10). */
  order(files) { return files; }

  show() {
    const only = this.onlyProblems.checked;
    this.shown = this.order(only ? this.files.filter((f) => this.problem(f)) : [...this.files]);
    this.table.set(this.shown, []);
    this.showChanges();
    this.update();
  }

  /** What the selected file's row says (CL-6, RG-10). */
  showChanges() {
    const sel = this.table.selection();
    const f = sel.length ? this.shown[sel[0]] : null;
    const r = f && this.rows.get(f.handle);
    this.changes.replaceChildren();
    if (!f) return;
    const lines = [...(f.warnings || []).map((w) => `⚠ ${w}`), ...(r?.changes || [])];
    if (r?.note) lines.push(r.note);
    if (r?.error || f.error) lines.push(r?.error || f.error);
    if (!lines.length) lines.push(r ? S.unchanged : "");
    const h = document.createElement("p");
    h.className = "au-changes-title";
    h.textContent = this.changesTitle(f);
    const ul = document.createElement("ul");
    for (const l of lines.filter(Boolean)) {
      const li = document.createElement("li");
      li.textContent = l;
      ul.append(li);
    }
    this.changes.append(h, ul);
  }

  /** Shared part of update(): hint, disabled inputs, Cancel. */
  updateCommon(inputs) {
    this.hint.hidden = this.files.length > 0;
    this.table.host.hidden = this.files.length === 0;
    for (const el of [...inputs, ...this.tagInputs, this.keepDate]) el.disabled = this.app.busy;
    const c = this.buttons.cancel;
    c.hidden = !this.jobId;
    c.disabled = !this.jobId;
  }

  /** The info line's start: files, size, unreadable ones. */
  infoText(extra = "") {
    const n = this.files.length, ok = this.usable(), bad = n - ok.length;
    if (!n) return "";
    return S.infoAudio(plural(ok.length, S.unitFile), size(ok.reduce((a, f) => a + f.size, 0))) + extra +
      (bad ? S.infoUnreadable(bad) : "");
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
    this.listChanged();
  }

  removeSelected() {
    const gone = new Set(this.table.selection().map((i) => this.shown[i]));
    this.files = this.files.filter((f) => !gone.has(f));
    this.listChanged();
  }

  clear() {
    this.files = [];
    this.rows.clear();
    this.listChanged();
    this.result.clear();
  }

  /** Runs a job on files with progress and Cancel; returns the job, or
   * null when it couldn't start (the result line says why). */
  async runFiles(path, files, body, failText) {
    this.result.progress(0, S.runAudio(0, files.length));
    this.app.setBusy(true);
    this.update();
    try {
      return await api.runJob(
        { handles: files.map((f) => f.handle), keepModTime: this.keepDate.checked, ...body },
        (id) => { this.jobId = id; this.update(); },
        (j) => {
          const p = j.progress;
          if (p) this.result.progress(p.done / p.total, S.runAudio(p.done, p.total, p.done < p.total ? p.current : ""));
        },
        { path });
    } catch (e) {
      this.fail(failText, e);
      return null;
    } finally {
      this.jobId = null;
      this.app.setBusy(false);
      this.update();
    }
  }

  /** Result column and summary line (AU-14), then the refreshed list.
   * text(result, job) is the summary of a run that ended normally. */
  async finish(job, files, failText, text) {
    this.rows.clear();
    for (const r of job.audio || []) if (r.handle) this.rows.set(r.handle, r);
    for (const f of this.usable()) if (!this.rows.has(f.handle)) this.rows.set(f.handle, { handle: f.handle, changed: false });
    this.ran = true;
    const res = job.result || {};
    this.undoCount = res.undo ? res.changed : 0;
    await this.refresh(files);
    const failed = (job.audio || []).filter((r) => r.error);
    let line = text(res, job);
    if (res.failed) line += S.doneAudioFailed(res.failed);
    if (job.state === "failed") line = job.error === "Cancelled." ? S.cancelledAudio(res.changed || 0) : `${failText} ${short(job.error)}`;
    if (!res.undo && res.changed) line += S.noUndo;
    const tip = this.failedTip(failed);
    const first = files.find((f) => this.rows.get(f.handle)?.changed);
    if (job.state === "done" && (res.changed || !res.failed)) this.result.ok(line, first);
    else this.result.error(line, tip);
    if (tip && job.state === "done" && (res.changed || !res.failed)) this.el.querySelector("[data-result] .text").title = tip;
    this.show();
  }

  failedTip(rows) {
    return rows.map((r) => `${this.files.find((f) => f.handle === r.handle)?.name}: ${r.error}`).join("\n");
  }

  /** Reloads sizes, tag types and values of listed files from the server. */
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

  /** Puts the files of the tool's last run back (AU-9). */
  async undo() {
    if (!this.undoCount) return;
    this.result.progress(0, S.runUndoAudio(0, this.undoCount));
    this.app.setBusy(true);
    this.update();
    try {
      const job = await api.runJob({ tool: this.tool }, null,
        (j) => { const p = j.progress; if (p) this.result.progress(p.done / p.total, S.runUndoAudio(p.done, p.total)); },
        { path: "audio/undo" });
      const res = job.result || {};
      this.undoCount = res.undo || 0; // what couldn't be restored can be tried again
      await this.refresh(this.files);
      const tip = this.failedTip((job.audio || []).filter((r) => r.error));
      if (res.failed) this.result.error(S.undoneAudio(res.restored) + S.doneAudioFailed(res.failed), tip);
      else this.result.ok(S.undoneAudio(res.restored));
    } catch (e) {
      this.fail(S.failUndoAudio, e);
    } finally {
      this.app.setBusy(false);
      this.ran = false;
      this.rows.clear();
      this.listChanged();
    }
  }
}

/** The Tags column (AU-13): types found, with a mark for warnings. */
export function tagsCell(f) {
  const t = (f.tags || []).join(" · ") || (f.error ? "" : S.noTags);
  return f.warnings?.length ? { text: `⚠ ${t}`, cls: "au-warn" } : t;
}
