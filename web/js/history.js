// Undo and redo for the lists of Merge and Edit pages (SPEC-webui UI-10a):
// earlier states, kept in the page's memory. Without the page, so it can be
// tested.

export class History {
  constructor(limit = 100) {
    this.limit = limit;
    this.clear();
  }

  clear() { this.past = []; this.future = []; }

  get canUndo() { return this.past.length > 0; }
  get canRedo() { return this.future.length > 0; }

  /** Remembers a state before it is changed. */
  push(state) {
    this.past.push(state);
    if (this.past.length > this.limit) this.past.shift();
    this.future = [];
  }

  /** Returns the state before current, which can be redone then. */
  undo(current) {
    if (!this.canUndo) return null;
    this.future.push(current);
    return this.past.pop();
  }

  redo(current) {
    if (!this.canRedo) return null;
    this.past.push(current);
    return this.future.pop();
  }

  /** All remembered states. */
  states() { return [...this.past, ...this.future]; }
}
