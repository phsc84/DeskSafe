// What every page has: its section, buttons by action, info line, result
// line, and the run helper for dialog → job → result (SPEC-webui 6).

import * as api from "../api.js";
import { ResultLine, short } from "../result.js";
import { S } from "../strings.js";
import { options as remembered } from "../features.js";

export class Page {
  constructor(app, id) {
    this.app = app;
    this.el = document.getElementById("page-" + id);
    this.result = new ResultLine(this.el.querySelector("[data-result]"));
    this.info = this.el.querySelector("[data-info]");
    this.jobId = null; // a job that Cancel can end
    this.buttons = {};
    for (const b of this.el.querySelectorAll("button[data-action]")) {
      this.buttons[b.dataset.action] = b;
      b.addEventListener("click", () => this.do(b.dataset.action));
    }
  }

  /** Runs an action unless the app is busy. */
  do(action) {
    if (action === "cancel") return this.cancel(); // the only one that works while busy
    if (this.app.busy) return;
    const f = this.actions?.[action];
    if (f) f.call(this);
  }

  /** Enables buttons: enabled[action] = bool, everything off while busy. */
  enable(enabled) {
    for (const [action, b] of Object.entries(this.buttons)) b.disabled = this.app.busy || !enabled[action];
    const c = this.buttons.cancel;
    if (c) c.hidden = c.disabled = !this.jobId;
  }

  cancel() {
    if (this.jobId) api.cancelJob(this.jobId).catch(() => {});
  }

  /** Runs a job; resolves with it, or null when it couldn't be asked for.
   * Cancel appears after a moment: most jobs are over before that. */
  async job(request, failText, onPoll) {
    let timer;
    this.app.setBusy(true);
    try {
      return await api.runJob(request, (id) => {
        timer = setTimeout(() => { this.jobId = id; this.update(); }, 1000);
      }, onPoll);
    } catch (e) {
      this.fail(failText, e);
      return null;
    } finally {
      clearTimeout(timer);
      this.jobId = null;
      this.app.setBusy(false);
    }
  }

  // --- options that are remembered (AR-9) -----------------------------------------

  /** Restores the options of the last run of DeskSafe and keeps them up to
   * date. controls: {name: inputs}, radio buttons or single fields. */
  remember(controls) {
    const id = this.el.id.replace("page-", "");
    const saved = remembered?.[id] || {};
    const read = (els) => (els[0].type === "radio" ? els.find((x) => x.checked)?.value
      : els[0].type === "checkbox" ? String(els[0].checked) : els[0].value);
    for (const [name, els] of Object.entries(controls)) {
      const v = saved[name];
      if (v !== undefined) {
        if (els[0].type === "radio") for (const x of els) x.checked = x.value === v;
        else if (els[0].type === "checkbox") els[0].checked = v === "true";
        else els[0].value = v;
      }
      for (const x of els) {
        x.addEventListener("change", () => {
          const now = Object.fromEntries(Object.entries(controls).map(([n, e]) => [n, read(e)]));
          api.saveOptions(id, now).catch(() => {}); // an invalid number, or no settings: not kept
        });
      }
    }
  }

  /** Shows a native dialog while the app counts as busy, so nothing else
   * starts meanwhile. Returns the API answer, or null when cancelled or
   * failed (then the result line says why). */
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

  /** Save dialog → job → result line. */
  async runJob({ saveTitle, near, save, request, running, failText, done, onPoll }) {
    const r = await this.dialog(() => api.saveDialog(saveTitle, near, save));
    if (!r) return;
    this.result.running(running);
    const job = await this.job({ ...request, output: r.output.handle }, failText, onPoll);
    if (!job) return;
    if (job.state === "done") this.result.ok(done(job), job.output);
    else if (job.error === "Cancelled.") this.result.error(S.cancelled);
    else this.result.error(`${failText} ${short(job.error)}`, job.error);
  }

  fail(text, e) {
    if (e?.status === 0) return this.app.gone();
    this.result.error(`${text} ${short(e?.message)}`.trim(), e?.message);
  }

  /** Uploads dropped files; resolves with the FileInfos of the ones that
   * arrived, and those that failed as [{name, error}]. */
  async uploadAll(files) {
    this.result.running(S.runOpen);
    this.app.setBusy(true);
    const ok = [], bad = [];
    try {
      for (const f of files) {
        try { ok.push(await api.upload(f)); } catch (e) {
          if (e.status === 0) { this.app.gone(); break; }
          bad.push({ name: f.name, error: e.message });
        }
      }
    } finally {
      this.app.setBusy(false);
      this.result.clear();
    }
    return [ok, bad];
  }

  /** Tells the server about files that aren't used any more: those of old
   * that aren't in kept. */
  release(old, kept = []) {
    const keep = new Set(kept.map((f) => f.handle));
    const gone = old.filter((f) => f && !keep.has(f.handle)).map((f) => f.handle);
    if (gone.length) api.release(gone).catch(() => {}); // they go at the end, then
  }

  focus() {
    if (this.table && !this.table.host.hidden) this.table.focus();
    else this.el.querySelector("button:enabled:not(.crumb)")?.focus();
  }
}

/** Displayed folder of a file; dropped files have none (DND-2). */
export const folderOf = (f) => f.folder || S.folderDropped;

/** "a, b and c" */
export const and = (l) => (l.length > 1 ? `${l.slice(0, -1).join(", ")} and ${l.at(-1)}` : l[0]);

/** Shows in el what a new file made from f will lack; more: another note. */
export function showNotes(el, f, more = "") {
  const text = [more, f?.signed && S.signed].filter(Boolean).join(" ");
  el.textContent = text;
  el.hidden = !text;
}

/** Shows a file's full path (or "Dropped file") in el, with a tooltip. */
export function showPath(el, f) {
  const text = f ? (f.folder ? `${f.folder}\\${f.name}` : S.folderDropped) : "";
  const bdi = document.createElement("bdi");
  bdi.textContent = text;
  el.replaceChildren(bdi);
  el.title = text;
}
