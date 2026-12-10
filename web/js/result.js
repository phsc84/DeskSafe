// The result line of a page (SPEC-webui UI-5).

import { S } from "./strings.js";
import * as api from "./api.js";

const CHECK = "", ERROR = "";

export class ResultLine {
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

  /** Success; output is the written file ({handle}) for Show in Explorer. */
  ok(text, output) {
    this.el.className = "result ok";
    this.el.removeAttribute("aria-busy");
    const parts = [this.#glyph(CHECK), this.#text(text)];
    if (output?.handle) {
      const link = document.createElement("button");
      link.className = "link";
      link.textContent = S.showInExplorer;
      link.addEventListener("click", () => api.reveal(output.handle).catch(() => {}));
      parts.push(link);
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
