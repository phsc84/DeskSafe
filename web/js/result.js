// The result line of a page (SPEC-webui UI-5).

import { S } from "./strings.js";
import * as api from "./api.js";
import { toolsFor } from "./tools.js";

const CHECK = "", ERROR = "";

export class ResultLine {
  /** (tool, output) → hands an output to another tool; set by the app. */
  static useIn = null;

  constructor(el) { this.el = el; this.clear(); }

  clear() { this.el.className = "result"; this.el.replaceChildren(); }

  running(text) {
    this.el.className = "result running";
    const bar = document.createElement("span");
    bar.className = "progress";
    bar.setAttribute("role", "progressbar");
    this.el.replaceChildren(bar, this.#text(text));
    this.el.setAttribute("aria-busy", "true");
  }

  /** Determinate progress (SPEC-images IU-4): fraction 0..1. */
  progress(fraction, text) {
    let bar = this.el.querySelector(".progress.determinate");
    if (!bar) {
      this.el.className = "result running";
      bar = document.createElement("span");
      bar.className = "progress determinate";
      bar.setAttribute("role", "progressbar");
      bar.setAttribute("aria-valuemin", "0");
      bar.setAttribute("aria-valuemax", "100");
      bar.append(document.createElement("i"));
      this.el.replaceChildren(bar, this.#text(""));
      this.el.setAttribute("aria-busy", "true");
    }
    const pct = Math.round(100 * Math.max(0, Math.min(1, fraction)));
    bar.firstChild.style.width = pct + "%";
    bar.setAttribute("aria-valuenow", String(pct));
    this.el.querySelector(".text").textContent = text;
  }

  /** Success; output is the written file ({handle, name}), for Show in
   * Explorer and, if it is the only one, Open and Use in (UX-4). */
  ok(text, output, { several = false } = {}) {
    this.el.className = "result ok";
    this.el.removeAttribute("aria-busy");
    const parts = [this.#glyph(CHECK), this.#text(text)];
    if (output?.handle) {
      const tools = !several && ResultLine.useIn ? toolsFor([output.name || ""], true) : [];
      if (tools.length) parts.push(this.#useIn(tools, output), this.#link(S.openFile, () =>
        api.openFile(output.handle).catch((e) => this.error(S.failOpenFile, e.message))));
      parts.push(this.#link(S.showInExplorer, () => api.reveal(output.handle).catch(() => {})));
    }
    this.el.replaceChildren(...parts);
  }

  /** Error: one sentence, details in the tooltip. */
  error(text, details) {
    this.el.className = "result error";
    this.el.removeAttribute("aria-busy");
    const t = this.#text(text);
    if (details) t.title = details;
    this.el.replaceChildren(this.#glyph(ERROR), t);
  }

  #link(text, action) {
    const b = document.createElement("button");
    b.className = "link";
    b.textContent = text;
    b.addEventListener("click", action);
    return b;
  }

  #useIn(tools, output) {
    const here = this.el.closest(".page")?.id.replace("page-", "");
    const sel = document.createElement("select");
    sel.setAttribute("aria-label", S.useIn);
    sel.append(new Option(S.useIn, ""), ...tools.filter((t) => t.id !== here).map((t) => new Option(t.name, t.id)));
    sel.addEventListener("change", () => { const id = sel.value; sel.value = ""; if (id) ResultLine.useIn(id, output); });
    return sel;
  }

  #glyph(code) {
    const g = document.createElement("span");
    g.className = "glyph";
    g.setAttribute("aria-hidden", "true");
    g.textContent = code;
    return g;
  }

  #text(text) {
    const t = document.createElement("span");
    t.className = "text";
    t.setAttribute("role", "status");
    t.textContent = text;
    return t;
  }
}

/** First sentence of a server error, capitalized, with a full stop. */
export function short(message) {
  let s = String(message || "").split("\n")[0].trim();
  if (!s) return "";
  if (s.length > 120) s = s.slice(0, 119) + "…";
  s = s[0].toUpperCase() + s.slice(1);
  return /[.…]$/.test(s) ? s : s + ".";
}
