// The large view of a tile (docs/SPEC-preview.md VU-6): a layer over the
// page with the picture, its caption, and the previous and next tile.
// Nothing can be changed here.

import * as api from "./api.js";
import { S } from "./strings.js";

class LargeView {
  constructor() {
    const el = this.el = document.getElementById("large-view");
    this.img = el.querySelector("img");
    this.note = el.querySelector("[data-note]");
    this.caption = el.querySelector("[data-caption]");
    [this.prev, this.next, this.closer] = el.querySelectorAll("button");
    this.prev.addEventListener("click", () => this.#go(-1));
    this.next.addEventListener("click", () => this.#go(1));
    this.closer.addEventListener("click", () => el.close());
    el.addEventListener("click", (e) => { if (e.target === el || e.target.matches(".lv-stage")) el.close(); });
    el.addEventListener("keydown", (e) => {
      const d = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
      if (d) { e.preventDefault(); this.#go(d); }
    });
    el.addEventListener("close", () => {
      this.#stop();
      this.img.removeAttribute("src");
      this.src.onClose();
    });
  }

  /** src: {i, n, item(i) → tile info with thumb, onMove(i), onClose()} */
  show(src) {
    this.src = src;
    this.el.showModal();
    this.#load();
  }

  #go(d) {
    const i = this.src.i + d;
    if (i < 0 || i >= this.src.n) return;
    this.src.i = i;
    this.src.onMove(i);
    this.#load();
  }

  #stop() {
    this.request?.abort();
    this.request = null;
    if (this.url) URL.revokeObjectURL(this.url);
    this.url = null;
  }

  async #load() {
    this.#stop();
    const { i, n } = this.src, it = this.src.item(i);
    this.prev.disabled = i === 0;
    this.next.disabled = i === n - 1;
    this.caption.textContent = it.label;
    this.img.style.transform = it.rotate ? `rotate(${it.rotate}deg)` : "";
    this.img.classList.toggle("turned", it.rotate % 180 !== 0);
    this.img.hidden = !it.thumb; // the small one until the large one is there
    if (it.thumb) this.img.src = it.thumb;
    this.note.textContent = it.error ? `${S.noPreview}: ${it.error}` : it.thumb ? "" : S.loading;
    if (it.error) return;
    const ctl = this.request = new AbortController();
    try {
      const url = await api.preview(it.handle, it.page, true, ctl.signal);
      if (this.request !== ctl) { URL.revokeObjectURL(url); return; }
      this.url = url;
      this.img.src = url;
      this.img.hidden = false;
      this.note.textContent = "";
    } catch (e) {
      if (this.request === ctl && !it.thumb) this.note.textContent = `${S.noPreview}: ${e.message}`;
    }
  }
}

let view;
export const largeView = () => (view ||= new LargeView());
