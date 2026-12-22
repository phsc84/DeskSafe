// A question before something is lost (SPEC-webui UI-10b), with buttons that
// say what they do. The safe answer has the focus, and Esc means it.

let el;

function build() {
  el = document.createElement("dialog");
  el.className = "run-dialog ask";
  el.innerHTML = `<form method="dialog"><h2></h2><div class="rd-buttons"><span class="spacer"></span>
    <button value="yes"></button><button class="primary" value="no" autofocus></button></div></form>`;
  document.body.append(el);
}

/** Shows text; resolves with true for yes and false for no. */
export function ask(text, yes, no) {
  if (!el) build();
  el.querySelector("h2").textContent = text;
  el.setAttribute("aria-label", text);
  const [y, n] = el.querySelectorAll("button");
  y.textContent = yes;
  n.textContent = no;
  el.returnValue = "no";
  el.showModal();
  return new Promise((resolve) => {
    el.addEventListener("close", () => resolve(el.returnValue === "yes"), { once: true });
  });
}

/** Lets the user choose one of items ({id, text, desc}); resolves with its id,
 * or "" when cancelled. */
export function choose(text, items, cancel) {
  const el = document.createElement("dialog");
  el.className = "run-dialog choose";
  el.setAttribute("aria-label", text);
  el.innerHTML = `<form method="dialog"><h2></h2><div class="choices"></div><div class="rd-buttons"><span class="spacer"></span>
    <button value=""></button></div></form>`;
  el.querySelector("h2").textContent = text;
  el.querySelector(".rd-buttons button").textContent = cancel;
  el.querySelector(".choices").append(...items.map((it) => {
    const b = document.createElement("button");
    b.value = it.id;
    b.className = "choice";
    const line = (cls, t) => { const s = document.createElement("span"); s.className = cls; s.textContent = t; return s; };
    b.append(line("tool-name", it.text), line("tool-desc", it.desc));
    return b;
  }));
  document.body.append(el);
  el.showModal();
  return new Promise((resolve) => {
    el.addEventListener("close", () => { el.remove(); resolve(el.returnValue); }, { once: true });
  });
}
