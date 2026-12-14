// Loading previews (docs/SPEC-preview.md PV-6, VU-8): a few requests at a
// time, the tiles in view first. Finished ones are kept as blob: URLs.

const MAX_OPEN = 6; // what browsers allow per server anyway
const MAX_KEPT = 800;

export class Thumbs {
  /**
   * @param load (item, signal) → promise of a URL
   * @param onReady (key, {url} or {error}) for each finished preview
   * @param free releases a URL that isn't needed any more
   */
  constructor(load, onReady, free = () => {}) {
    this.load = load;
    this.onReady = onReady;
    this.free = free;
    this.kept = new Map(); // key → {url} or {error}, the oldest first
    this.open = new Map(); // key → AbortController
    this.list = [];
  }

  get(key) { return this.kept.get(key); }

  /** Says what is wanted now, most urgent first: [{key, …}]; the first
   * `urgent` ones are in view. Requests for anything else are cancelled, and
   * as many of the others as the urgent ones need. */
  want(list, urgent = 0) {
    this.list = list;
    const keys = new Set(list.map((x) => x.key));
    const first = new Set(list.slice(0, urgent).map((x) => x.key));
    const cancel = (key) => { const ctl = this.open.get(key); this.open.delete(key); ctl.abort(); };
    for (const key of [...this.open.keys()]) if (!keys.has(key)) cancel(key);
    let missing = [...first].filter((key) => !this.kept.has(key) && !this.open.has(key)).length;
    for (const key of [...this.open.keys()].reverse()) {
      if (missing <= MAX_OPEN - this.open.size) break;
      if (!first.has(key)) cancel(key);
    }
    for (const [key, v] of this.kept) {
      if (this.kept.size <= MAX_KEPT) break;
      if (!keys.has(key)) this.#drop(key, v);
    }
    this.#pump();
  }

  /** Forgets everything, e.g. when another file is opened. */
  clear() {
    this.want([]);
    for (const [key, v] of this.kept) this.#drop(key, v);
  }

  #drop(key, v) {
    this.kept.delete(key);
    if (v.url) this.free(v.url);
  }

  #pump() {
    for (const item of this.list) {
      if (this.open.size >= MAX_OPEN) return;
      if (this.kept.has(item.key) || this.open.has(item.key)) continue;
      const ctl = new AbortController();
      this.open.set(item.key, ctl);
      this.load(item, ctl.signal).then(
        (url) => this.#done(item.key, ctl, { url }),
        (e) => this.#done(item.key, ctl, { error: e?.message || "" }));
    }
  }

  #done(key, ctl, result) {
    if (this.open.get(key) !== ctl) { // cancelled meanwhile
      if (result.url) this.free(result.url);
      return;
    }
    this.open.delete(key);
    this.kept.set(key, result);
    this.onReady(key, result);
    this.#pump();
  }
}
