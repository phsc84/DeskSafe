// A grid of tiles with previews (docs/SPEC-preview.md section 7): pages of a
// PDF, files to merge, pictures. It takes the same data as the table
// (table.js) and behaves like it; Views (views.js) switches between the two.

import * as api from "./api.js";
import { S } from "./strings.js";
import { Thumbs } from "./thumbs.js";
import { select, key, dropIndex } from "./gridnav.js";
import { largeView } from "./largeview.js";

const AHEAD = 300; // tiles out of view that are loaded, too
const DRAG = "application/x-desksafe-tiles";
let ids = 0;

/** Turns a picture inside its box, whose proportions (width / height) are
 * those of the turned picture. */
function turnPicture(img, deg, ratio) {
  if (deg % 180) { // as wide as the box is high, and the other way round
    img.style.width = `${100 / ratio}%`;
    img.style.height = `${100 * ratio}%`;
  }
  img.style.transform = `rotate(${deg}deg)`;
}

export class Grid {
  /**
   * @param host element to render into (gets focus)
   * @param opts {name, onChange(), onReorder(sel, index) if tiles can be dragged,
   *   tile(item, i) → {handle, page, w, h, rotate, caption, sub, badge, mark, label, tip, error}}
   *   handle and page name the preview; w and h are the picture's proportions,
   *   rotate how far it is shown turned (degrees);
   *   badge is a short word, mark "ok" or "bad"; error: there is no preview
   */
  constructor(host, opts) {
    this.host = host;
    this.opts = opts;
    this.id = `grid${++ids}`;
    this.items = [];
    this.tiles = []; // {el, box, info, key}
    this.st = { n: 0, cols: 1, sel: new Set(), caret: -1, anchor: -1 };
    this.visible = new Set();
    this.shown = false;
    host.tabIndex = 0;
    host.setAttribute("role", "listbox");
    host.setAttribute("aria-multiselectable", "true");
    host.setAttribute("aria-label", opts.name);
    this.line = document.createElement("div"); // where a drop goes (VU-7)
    this.line.className = "drop-line";
    this.line.hidden = true;

    this.thumbs = new Thumbs((t, signal) => api.preview(t.handle, t.page, false, signal),
      (k) => { for (const t of this.tiles) if (t.key === k) this.#paintThumb(t); },
      (url) => URL.revokeObjectURL(url));
    // Which tiles are in view, with one screen height around (VU-8).
    this.seen = new IntersectionObserver((entries) => {
      for (const e of entries) {
        const i = Number(e.target.dataset.i);
        if (e.isIntersecting) this.visible.add(i); else this.visible.delete(i);
      }
      this.#load();
    }, { root: host, rootMargin: "100% 0px" });
    // Whether the grid itself is: not in List view or on another page.
    new IntersectionObserver(([e]) => { this.shown = e.isIntersecting; this.#load(); }).observe(host);

    host.addEventListener("mousedown", (e) => this.#down(e));
    host.addEventListener("click", (e) => this.#click(e));
    host.addEventListener("dblclick", (e) => { const i = this.#at(e); if (i >= 0) this.#large(i); });
    host.addEventListener("keydown", (e) => this.#key(e));
    if (opts.onReorder) this.#dragging();
  }

  /** Shows items and selects the tiles in sel (indices). */
  set(items, sel = []) {
    this.items = items;
    const ok = sel.filter((i) => i >= 0 && i < items.length);
    const caret = ok.length ? ok[0] : Math.min(this.st.caret, items.length - 1);
    this.st = { ...this.st, n: items.length, sel: new Set(ok), caret, anchor: caret };
    this.seen.disconnect();
    this.visible.clear();
    this.tiles = items.map((item, i) => this.#tile(item, i));
    this.host.replaceChildren(...this.tiles.map((t) => t.el), this.line);
    for (const t of this.tiles) this.seen.observe(t.el);
    this.#paint();
    if (ok.length) { this.#reveal(ok[ok.length - 1]); this.#reveal(ok[0]); }
    if (!items.length) this.thumbs.clear();
  }

  /** Selected indices, ascending. */
  selection() { return [...this.st.sel].sort((a, b) => a - b); }

  focus() { this.host.focus(); }

  /** Tile width: s, m or l (VU-2). */
  size(s) {
    this.host.dataset.size = s;
    if (this.st.caret >= 0) this.#reveal(this.st.caret);
  }

  // --- tiles ---------------------------------------------------------------------

  #tile(item, i) {
    const info = this.opts.tile(item, i);
    const el = document.createElement("div");
    el.className = "tile";
    el.id = `${this.id}-${i}`;
    el.dataset.i = i;
    el.setAttribute("role", "option");
    el.setAttribute("aria-label", info.label);
    if (info.tip) el.title = info.tip;
    if (this.opts.onReorder) el.draggable = true;

    const frame = document.createElement("div");
    frame.className = "tile-frame";
    const box = document.createElement("div");
    box.className = "tile-thumb";
    let [w, h] = info.w > 0 && info.h > 0 ? [info.w, info.h] : [3, 4];
    if (info.rotate % 180) [w, h] = [h, w];
    box.style.width = `${(100 * Math.min(1, w / h)).toFixed(2)}%`; // VU-3: the shape is known before the picture
    box.style.height = `${(100 * Math.min(1, h / w)).toFixed(2)}%`;
    frame.append(box);

    const cap = document.createElement("div");
    cap.className = "tile-caption";
    const line = (cls, text) => {
      const s = document.createElement("span");
      s.className = cls;
      s.textContent = text;
      cap.append(s);
    };
    if (info.mark) line(`glyph tile-mark ${info.mark}`, info.mark === "ok" ? "" : "");
    line("tile-name", info.caption);
    if (info.badge) line("tile-badge", info.badge);
    if (info.sub) line("tile-sub", info.sub);
    el.append(frame, cap);
    const t = { el, box, info, w, h, key: `${info.handle}/${info.page || 0}` };
    this.#paintThumb(t);
    return t;
  }

  #paintThumb(t) {
    const got = t.info.error ? { error: t.info.error } : this.thumbs.get(t.key);
    if (!got) return;
    if (got.url) {
      const img = document.createElement("img");
      img.src = got.url;
      img.alt = ""; // the caption says what it is
      img.draggable = false;
      if (t.info.rotate) turnPicture(img, t.info.rotate, t.w / t.h);
      t.box.replaceChildren(img);
      return;
    }
    t.box.classList.add("none"); // PV-5
    t.box.textContent = S.noPreview;
    t.box.title = got.error;
  }

  #paint() {
    this.tiles.forEach((t, i) => {
      t.el.setAttribute("aria-selected", this.st.sel.has(i) ? "true" : "false");
      t.el.classList.toggle("caret", i === this.st.caret);
    });
    if (this.st.caret >= 0) this.host.setAttribute("aria-activedescendant", `${this.id}-${this.st.caret}`);
    else this.host.removeAttribute("aria-activedescendant");
  }

  #reveal(i) { this.tiles[i]?.el.scrollIntoView({ block: "nearest" }); }

  /** Asks for the previews: tiles in view, then the ones after, then the
   * ones before (PV-6); none while the grid isn't shown. */
  #load() {
    if (!this.shown) return this.thumbs.want([]);
    const seen = [...this.visible].sort((a, b) => a - b);
    const from = seen[0] ?? 0;
    const order = [...seen];
    for (let k = 0; k < this.tiles.length && order.length < seen.length + AHEAD; k++) {
      const i = (from + k) % this.tiles.length;
      if (!this.visible.has(i)) order.push(i);
    }
    const wanted = (list) => list.map((i) => this.tiles[i]).filter((t) => t && !t.info.error)
      .map((t) => ({ key: t.key, handle: t.info.handle, page: t.info.page }));
    this.thumbs.want(wanted(order), wanted(seen).length);
  }

  // --- selection -----------------------------------------------------------------

  #at(e) { return Number(e.target.closest?.(".tile")?.dataset.i ?? -1); }

  #apply(st, reveal = true) {
    this.st = st;
    this.#paint();
    if (reveal) this.#reveal(st.caret);
    this.opts.onChange?.();
  }

  #down(e) {
    if (e.button !== 0) return;
    const i = this.#at(e);
    if (i < 0) return;
    this.host.focus();
    const mods = { extend: e.shiftKey, toggle: e.ctrlKey || e.metaKey };
    // A selected tile keeps the selection until the click, so that the whole
    // selection can be dragged.
    this.pending = this.st.sel.has(i) && !mods.extend && !mods.toggle;
    if (!this.pending) this.#apply(select(this.st, i, mods), false);
  }

  #click(e) {
    const i = this.#at(e);
    if (i >= 0 && this.pending) this.#apply(select(this.st, i), false);
    this.pending = false;
  }

  #columns() {
    const top = this.tiles[0]?.el.offsetTop;
    const n = this.tiles.findIndex((t) => t.el.offsetTop !== top);
    return n < 0 ? Math.max(1, this.tiles.length) : n;
  }

  #key(e) {
    if (!e.altKey && !e.ctrlKey && !e.metaKey && (e.key === "Enter" || e.key === " ")) {
      if (this.st.caret >= 0) { e.preventDefault(); this.#large(this.st.caret); }
      return;
    }
    const st = key({ ...this.st, cols: this.#columns() }, e);
    if (!st) return;
    e.preventDefault();
    this.#apply(st);
  }

  // --- large view (VU-6) -----------------------------------------------------------

  #large(i) {
    largeView().show({
      i, n: this.tiles.length,
      item: (k) => ({ ...this.tiles[k].info, thumb: this.thumbs.get(this.tiles[k].key)?.url }),
      onMove: (k) => this.#apply(select(this.st, k)),
      onClose: () => this.host.focus(),
    });
  }

  // --- drag and drop (VU-7) ----------------------------------------------------------

  #dragging() {
    const h = this.host;
    let target = -1;
    const stop = () => { this.line.hidden = true; target = -1; };
    h.addEventListener("dragstart", (e) => {
      const i = this.#at(e);
      if (i < 0) return;
      this.pending = false;
      if (!this.st.sel.has(i)) this.#apply(select(this.st, i), false);
      this.dragged = true;
      e.dataTransfer.setData(DRAG, "");
      e.dataTransfer.effectAllowed = "move";
    });
    h.addEventListener("dragend", () => { this.dragged = false; stop(); });
    h.addEventListener("dragover", (e) => {
      if (!this.dragged) return; // files from Explorer are the app's (DND-1)
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      const rects = this.tiles.map((t) => t.el.getBoundingClientRect());
      target = dropIndex(rects, e.clientX, e.clientY);
      // The line stands before the target, or after the tile the pointer is
      // on at the end of a row.
      const after = target > 0 && (target === rects.length || rects[target].top > e.clientY);
      const r = rects[after ? target - 1 : target], box = h.getBoundingClientRect();
      this.line.style.left = `${(after ? r.right + 3 : r.left - 5) - box.left + h.scrollLeft}px`;
      this.line.style.top = `${r.top - box.top + h.scrollTop}px`;
      this.line.style.height = `${r.height}px`;
      this.line.hidden = false;
      const edge = 40; // scroll near the top and bottom
      if (e.clientY < box.top + edge) h.scrollTop -= 12;
      else if (e.clientY > box.bottom - edge) h.scrollTop += 12;
    });
    h.addEventListener("dragleave", (e) => { if (!h.contains(e.relatedTarget)) stop(); });
    h.addEventListener("drop", (e) => {
      if (!this.dragged) return;
      e.preventDefault();
      e.stopPropagation();
      const to = target;
      stop();
      if (to >= 0) this.opts.onReorder(this.selection(), to);
    });
  }
}
