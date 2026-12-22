// The Proton Pass export viewer (docs/SPEC-passwords.md). The passphrase and
// everything decrypted stay in this document (PW-1): nothing here may store,
// log or send them. web/test/passwords.test.mjs checks the sources for the
// browser features that would (PSEC-2).

import * as api from "../js/api.js";
import { buildNav } from "../js/nav.js";
import { ResultLine } from "../js/result.js";
import { Table } from "../js/table.js";
import { env } from "./env.js";
import * as engine from "./engine.js";
import { index, filter, age, spaced, lockReason } from "./list.js";
import { P } from "./strings.js";

const $ = (id) => document.getElementById(id);
const REVEAL_MS = 30000; // PUI-3
const OLD_DAYS = 90; // PIN-4
const MAX_DROP = 100 * 2 ** 20;
const MASK = "••••••••";
const date = (ms) => new Date(ms).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });

const make = (tag, cls, text) => {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
};

class Viewer {
  constructor() {
    this.file = null; // {name, bytes (encrypted), made}
    this.engine = null; // while unlocked
    this.data = null; // the list, without secrets
    this.shown = [];
    this.current = null; // the item in the details
    this.revealed = null; // {field, until, show()}
    this.busy = false;
    this.input = Date.now();
    this.hiddenAt = 0;
    this.result = new ResultLine($("result"));

    const { buttons, order } = buildNav((id) => this.leave(id));
    this.order = order;
    buttons.find((b) => b.dataset.page === "passwords")?.setAttribute("aria-current", "page");

    this.table = new Table($("table"), {
      name: P.table, single: true,
      columns: [{ title: P.colTitle }, { title: P.colUser, muted: true }, { title: P.colType, width: 90, muted: true }, { title: P.colVault, width: 110, muted: true }],
      cells: (it) => [it.title + (it.trashed ? ` (${P.trashed})` : ""), it.subtitle, it.type, it.vault],
      onChange: () => this.select(this.shown[this.table.selection()[0]]),
    });

    $("open").addEventListener("click", () => this.open());
    $("unlock").addEventListener("click", () => this.unlock());
    $("passphrase").addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); this.unlock(); } });
    $("lock").addEventListener("click", () => this.lock(P.locked));
    $("search").addEventListener("input", () => this.filter());
    $("search").addEventListener("keydown", (e) => {
      if (e.key === "ArrowDown" || e.key === "Enter") { e.preventDefault(); this.table.focus(); }
      else if (e.key === "Escape" && $("search").value) { e.preventDefault(); $("search").value = ""; this.filter(); }
    });
    $("table").addEventListener("keydown", (e) => {
      if (e.key === "Enter") { e.preventDefault(); $("details").querySelector("button")?.focus(); }
    });
    $("vault").addEventListener("change", () => this.filter());
    $("trash").addEventListener("change", () => this.filter());

    addEventListener("keydown", (e) => this.key(e), true);
    addEventListener("keyup", (e) => { if (e.key === "Alt") document.body.classList.remove("show-keys"); });
    addEventListener("blur", () => document.body.classList.remove("show-keys"));
    for (const type of ["keydown", "pointerdown", "pointermove", "wheel"]) {
      addEventListener(type, () => { this.input = Date.now(); }, { capture: true, passive: true });
    }
    document.addEventListener("visibilitychange", () => {
      this.tick(); // before anything is shown again
      this.hiddenAt = document.hidden ? Date.now() : 0;
    });
    setInterval(() => this.tick(), 250);
    addEventListener("pagehide", () => this.lock("", true)); // PW-2, also for the browser's page cache
    this.setupDrop();

    api.keepAlive((st) => { $("version").textContent = $("version").title = st.version || ""; }, () => {
      this.lock("");
      $("ended").hidden = false;
      window.close();
    });
    api.watchWindow();
    this.banners();
    this.ready = this.begin();
  }

  async begin() {
    this.setBusy(true);
    const ok = await engine.available();
    this.setBusy(false);
    if (!ok) {
      this.setBusy(true); // for good: nothing works without it
      this.result.error(P.missing);
    } else {
      $("open").focus();
    }
  }

  setBusy(on) {
    this.busy = on;
    for (const id of ["open", "unlock", "passphrase"]) $(id).disabled = on;
  }

  /** PUI-7 */
  banners() {
    const list = [];
    if (!env.appWindow) list.push(P.noWindow);
    if (env.forcedExtensions) list.push(P.extensions);
    if (this.file && age(this.file.made, Date.now()) >= OLD_DAYS) list.push(P.old);
    if (this.data && !/^1\./.test(this.data.version)) list.push(P.version(this.data.version));
    $("banners").replaceChildren(...list.map((t) => make("div", "", t)));
    $("banners").hidden = !list.length;
  }

  leave(id) {
    if (id !== "passwords") location.assign("/#" + id);
  }

  // --- opening (section 4) -----------------------------------------------------

  async open() {
    if (this.busy) return;
    this.setBusy(true);
    try {
      const r = await api.openExport(P.openTitle);
      if (r.cancelled) return;
      const f = r.files[0];
      this.result.running(P.reading);
      const { bytes, made } = await api.readExport(f.handle);
      await this.take(f.name, bytes, made);
    } catch (e) {
      this.fail(e);
    } finally {
      this.setBusy(false);
    }
    this.afterOpen();
  }

  /** A dropped file is read here and not uploaded (PIN-1). */
  async drop(files) {
    if (this.busy) return;
    if (files.length !== 1) return this.result.error(P.oneFile);
    if (files[0].size > MAX_DROP) return this.result.error(P.tooLarge);
    this.setBusy(true);
    try {
      let bytes;
      try { bytes = new Uint8Array(await files[0].arrayBuffer()); } catch { throw new Error(P.failRead); }
      await this.take(files[0].name, bytes, files[0].lastModified);
    } catch (e) {
      this.fail(e);
    } finally {
      this.setBusy(false);
    }
    this.afterOpen();
  }

  /** Checks the file and shows it; a bad one changes nothing. */
  async take(name, bytes, made) {
    const e = await engine.start();
    try { made = e.load(bytes) || made; } finally { e.quit(); }
    this.lock("");
    this.file = { name, bytes, made };
    const days = age(made, Date.now());
    $("file-name").textContent = $("file-name").title = name;
    $("file-info").textContent = P.exported(date(made), days ? P.daysAgo(days) : P.today);
    $("unlock-row").hidden = false;
    this.banners();
  }

  afterOpen() { if (this.file && !this.engine) $("passphrase").focus(); }

  fail(e) {
    if (e?.status === 0) return void ($("ended").hidden = false);
    this.result.error(e?.message || P.failEngine);
  }

  async unlock() {
    if (this.busy || !this.file) return;
    const field = $("passphrase");
    this.result.running(P.unlocking);
    this.setBusy(true);
    // The engine works in this thread: let the page show that first.
    await new Promise((r) => setTimeout(r, 50));
    let e;
    try {
      e = await engine.start();
      e.load(this.file.bytes);
      this.data = e.unlock(field.value);
      this.engine = e;
    } catch (err) {
      e?.quit();
      this.setBusy(false);
      this.result.error(err.message);
      field.focus();
      field.select(); // PIN-5
      return;
    }
    field.value = ""; // PSEC-4
    this.setBusy(false);
    this.result.clear();
    this.input = Date.now();
    index(this.data.items);
    $("vault").replaceChildren(new Option(P.allVaults, ""), ...this.data.vaults.map((v) => new Option(v, v)));
    $("vault-field").hidden = this.data.vaults.length < 2;
    $("trash").checked = false;
    $("unlock-row").hidden = true;
    $("items").hidden = false;
    this.banners();
    this.filter();
    $("search").focus();
  }

  /** Discards everything decrypted (PUI-6); the file stays open. */
  lock(text, leaving = false) {
    $("passphrase").value = "";
    if (!this.engine) return;
    this.revealed = null;
    this.engine.quit();
    this.engine = this.data = this.current = null;
    this.shown = [];
    this.table.set([]);
    $("details").replaceChildren();
    $("search").value = "";
    $("vault").replaceChildren();
    $("count").textContent = "";
    $("items").hidden = true;
    $("unlock-row").hidden = false;
    this.clearClipboard(leaving);
    this.banners();
    if (text) { this.result.clear(); this.result.ok(text); }
    else this.result.clear();
    if (!leaving) $("passphrase").focus();
  }

  /** Runs four times a second while the page is visible. */
  tick() {
    const now = Date.now();
    if (this.engine) {
      const why = lockReason({ now, input: this.input, hiddenAt: this.hiddenAt });
      if (why) return this.lock(why === "idle" ? P.lockedIdle : P.lockedHidden);
    }
    if (this.revealed) {
      if (now >= this.revealed.until) this.mask();
      else this.revealed.show();
    }
    if (this.clearAt && now >= this.clearAt) this.clearHere();
  }

  // --- the list ----------------------------------------------------------------

  filter() {
    const { items, vaults } = this.data;
    const trash = $("trash").checked;
    const old = this.current;
    this.shown = filter(items, { query: $("search").value, vault: $("vault").value, trash });
    let i = this.shown.indexOf(old);
    if (i < 0 && $("search").value.trim() && this.shown.length) i = 0;
    this.table.set(this.shown, i < 0 ? [] : [i]);
    $("none").hidden = this.shown.length > 0;
    const all = items.filter((it) => trash || !it.trashed).length;
    $("count").textContent = `${P.items(this.shown.length, all)} · ${P.vaults(vaults.length)}`;
    this.select(this.shown[i]);
  }

  select(it) {
    if (it === this.current && $("details").firstChild) return;
    this.mask();
    this.current = it || null;
    if (!it) return $("details").replaceChildren(make("p", "", P.choose));
    const out = [make("h2", "", it.title), make("p", "", P.where(it.type + (it.trashed ? `, ${P.trashed}` : ""), it.vault, it.folder)
      + (it.modified ? ` · ${P.changed(date(it.modified * 1000))}` : ""))];
    let section = "";
    for (const f of it.fields) {
      if ((f.section || "") !== section) {
        section = f.section || "";
        if (section) out.push(make("h3", "", section));
      }
      out.push(this.field(f));
    }
    if (it.files?.length) {
      out.push(make("h3", "", P.files), make("p", "", it.files.join("\n")), make("p", "", P.filesNote));
      out.at(-2).classList.add("pw-value");
    }
    $("details").replaceChildren(...out);
    $("details").scrollTop = 0;
  }

  field(f) {
    const el = make("div", "pw-field");
    const value = make("div", "pw-value", f.kind === "text" ? f.value : MASK);
    const buttons = make("div", "pw-buttons");
    const button = (text, label, run) => {
      const b = make("button", "", text);
      b.setAttribute("aria-label", label);
      b.addEventListener("click", run);
      buttons.append(b);
      return b;
    };
    if (f.kind !== "text") {
      value.classList.add("secret", "masked");
      value.setAttribute("aria-label", P.hidden);
      const b = button(P.reveal, P.revealOf(f.name), () => {
        if (this.revealed?.field === f) this.mask();
        else this.reveal(f, value, b);
      });
    }
    button(P.copy, P.copyOf(f.name), () => this.copy(f));
    el.addEventListener("keydown", (e) => { // PUI-8
      if ((e.ctrlKey || e.metaKey) && /^c$/i.test(e.key) && getSelection().isCollapsed) { e.preventDefault(); this.copy(f); }
    });
    el.append(make("div", "pw-name", f.name), value, buttons);
    return el;
  }

  /** The value of a field, for showing or copying. */
  value(f) {
    if (f.kind === "text") return f.value;
    return f.kind === "totp" ? this.engine.totp(f.id).code : this.engine.secret(f.id);
  }

  /** Shows one secret for 30 s (PUI-3); a code stays up to date (PC-4). */
  reveal(f, el, button) {
    this.mask();
    const show = () => {
      if (f.kind !== "totp") return;
      let text;
      try {
        const { code, remaining } = this.engine.totp(f.id);
        text = `${spaced(code)}  (${P.seconds(remaining)})`;
      } catch {
        text = P.badKey;
      }
      if (el.textContent !== text) el.textContent = text;
    };
    if (f.kind === "secret") el.textContent = this.engine.secret(f.id);
    el.classList.remove("masked");
    el.removeAttribute("aria-label");
    button.textContent = P.hide;
    button.setAttribute("aria-label", P.hideOf(f.name));
    this.revealed = {
      field: f, until: Date.now() + REVEAL_MS, show,
      mask: () => {
        el.textContent = MASK;
        el.classList.add("masked");
        el.setAttribute("aria-label", P.hidden);
        button.textContent = P.reveal;
        button.setAttribute("aria-label", P.revealOf(f.name));
      },
    };
    show();
  }

  mask() {
    this.revealed?.mask();
    this.revealed = null;
  }

  // --- the clipboard (PUI-4) -----------------------------------------------------

  async copy(f) {
    let text;
    try { text = this.value(f); } catch { return this.result.error(P.badKey); }
    const secret = f.kind !== "text";
    try {
      if (secret) await api.clipboard("expect");
      await navigator.clipboard.writeText(text);
    } catch {
      return this.result.error(P.failCopy);
    }
    text = "";
    if (!secret) return this.result.ok(P.copiedText);
    this.result.ok(P.copied + (env.clipboardHistory ? P.history : ""));
    // The server clears it, as a page can only do that while it has the
    // focus. It is told that something was copied, not what.
    const r = await api.clipboard("copied").catch(() => null);
    this.clearAt = r?.clears ? 0 : Date.now() + REVEAL_MS;
    if (!this.engine) this.clearClipboard(); // locked meanwhile
  }

  clearClipboard(leaving = false) {
    api.clipboard("clear", leaving).catch(() => {});
    if (this.clearAt) this.clearHere();
  }

  /** Where the server can't clear it: tries until the window has the focus. */
  clearHere() {
    if (!document.hasFocus()) return;
    this.clearAt = 0;
    navigator.clipboard.writeText("").catch(() => {});
  }

  // --- keyboard and drag and drop ------------------------------------------------

  key(e) {
    if (e.key === "Alt") return document.body.classList.add("show-keys");
    const ctrl = e.ctrlKey || e.metaKey;
    const typing = e.target.matches?.("input:not([type=checkbox])");
    if (e.altKey && !ctrl && /^[0-9]$/.test(e.key)) {
      e.preventDefault();
      const id = e.key === "0" ? "home" : this.order[Number(e.key) - 1];
      if (id) this.leave(id);
    } else if (ctrl && !e.altKey && /^k$/i.test(e.key)) {
      e.preventDefault();
      this.leave("home");
    } else if (ctrl && !e.altKey && /^[os]$/i.test(e.key)) {
      e.preventDefault(); // Ctrl+S would offer to save the page
      if (/^o$/i.test(e.key)) this.open();
    } else if (ctrl && !e.altKey && /^p$/i.test(e.key)) {
      e.preventDefault(); // nothing decrypted goes to a printer or a PDF
    } else if (e.key === "/" && !typing && !ctrl && !e.altKey) {
      e.preventDefault();
      if (this.engine) { $("search").focus(); $("search").select(); } else this.leave("home");
    } else if (e.altKey && !ctrl && /^[a-z]$/i.test(e.key)) {
      const el = [...document.querySelectorAll(`[data-key="${e.key.toLowerCase()}"]`)].find((x) => x.checkVisibility());
      if (el && !el.disabled) {
        e.preventDefault();
        el.focus();
        if (el.id !== "passphrase") el.click();
      }
    }
  }

  setupDrop() {
    let depth = 0;
    const files = (e) => [...(e.dataTransfer?.types || [])].includes("Files");
    const show = () => { $("drop-overlay").hidden = depth <= 0 || this.busy; };
    addEventListener("dragenter", (e) => { if (files(e)) { depth++; show(); } });
    addEventListener("dragleave", (e) => { if (files(e)) { depth--; show(); } });
    addEventListener("dragover", (e) => { if (files(e)) { e.preventDefault(); e.dataTransfer.dropEffect = this.busy ? "none" : "copy"; } });
    addEventListener("drop", (e) => {
      e.preventDefault();
      depth = 0;
      show();
      const list = [...e.dataTransfer.files];
      if (list.length) this.drop(list);
    });
  }
}

new Viewer();
