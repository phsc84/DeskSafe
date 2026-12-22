// The dashboard (SPEC-webui 6.0a): search and tool cards by category.

import { categories, toolsIn, search } from "../tools.js";
import { ResultLine } from "../result.js";
import { S } from "../strings.js";

export class HomePage {
  constructor(app) {
    this.app = app;
    this.el = document.getElementById("page-home");
    this.input = this.el.querySelector("#search");
    this.grid = this.el.querySelector("#dashboard");
    this.result = new ResultLine(this.el.querySelector("[data-result]"));
    this.sections = new Map();

    for (const c of categories) {
      const tools = toolsIn(c);
      const sec = document.createElement("section");
      sec.className = "category";
      sec.id = "cat-" + c.id;
      sec.setAttribute("aria-labelledby", "cat-h-" + c.id);
      const head = document.createElement("div");
      head.className = "category-head";
      head.innerHTML = `<h2 id="cat-h-${c.id}"></h2><span class="count"></span>`;
      head.querySelector("h2").textContent = c.name;
      head.querySelector(".count").textContent = tools.length === 1 ? "1 tool" : `${tools.length} tools`;
      const cards = document.createElement("div");
      cards.className = "cards";
      for (const t of tools) cards.append(this.#card(t));
      sec.append(head, cards);
      this.grid.append(sec);
      this.sections.set(c.id, sec);
    }

    this.input.addEventListener("input", () => this.filter());
    this.input.addEventListener("keydown", (e) => {
      if (e.key === "Enter") { e.preventDefault(); const first = search(this.input.value)[0]; if (first) this.openTool(first.id); }
      else if (e.key === "Escape" && this.input.value) { e.preventDefault(); this.input.value = ""; this.filter(); }
      else if (e.key === "ArrowDown") { e.preventDefault(); this.#visibleCards()[0]?.focus(); }
    });
    this.grid.addEventListener("keydown", (e) => this.#arrows(e));
  }

  #card(t) {
    const a = document.createElement("a");
    a.className = "tool-card";
    a.href = t.href || "#" + t.id;
    a.dataset.tool = t.id;
    a.innerHTML = `<span class="glyph" aria-hidden="true"></span><span class="tool-name"></span><span class="tool-desc"></span>`;
    a.querySelector(".glyph").textContent = t.glyph;
    a.querySelector(".tool-name").textContent = t.name;
    a.querySelector(".tool-desc").textContent = t.desc;
    a.addEventListener("click", (e) => { e.preventDefault(); this.openTool(t.id); });
    a.addEventListener("keydown", (e) => { if (e.key === " ") { e.preventDefault(); this.openTool(t.id); } });
    return a;
  }

  /** Opens a tool; the search is cleared, so the dashboard is complete
   * again when the user comes back. */
  openTool(id) {
    if (this.input.value) { this.input.value = ""; this.filter(); }
    this.app.open(id);
  }

  /** Shows only matching cards; hides empty categories (DB-3). */
  filter() {
    const hits = new Set(search(this.input.value).map((t) => t.id));
    for (const card of this.grid.querySelectorAll(".tool-card")) card.hidden = !hits.has(card.dataset.tool);
    for (const sec of this.sections.values()) sec.hidden = !sec.querySelector(".tool-card:not([hidden])");
    if (hits.size) this.result.clear();
    else this.result.error(S.noMatch(this.input.value.trim()));
  }

  #visibleCards() { return [...this.grid.querySelectorAll(".tool-card:not([hidden])")]; }

  /** Arrow keys move between cards (DB-2): left/right in order, up/down to
   * the nearest card in the row above or below. */
  #arrows(e) {
    if (!e.target.classList?.contains("tool-card")) return;
    const cards = this.#visibleCards();
    const i = cards.indexOf(e.target);
    const r = e.target.getBoundingClientRect();
    let next;
    if (e.key === "ArrowRight") next = cards[i + 1];
    else if (e.key === "ArrowLeft") next = cards[i - 1];
    else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      const down = e.key === "ArrowDown";
      const rows = cards.filter((c) => { const t = c.getBoundingClientRect().top; return down ? t > r.top + 1 : t < r.top - 1; });
      if (!down && !rows.length) { e.preventDefault(); return this.input.focus(); }
      const rowTop = down ? Math.min(...rows.map((c) => c.getBoundingClientRect().top)) : Math.max(...rows.map((c) => c.getBoundingClientRect().top));
      next = rows.filter((c) => c.getBoundingClientRect().top === rowTop)
        .sort((a, b) => Math.abs(a.getBoundingClientRect().left - r.left) - Math.abs(b.getBoundingClientRect().left - r.left))[0];
    } else return;
    if (next) { e.preventDefault(); next.focus(); }
  }

  /** Scrolls to a category section (breadcrumb, UI-2). */
  scrollTo(categoryId) { this.sections.get(categoryId)?.scrollIntoView({ block: "start" }); }

  focusSearch() { this.input.focus(); this.input.select(); }

  focus() { this.input.focus(); }
  update() {}
  drop() { this.result.error(S.dropOnHome); } // DB-4
}
