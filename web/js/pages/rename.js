// Rename page (SPEC-webui 6.4, RN-1 to RN-11). The names are computed in
// ../rename.js; the server checks and renames.

import * as api from "../api.js";
import * as L from "../lists.js";
import { plan, defaults } from "../rename.js";
import { Table } from "../table.js";
import { Page } from "./base.js";
import { S } from "../strings.js";
import { plural, duration } from "../format.js";
import { short } from "../result.js";

export class RenamePage extends Page {
  constructor(app) {
    super(app, "rename");
    this.noDrop = true; // the browser gives no paths for dropped files (RN-1)
    this.items = []; // {handle, name, folder, dir, inner, created, modified, seed}
    this.plan = plan([], defaults);
    this.visible = []; // indexes of the shown items (Only changed)
    this.serverProblems = new Map(); // handle → why the server refused (RN-9)
    this.canUndo = false;
    this.hint = this.el.querySelector("[data-hint]");
    this.onlyChanged = this.el.querySelector("[data-only-changed]");
    this.inputs = [...this.el.querySelectorAll("[data-opt]")];
    this.vars = this.el.querySelector("[data-vars]");
    this.table = new Table(this.el.querySelector("[data-table]"), {
      name: S.tableRename,
      columns: [
        { title: S.colName, width: 240 },
        { title: S.colNewName, width: 240 },
        { title: S.colFolder, muted: true },
      ],
      cells: (i) => {
        const it = this.items[i], row = this.plan.rows[i];
        const problem = this.serverProblems.get(it.handle) || row.problem;
        const name = { text: it.name, cls: it.dir ? "rn-dir" : "" };
        // Long folders are cut at the start; the marks keep the path in order in right-to-left layout.
        const folder = { text: `\u200E${it.folder}\u200E`, cls: "rn-folder" };
        if (problem) return [name, { text: problem, cls: "rn-problem" }, folder];
        return [name, { text: row.changed ? row.name : "", cls: it.dir && row.changed ? "rn-dir" : "" }, folder];
      },
      tip: (i) => {
        const it = this.items[i];
        return `${it.folder}\\${it.name}`;
      },
      onChange: () => this.update(),
    });
    let timer = 0;
    for (const el of this.inputs) {
      el.addEventListener(el.type === "text" ? "input" : "change", () => {
        clearTimeout(timer); // big lists: wait for a pause in typing
        if (this.items.length > 2000 && el.type === "text") timer = setTimeout(() => this.preview(), 150);
        else this.preview();
      });
    }
    this.onlyChanged.addEventListener("change", () => this.preview());
    this.vars.addEventListener("click", () => {
      const box = this.el.querySelector("#rn-vars");
      box.hidden = !box.hidden;
      this.vars.setAttribute("aria-expanded", String(!box.hidden));
    });
    this.actions = {
      add: () => this.add(false), addFolder: () => this.add(true),
      remove: this.removeSelected, clear: this.clear, undo: this.undo, run: this.rename,
    };
    this.preview();
  }

  openAction() { return "add"; }
  primaryAction() { return "run"; }
  focus() { this.el.querySelector("[data-opt=search]").focus(); }

  options() {
    const o = {};
    for (const el of this.inputs) o[el.dataset.opt] = el.type === "checkbox" ? el.checked : el.value;
    return o;
  }

  /** Recomputes every new name and shows them (RN-7). */
  preview() {
    const selected = new Set(this.table.selection().map((v) => this.visible[v]));
    this.serverProblems.clear();
    this.plan = plan(this.items, this.options());
    this.visible = this.items.map((_, i) => i)
      .filter((i) => !this.onlyChanged.checked || this.plan.rows[i].changed || this.plan.rows[i].problem);
    this.table.set(this.visible, this.visible.flatMap((i, v) => (selected.has(i) ? [v] : [])));
    this.update();
  }

  /** Repaints the rows without recomputing (server problems). */
  repaint() { this.table.set(this.visible, this.table.selection()); this.update(); }

  update() {
    const n = this.items.length, sel = this.table.selection().length > 0, p = this.plan;
    this.hint.hidden = n > 0;
    this.table.host.hidden = n === 0;
    const problems = p.problems + [...this.serverProblems.keys()].filter((h) => !p.rows[this.items.findIndex((it) => it.handle === h)]?.problem).length;
    if (p.error) this.info.textContent = S.infoRenameError(p.error); // RN-8
    else this.info.textContent = n ? S.infoRename(plural(n, S.unitItem), p.changes) + (problems ? S.infoProblems(plural(problems, S.unitProblem)) : "") : "";
    this.info.title = p.error || "";
    for (const el of [...this.inputs, this.onlyChanged]) el.disabled = this.app.busy;
    this.enable({
      add: true, addFolder: true, remove: sel, clear: n > 0, undo: this.canUndo,
      run: p.changes > 0 && problems === 0 && !p.error, // RN-9
    });
  }

  /** Add files… / Add folder… (RN-1): new items go to the end; an item
   * already listed stays where it is. */
  async add(folders) {
    const r = await this.dialog(() => api.renameAdd(folders, folders ? S.titleAddFolders : S.titleAddItems));
    if (!r) return;
    const known = new Map(this.items.map((it, i) => [it.handle, i]));
    for (const it of r.items) {
      if (known.has(it.handle)) Object.assign(this.items[known.get(it.handle)], it);
      else this.items.push({ ...it, seed: (Math.random() * 2 ** 32) >>> 0 });
    }
    this.result.clear();
    this.preview();
  }

  removeSelected() {
    const sel = this.table.selection().map((v) => this.visible[v]);
    if (!sel.length) return;
    this.items = L.remove(this.items, sel);
    this.table.set([], []);
    this.preview();
  }

  clear() {
    this.items = [];
    this.canUndo = false; // RN-10
    this.result.clear();
    this.table.set([], []);
    this.preview();
  }

  drop() { this.result.error(S.failDropRename); }

  rename() {
    const items = this.items.flatMap((it, i) => (this.plan.rows[i].changed ? [{ handle: it.handle, name: this.plan.rows[i].name }] : []));
    if (!items.length) return;
    this.send(() => api.rename(items), S.runRename, S.failRename);
  }

  undo() {
    if (!this.canUndo) return;
    this.send(() => api.renameUndo(), S.runUndo, S.failUndo, true);
  }

  /** Runs a rename or undo and shows the outcome (RN-9, RN-10). */
  async send(f, running, failText, undoing = false) {
    this.result.running(running);
    this.app.setBusy(true);
    try {
      const r = await f();
      const byHandle = new Map(r.items.map((it) => [it.handle, it]));
      for (const it of this.items) if (byHandle.has(it.handle)) Object.assign(it, byHandle.get(it.handle), { seed: it.seed });
      this.canUndo = r.undo;
      this.preview();
      for (const p of r.failed) this.serverProblems.set(p.handle, p.error);
      const total = r.renamed + r.failed.length;
      if (!r.failed.length) this.result.ok((undoing ? S.doneUndo : S.doneRename)(plural(r.renamed, S.unitItem), duration(r.ms)));
      else this.result.error(S.doneRenamePartly(r.renamed, total, r.failed.length), this.failures(r.failed));
      if (r.failed.length) this.repaint();
    } catch (e) {
      if (e.status === 409 && e.data?.problems) { // nothing was renamed: show why per row
        for (const p of e.data.problems) this.serverProblems.set(p.handle, p.error);
        this.result.error(short(e.message), this.failures(e.data.problems));
        this.repaint();
      } else this.fail(failText, e);
    } finally {
      this.app.setBusy(false);
    }
  }

  /** "name: reason" lines for the tooltip. */
  failures(list) {
    const byHandle = new Map(this.items.map((it) => [it.handle, it]));
    return list.map((p) => `${byHandle.get(p.handle)?.name ?? "?"}: ${p.error}`).join("\n");
  }
}
