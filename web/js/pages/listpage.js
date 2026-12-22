// A page whose list the user arranges: Merge and Edit pages. Every change can
// be undone (SPEC-webui UI-10a).

import { History } from "../history.js";
import { Page } from "./base.js";

export class ListPage extends Page {
  constructor(app, id) {
    super(app, id);
    this.history = new History();
    this.list = [];
  }

  /** Changes the list: f(items, selection) returns the new ones. */
  edit(f) {
    const before = [this.list, this.table.selection()];
    const [list, sel] = f(...before);
    if (list.length !== before[0].length || list.some((x, i) => x !== before[0][i])) this.history.push(before);
    this.show(list, sel);
  }

  /** Steps through the history; dir is "undo" or "redo". */
  step(dir) {
    const state = this.history[dir]([this.list, this.table.selection()]);
    if (!state) return;
    this.result.clear();
    this.show(...state);
  }

  show(list, sel) {
    this.list = list;
    this.table.set(list, sel);
    this.update();
  }

  /** For enable(): what the history allows. */
  steps() { return { undo: this.history.canUndo, redo: this.history.canRedo }; }
}
