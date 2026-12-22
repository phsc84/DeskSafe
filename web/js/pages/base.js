// What every page has: its section, buttons by action, info line, result
// line, and the run helper for dialog → job → result (SPEC-webui 6).

import * as api from "../api.js";
import { ResultLine, short } from "../result.js";
import { S } from "../strings.js";

export class Page {
  constructor(app, id) {
    this.app = app;
    this.el = document.getElementById("page-" + id);
    this.result = new ResultLine(this.el.querySelector("[data-result]"));
    this.info = this.el.querySelector("[data-info]");
    this.buttons = {};
    for (const b of this.el.querySelectorAll("button[data-action]")) {
      this.buttons[b.dataset.action] = b;
      b.addEventListener("click", () => this.do(b.dataset.action));
    }
  }

  /** Runs an action unless the app is busy. */
  do(action) {
    if (this.app.busy) return;
    const f = this.actions?.[action];
    if (f) f.call(this);
  }

  /** Enables buttons: enabled[action] = bool, everything off while busy. */
  enable(enabled) {
    for (const [action, b] of Object.entries(this.buttons)) b.disabled = this.app.busy || !enabled[action];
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
  async runJob({ saveTitle, near, save, request, running, failText, done }) {
    const r = await this.dialog(() => api.saveDialog(saveTitle, near, save));
    if (!r) return;
    this.result.running(running);
    this.app.setBusy(true);
    try {
      const job = await api.runJob({ ...request, output: r.output.handle });
      if (job.state === "done") this.result.ok(done(job), job.output);
      else this.result.error(`${failText} ${short(job.error)}`, job.error);
    } catch (e) {
      this.fail(failText, e);
    } finally {
      this.app.setBusy(false);
    }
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
