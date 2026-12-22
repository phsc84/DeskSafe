// The sidebar (SPEC-webui UI-2), for index.html and for the documents of
// their own (docs/SPEC-passwords.md PUI-1).

import { categories, tools, toolsIn } from "./tools.js";
import { S } from "./strings.js";

/** The page Alt+digit opens, if any. */
export const pageOf = (digit) => (digit === "0" ? "home" : tools.find((t) => t.key === Number(digit))?.id);

/** Fills #nav: All tools, then the tools under their category. open(id) is
 * called on a click. Returns the buttons. */
export function buildNav(open) {
  const nav = document.getElementById("nav");
  const item = (id, glyph, text, key) => {
    const b = document.createElement("button");
    b.className = "nav-item";
    b.dataset.page = id;
    if (key) b.setAttribute("aria-keyshortcuts", key);
    b.innerHTML = `<span class="glyph" aria-hidden="true"></span><span></span>`;
    b.firstChild.textContent = glyph;
    b.lastChild.textContent = text;
    b.addEventListener("click", () => open(id));
    return b;
  };
  nav.append(item("home", "\uE80F", S.home, "Alt+0"));
  for (const c of categories) {
    const h = document.createElement("div");
    h.className = "nav-group";
    h.textContent = c.name;
    nav.append(h);
    for (const t of toolsIn(c)) {
      nav.append(item(t.id, t.glyph, t.name, t.key ? `Alt+${t.key}` : ""));
    }
  }
  return [...nav.querySelectorAll(".nav-item")];
}
