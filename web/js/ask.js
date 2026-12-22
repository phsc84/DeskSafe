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
