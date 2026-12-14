// The List / Thumbnails switch of a page (docs/SPEC-preview.md VU-1, VU-2).
// Views stands in for the page's table: both show the same items, and the
// selection carries over when switching.

import { Table } from "./table.js";
import { Grid } from "./grid.js";

export class Views {
  /**
   * @param host the page's [data-table] element
   * @param table options of the Table
   * @param grid options of the Grid, or null to have only the list (PD-6)
   * @param thumbnails whether to start with them
   */
  constructor(host, table, grid, thumbnails = false) {
    this.host = host;
    if (!grid) {
      this.active = this.table = new Table(host, table);
      return;
    }
    const part = (cls) => {
      const el = document.createElement("div");
      el.className = cls;
      host.append(el);
      return el;
    };
    host.classList.replace("table-host", "views");
    this.items = [];
    this.table = new Table(part("table-host"), table);
    this.grid = new Grid(part("grid-host"), { name: table.name, onChange: table.onChange, ...grid });

    const bar = this.bar = document.getElementById("view-bar").content.firstElementChild.cloneNode(true);
    host.closest(".body").before(bar);
    const name = `view${host.closest(".page").id}`;
    this.radios = [...bar.querySelectorAll("input[data-view]")];
    const sizes = [...bar.querySelectorAll("input[data-size]")];
    for (const r of this.radios) { r.name = name; r.addEventListener("change", () => this.show(r.value === "thumbnails")); }
    for (const r of sizes) { r.name = `${name}-size`; r.addEventListener("change", () => this.grid.size(r.value)); }
    this.sizes = bar.querySelector("[data-sizes]");
    this.grid.size("m");
    this.radios[thumbnails ? 1 : 0].checked = true;
    this.show(thumbnails);
  }

  /** Whether the tiles are shown. */
  get thumbnails() { return !!this.grid && this.active === this.grid; }

  show(thumbnails) {
    const before = this.active;
    this.active = thumbnails ? this.grid : this.table;
    this.table.host.hidden = thumbnails;
    this.grid.host.hidden = !thumbnails;
    this.sizes.hidden = !thumbnails;
    // Alt+W switches to the view that isn't shown.
    this.radios[0].dataset.key = thumbnails ? "w" : "";
    this.radios[1].dataset.key = thumbnails ? "" : "w";
    if (before && before !== this.active) this.active.set(this.items, before.selection());
  }

  set(items, sel) {
    this.items = items;
    this.active.set(items, sel);
  }

  selection() { return this.active.selection(); }
  focus() { this.active.focus(); }
}
