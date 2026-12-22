// A table with multiple selection (SPEC-webui UI-4): click, Shift+click,
// Ctrl+click, arrow keys (with Shift), Home/End, Ctrl+A. Pages own the
// data; the table owns selection and caret, by row index.

export class Table {
  /**
   * @param host element to render into (gets focus)
   * @param opts {name, columns: [{title, width, num, muted, sort}], cells(item, i) → [text or {text, cls}], tip(item) → text,
   *              onChange(), onSort(column),
   *              single: only one row can be selected}: a column with sort has a header button that calls onSort; the page
   *              sorts its items and shows the direction with sorted().
   */
  constructor(host, opts) {
    this.host = host;
    this.opts = opts;
    this.items = [];
    this.sel = new Set();
    this.caret = -1;
    this.anchor = -1;
    host.tabIndex = 0;
    host.setAttribute("role", "grid");
    host.setAttribute("aria-multiselectable", String(!opts.single));
    host.setAttribute("aria-label", opts.name);

    const table = document.createElement("table");
    const colgroup = document.createElement("colgroup");
    const head = document.createElement("tr");
    this.heads = [];
    opts.columns.forEach((c, k) => {
      const col = document.createElement("col");
      if (c.width) col.style.width = c.width + "px";
      colgroup.append(col);
      const th = document.createElement("th");
      if (c.sort) {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "th-sort";
        b.textContent = c.title;
        b.addEventListener("click", () => opts.onSort?.(k));
        th.append(b);
      } else {
        th.textContent = c.title;
      }
      if (c.num) th.className = "num";
      this.heads.push(th);
      head.append(th);
    });
    const thead = document.createElement("thead");
    thead.append(head);
    this.tbody = document.createElement("tbody");
    table.append(colgroup, thead, this.tbody);
    host.append(table);

    this.tbody.addEventListener("mousedown", (e) => this.#click(e));
    host.addEventListener("keydown", (e) => this.#key(e));
  }

  /** Shows items and selects the rows in sel (indices). */
  set(items, sel = []) {
    this.items = items;
    this.sel = new Set(sel.filter((i) => i >= 0 && i < items.length));
    this.caret = sel.length ? sel[0] : Math.min(this.caret, items.length - 1);
    this.anchor = this.caret;
    this.tbody.replaceChildren(...items.map((item, i) => {
      const tr = document.createElement("tr");
      tr.setAttribute("role", "row");
      const tip = this.opts.tip?.(item);
      if (tip) tr.title = tip;
      this.opts.cells(item, i).forEach((cell, k) => { // a string, or {text, cls}
        const td = document.createElement("td");
        td.textContent = typeof cell === "string" ? cell : cell.text;
        const c = this.opts.columns[k];
        td.className = [c.num && "num", c.muted && "muted", cell?.cls].filter(Boolean).join(" ");
        tr.append(td);
      });
      return tr;
    }));
    this.#paint();
    if (sel.length) this.#reveal(sel[sel.length - 1]), this.#reveal(sel[0]);
  }

  /** Marks column k as sorted (dir "ascending" or "descending"), or none
   * with k < 0. */
  sorted(k, dir) {
    this.heads.forEach((th, i) => {
      if (i === k) th.setAttribute("aria-sort", dir);
      else th.removeAttribute("aria-sort");
    });
  }

  /** Selected row indices, ascending. */
  selection() { return [...this.sel].sort((a, b) => a - b); }

  selectAll() {
    if (this.opts.single) return;
    this.sel = new Set(this.items.map((_, i) => i));
    this.#paint();
    this.opts.onChange?.();
  }

  focus() { this.host.focus(); }

  #paint() {
    [...this.tbody.rows].forEach((tr, i) => {
      tr.setAttribute("aria-selected", this.sel.has(i) ? "true" : "false");
      tr.classList.toggle("caret", i === this.caret);
    });
  }

  #reveal(i) { this.tbody.rows[i]?.scrollIntoView({ block: "nearest" }); }

  #select(i, { extend = false, toggle = false } = {}) {
    if (i < 0 || i >= this.items.length) return;
    if (this.opts.single) extend = toggle = false;
    if (extend && this.anchor >= 0) {
      const [a, b] = [Math.min(this.anchor, i), Math.max(this.anchor, i)];
      this.sel = new Set(Array.from({ length: b - a + 1 }, (_, k) => a + k));
    } else if (toggle) {
      this.sel.has(i) ? this.sel.delete(i) : this.sel.add(i);
      this.anchor = i;
    } else {
      this.sel = new Set([i]);
      this.anchor = i;
    }
    this.caret = i;
    this.#paint();
    this.#reveal(i);
    this.opts.onChange?.();
  }

  #click(e) {
    const tr = e.target.closest("tr");
    if (!tr || e.button !== 0) return;
    e.preventDefault(); // no text selection; keep focus handling ours
    this.host.focus();
    this.#select(tr.sectionRowIndex, { extend: e.shiftKey, toggle: e.ctrlKey || e.metaKey });
  }

  #key(e) {
    if (e.altKey) return; // Alt+arrows are moves, handled by the page
    const n = this.items.length;
    const go = (i) => { e.preventDefault(); this.#select(Math.max(0, Math.min(n - 1, i)), { extend: e.shiftKey }); };
    switch (e.key) {
      case "ArrowDown": return go(this.caret + 1);
      case "ArrowUp": return go(this.caret < 0 ? 0 : this.caret - 1);
      case "Home": return go(0);
      case "End": return go(n - 1);
      case "PageDown": return go(this.caret + 10);
      case "PageUp": return go(this.caret - 10);
      case "a": case "A":
        if (e.ctrlKey || e.metaKey) { e.preventDefault(); this.selectAll(); }
        return;
      case " ":
        if (e.ctrlKey && this.caret >= 0) { e.preventDefault(); this.#select(this.caret, { toggle: true }); }
        return;
    }
  }
}
