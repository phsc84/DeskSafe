// Edit pages (SPEC-webui 6.2, PG-1 to PG-10).

import * as api from "../api.js";
import * as L from "../lists.js";
import { Views } from "../views.js";
import { experimental } from "../features.js";
import { Page, showNotes, showPath, and } from "./base.js";
import { S } from "../strings.js";
import { size, plural, duration } from "../format.js";

const original = (n) => Array.from({ length: n }, (_, i) => ({ page: i + 1, rotate: 0 }));

export class PagesPage extends Page {
  constructor(app) {
    super(app, "pages");
    this.file = null;
    this.order = []; // {page, rotate}
    this.hint = this.el.querySelector("[data-hint]");
    this.fileName = this.el.querySelector("[data-file-name]");
    this.filePath = this.el.querySelector("[data-file-path]");
    this.table = new Views(this.el.querySelector("[data-table]"), {
      name: S.tablePages,
      columns: [
        { title: S.colPosition, width: 80, num: true },
        { title: S.colPage, width: 120 },
        { title: S.colChange, muted: true },
      ],
      cells: (p, i) => [String(i + 1), S.pageCell(p.page), this.change(p, i)],
      onChange: () => this.update(),
    }, experimental && { // SPEC-preview VU-10; experimental with Ghostscript (PD-6)
      tile: (p, i) => {
        const [w, h] = this.file.sizes?.[p.page - 1] || [];
        return {
          handle: this.file.handle, page: p.page, w, h, rotate: p.rotate, caption: S.tilePage(i + 1, p.page),
          badge: this.change(p, i), label: S.tilePageLabel(p.page, i + 1, this.change(p, i)),
        };
      },
      onReorder: (sel, to) => { if (!this.app.busy) this.edit((o) => L.moveTo(o, sel, to)); },
    }, true);
    this.marks = [];
    this.actions = {
      open: this.open, up: () => this.edit(L.moveUp), down: () => this.edit(L.moveDown),
      top: () => this.edit(L.moveTop), bottom: () => this.edit(L.moveBottom),
      reverse: () => this.edit((o) => [o.slice().reverse(), []]),
      left: () => this.edit((o, s) => L.turn(o, s, -90)), right: () => this.edit((o, s) => L.turn(o, s, 90)),
      remove: this.deletePages, reset: () => this.edit(() => [original(this.file.pages), []]),
      run: () => this.save(this.order), extract: () => this.save(this.table.selection().map((i) => this.order[i]), true),
    };
    this.update();
  }

  openAction() { return "open"; }
  primaryAction() { return "run"; }

  /** What was done to a page, for the list and the tiles (PG-2, PE-6). */
  change(p, i) {
    return [this.marks[i] && S.moved, p.rotate && S.rotated].filter(Boolean).join(", ");
  }

  edit(f) {
    const [order, sel] = f(this.order, this.table.selection());
    this.order = order;
    this.marks = L.movedMarks(order); // PG-2
    this.table.set(order, sel);
    this.update();
  }

  update() {
    const open = !!this.file, n = this.order.length, sel = this.table.selection().length > 0;
    this.hint.hidden = open;
    this.table.host.hidden = !open;
    if (open) {
      this.fileName.textContent = S.fileLine(this.file.name, plural(this.file.pages, S.unitPage), size(this.file.size));
      showPath(this.filePath, this.file);
      const deleted = this.file.pages - n;
      showNotes(this.el.querySelector("[data-file-notes]"), this.file, deleted && this.file.tagged ? S.tagsLost : "");
      const reordered = this.marks.some(Boolean), turned = this.order.filter((p) => p.rotate).length;
      this.info.textContent = S.infoPages(n, this.file.pages) + (deleted ? S.infoDeleted(deleted) : "") +
        (reordered ? S.infoReordered : "") +
        (turned ? S.infoRotated(turned) : "") + (!deleted && !reordered && !turned ? S.infoUnchanged : ""); // PG-7
    } else {
      this.fileName.textContent = S.noFile;
      showPath(this.filePath, null);
      this.info.textContent = "";
    }
    const changed = open && (n !== this.file.pages || this.marks.some(Boolean) || this.order.some((p) => p.rotate));
    this.enable({ // PG-5
      open: true, up: sel, down: sel, top: sel, bottom: sel, remove: sel,
      left: sel, right: sel, extract: sel, reverse: n > 1, reset: changed, run: open,
    });
  }

  /** Shows a file; one that can't be read leaves the current one (PG-1). */
  load(info) {
    if (info.error) {
      this.result.error(S.failOpen(info.name), info.error);
      return;
    }
    this.file = info;
    this.order = original(info.pages);
    this.marks = L.movedMarks(this.order);
    this.table.set(this.order, []);
    this.result.clear();
    this.update();
  }

  async open() {
    const r = await this.dialog(() => api.openDialog(S.titleOpen, false));
    if (r) this.load(r.files[0]);
  }

  async drop(files) {
    const [ok, bad] = await this.uploadAll(files.slice(0, 1));
    if (ok.length) this.load(ok[0]);
    else if (bad.length) this.result.error(S.failOpen(bad[0].name), bad[0].error);
  }

  deletePages() {
    const sel = this.table.selection();
    if (!sel.length) return;
    if (sel.length >= this.order.length) return this.result.error(S.failLastPage); // PG-4
    this.edit((o, s) => [L.remove(o, s), []]);
  }

  /** Saves the pages; selection: only the selected ones, under another name
   * (PE-8). */
  save(order, selection = false) {
    if (!this.file || !order.length) return;
    const pages = order.map((p) => ({ page: p.page, rotate: p.rotate }));
    this.runJob({
      saveTitle: selection ? S.titleSaveSelection : S.titleSaveEdited, near: this.file.handle,
      save: { suffix: selection ? "pages" : "edited" },
      request: { tool: "rearrange", inputs: [this.file.handle], options: { pages } },
      running: S.runSave, failText: S.failSave,
      done: (j) => S.doneSave(j.output.name, plural(pages.length, S.unitPage), duration(j.ms)) +
        (j.result?.lost?.length ? " · " + S.lost(and(j.result.lost)) : ""), // PE-4
    });
  }
}
