// The application shell (SPEC-webui 6.0): dashboard and tool pages,
// navigation, shortcuts, drag and drop, busy state, lifecycle.

import * as api from "./api.js";
import { categories, tools, toolsIn, categoryOf } from "./tools.js";
import { HomePage } from "./pages/home.js";
import { MergePage } from "./pages/merge.js";
import { PagesPage } from "./pages/pages.js";
import { CompressPage } from "./pages/compress.js";
import { RenamePage } from "./pages/rename.js";
import { ArchivePage } from "./pages/archive.js";
import { ConvertPage, ResizePage, ImageCompressPage } from "./pages/images.js";
import { TagCleanPage } from "./pages/tagclean.js";
import { ReplayGainPage } from "./pages/replaygain.js";
import { TagsPage } from "./pages/tags.js";
import { FolderPanel } from "./pages/folder.js";
import { S } from "./strings.js";

// Page classes of the registry's tools (UI-2a).
const pageClasses = {
  merge: MergePage, pages: PagesPage, compress: CompressPage, pdfa: ArchivePage, rename: RenamePage,
  convert: ConvertPage, resize: ResizePage, imgcompress: ImageCompressPage,
  tagclean: TagCleanPage, replaygain: ReplayGainPage, tags: TagsPage,
};

class App {
  constructor() {
    api.takeToken();
    this.busy = false;
    this.pages = { home: new HomePage(this) };
    for (const t of tools) this.pages[t.id] = new pageClasses[t.id](this);
    for (const id of ["pdfa", "convert"]) if (this.pages[id]) new FolderPanel(this.pages[id], id);
    this.buildNav();
    this.buildCrumbs();

    addEventListener("hashchange", () => this.show(location.hash.slice(1)));
    this.show(location.hash.slice(1) || "home", true);

    addEventListener("keydown", (e) => this.key(e), true);
    addEventListener("keyup", (e) => { if (e.key === "Alt") document.body.classList.remove("show-keys"); });
    addEventListener("blur", () => document.body.classList.remove("show-keys"));
    this.setupDrop();
    document.getElementById("settings-file").addEventListener("click", () => // AR-8
      api.revealSettings().catch((e) => this.target.result.error(S.failSettings, e.message)));
    api.keepAlive((st) => {
      const v = document.getElementById("version");
      v.textContent = v.title = st.version || "";
    }, () => this.gone());
    api.watchWindow();
  }

  get current() { return this.pages[this.currentId]; }

  /** What shortcuts and drops go to: the shown page, or its folder mode
   * (SPEC-folders FR-1). */
  get target() { const s = this.current.source; return s?.active ? s : this.current; }

  /** Sidebar: All tools, then the tools under their category (UI-2). */
  buildNav() {
    const nav = document.getElementById("nav");
    const item = (id, glyph, text, key) => {
      const b = document.createElement("button");
      b.className = "nav-item";
      b.dataset.page = id;
      if (key) b.setAttribute("aria-keyshortcuts", key);
      b.innerHTML = `<span class="glyph" aria-hidden="true"></span><span></span>`;
      b.firstChild.textContent = glyph;
      b.lastChild.textContent = text;
      b.addEventListener("click", () => this.open(id));
      return b;
    };
    nav.append(item("home", "", S.home, "Alt+0"));
    let n = 0;
    for (const c of categories) {
      const h = document.createElement("div");
      h.className = "nav-group";
      h.textContent = c.name;
      nav.append(h);
      for (const t of toolsIn(c)) {
        n++;
        nav.append(item(t.id, t.glyph, t.name, n <= 9 ? `Alt+${n}` : ""));
      }
    }
    this.navButtons = [...nav.querySelectorAll(".nav-item")];
    this.order = this.navButtons.slice(1).map((b) => b.dataset.page); // Alt+1…9
  }

  /** Breadcrumb "All tools › Category" on every tool page (UI-2). */
  buildCrumbs() {
    for (const t of tools) {
      const nav = this.pages[t.id].el.querySelector("[data-crumbs]");
      const link = (text, f) => {
        const b = document.createElement("button");
        b.className = "link crumb";
        b.textContent = text;
        b.addEventListener("click", f);
        return b;
      };
      const sep = document.createElement("span");
      sep.className = "crumb-sep";
      sep.setAttribute("aria-hidden", "true");
      sep.textContent = "›";
      const cat = categoryOf(t);
      nav.append(link(S.home, () => this.open("home")), sep,
        link(cat.name, () => { this.open("home"); this.pages.home.scrollTo(cat.id); }));
    }
  }

  /** Opens a page and focuses it. */
  open(id) { this.show(id, true); }

  /** Shows a page; the URL hash keeps it across reloads (UI-2). */
  show(id, focus = false) {
    if (!this.pages[id]) id = "home";
    // A page with unsaved changes may keep the user (SPEC-audio ED-7).
    if (id !== this.currentId && this.current?.confirmLeave && !this.current.confirmLeave()) {
      history.replaceState(null, "", "#" + this.currentId);
      return;
    }
    if (id !== this.currentId) this.current?.source?.left();
    this.currentId = id;
    for (const [pid, p] of Object.entries(this.pages)) p.el.hidden = pid !== id;
    for (const b of this.navButtons) {
      if (b.dataset.page === id) b.setAttribute("aria-current", "page");
      else b.removeAttribute("aria-current");
    }
    if (location.hash !== "#" + id) history.replaceState(null, "", "#" + id);
    const t = tools.find((x) => x.id === id);
    document.title = t ? `${t.name} – DeskSafe` : "DeskSafe";
    this.current.source?.shown();
    if (focus) this.current.focus();
  }

  /** Busy disables every page's buttons (UI-6). */
  setBusy(on) {
    this.busy = on;
    for (const p of Object.values(this.pages)) p.update();
  }

  /** Keyboard (UI-3). Runs in the capture phase, before the page. */
  key(e) {
    if (e.key === "Alt") { document.body.classList.add("show-keys"); return; }
    const ctrl = e.ctrlKey || e.metaKey;
    if (document.querySelector("dialog[open]")) { // a folder run's window has its own keys
      if ((ctrl && /^[os]$/i.test(e.key)) || (e.altKey && /^[0-9]$/.test(e.key))) e.preventDefault();
      return;
    }
    const typing = e.target.matches?.("input[type=search], input[type=text], textarea");
    if (e.altKey && !ctrl && /^[0-9]$/.test(e.key)) {
      const id = e.key === "0" ? "home" : this.order[Number(e.key) - 1];
      if (id) { e.preventDefault(); this.open(id); }
      return;
    }
    if ((ctrl && !e.altKey && (e.key === "k" || e.key === "K")) || (e.key === "/" && !typing && !ctrl && !e.altKey)) {
      e.preventDefault();
      this.show("home");
      this.pages.home.focusSearch();
      return;
    }
    const p = this.target;
    if (!p.actions) return; // the dashboard has no tool shortcuts
    if (e.key === "Escape" && p.jobId) { e.preventDefault(); p.do("cancel"); return; } // PU-7
    if (ctrl && !e.altKey && (e.key === "o" || e.key === "O")) {
      e.preventDefault(); p.do(p.openAction()); return;
    }
    if (ctrl && !e.altKey && (e.key === "s" || e.key === "S")) {
      e.preventDefault();
      const b = p.buttons[p.primaryAction()];
      if (b && !b.disabled) p.do(p.primaryAction());
      return;
    }
    const inTable = p.table && e.target.closest?.("[data-table]");
    if (inTable && !ctrl && !e.altKey && e.key === "Delete") { e.preventDefault(); p.do("remove"); return; }
    if (inTable && e.altKey && !ctrl && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
      e.preventDefault(); p.do(e.key === "ArrowUp" ? "up" : "down"); return;
    }
    if (inTable && p.table.thumbnails && e.altKey && !ctrl && (e.key === "ArrowLeft" || e.key === "ArrowRight")) { // VU-5
      e.preventDefault(); p.do(e.key === "ArrowLeft" ? "up" : "down"); return;
    }
    // Access keys of the shown page (Alt + underlined letter, UI-9).
    if (e.altKey && !ctrl && /^[a-z]$/i.test(e.key)) {
      const el = [...this.current.el.querySelectorAll(`[data-key="${e.key.toLowerCase()}"]`)].find((x) => x.checkVisibility());
      if (el && !el.disabled) { e.preventDefault(); el.click(); el.focus(); }
    }
  }

  /** Files dropped anywhere on the window go to the shown page (DND-1). */
  setupDrop() {
    const overlay = document.getElementById("drop-overlay");
    let depth = 0;
    const hasFiles = (e) => [...(e.dataTransfer?.types || [])].includes("Files");
    const accepts = (p) => p.accept || /\.pdf$/i; // pages say which files they take
    addEventListener("dragenter", (e) => {
      if (!hasFiles(e)) return;
      depth++;
      overlay.hidden = this.busy || !this.current.actions || this.target.noDrop;
      overlay.querySelector("[data-drop-text]").textContent = this.current.dropText || S.dropPdfs;
    });
    addEventListener("dragleave", () => { if (--depth <= 0) { depth = 0; overlay.hidden = true; } });
    addEventListener("dragover", (e) => { if (hasFiles(e)) { e.preventDefault(); e.dataTransfer.dropEffect = this.busy ? "none" : "copy"; } });
    addEventListener("drop", (e) => {
      e.preventDefault();
      depth = 0; overlay.hidden = true;
      if (this.busy) return;
      const files = [...e.dataTransfer.files];
      const p = this.target;
      if (!p.actions || p.noDrop) { if (files.length) p.drop(files); return; } // DB-4, RN-1, FR-1
      if (p.source && [...e.dataTransfer.items].some((i) => i.webkitGetAsEntry?.()?.isDirectory)) {
        p.result.error(S.failDropFolder); // FR-1
        return;
      }
      const ok = files.filter((f) => accepts(this.current).test(f.name));
      if (!ok.length) { if (files.length) this.current.result.error(this.current.failDropText || S.failDrop); return; }
      this.current.drop(ok);
    });
  }

  /** The server has ended: say so instead of failing silently (UI-10). */
  gone() {
    document.getElementById("ended").hidden = false;
    window.close(); // allowed in some app windows; harmless otherwise
  }
}

new App();
