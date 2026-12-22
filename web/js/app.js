// The application shell (SPEC-webui 6.0): dashboard and tool pages,
// navigation, shortcuts, drag and drop, busy state, lifecycle.

import * as api from "./api.js";
import { tools, categoryOf, toolsFor } from "./tools.js";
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
import { buildNav, pageOf } from "./nav.js";
import { ResultLine } from "./result.js";
import { choose } from "./ask.js";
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
    ResultLine.useIn = (id, output) => this.useIn(id, output);
    this.pages = { home: new HomePage(this) };
    for (const t of tools) if (!t.href) this.pages[t.id] = new pageClasses[t.id](this);
    for (const id of ["pdfa", "convert"]) if (this.pages[id]) new FolderPanel(this.pages[id], id);
    this.buildNav();
    this.buildCrumbs();

    addEventListener("hashchange", () => this.show(location.hash.slice(1)));
    this.show(location.hash.slice(1) || "home", true);

    addEventListener("keydown", (e) => this.key(e), true);
    addEventListener("keyup", (e) => { if (e.key === "Alt") document.body.classList.remove("show-keys"); });
    addEventListener("blur", () => document.body.classList.remove("show-keys"));
    this.setupDrop();
    addEventListener("beforeunload", (e) => { // SPEC-audio ED-7, UI-10b
      if (!this.leaving && Object.values(this.pages).some((p) => p.unsaved?.())) e.preventDefault();
    });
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
    this.navButtons = buildNav((id) => this.open(id));
  }

  /** Breadcrumb "All tools › Category" on every tool page (UI-2). */
  buildCrumbs() {
    for (const t of tools.filter((x) => !x.href)) {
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
    const own = tools.find((t) => t.id === id)?.href;
    if (own && this.leave(own)) return;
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

  /** Leads to a tool with a document of its own (SPEC-passwords PW-2). That
   * discards what the pages here hold, so it asks first. Returns false to
   * show the dashboard instead: at the start, nothing is shown yet. */
  leave(href) {
    const work = Object.values(this.pages).some((p) =>
      [p, p.source].some((x) => x && (x.file || x.files?.length || x.items?.length || x.list?.length)) || p.source?.folder);
    const stay = this.busy || (this.current?.confirmLeave && !this.current.confirmLeave()) || (work && !confirm(S.leaveLists));
    if (!stay) { this.leaving = true; location.assign(href); }
    else if (this.currentId) history.replaceState(null, "", "#" + this.currentId);
    else return false;
    return true;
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
      const id = pageOf(e.key);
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
    if (p.history && ctrl && !e.altKey && !typing && /^[zy]$/i.test(e.key)) { // UI-10a
      e.preventDefault();
      p.do(e.key.toLowerCase() === "y" || e.shiftKey ? "redo" : "undo");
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

  /** Hands an output to another tool (UX-4). */
  async useIn(id, output) {
    if (this.busy) return;
    try {
      const file = await api.reuse(output.handle);
      this.open(id);
      if (this.currentId !== id) return;
      this.current.source?.toFiles();
      await this.current.take([file]);
    } catch (e) {
      this.current.result?.error(S.failUse, e.message);
    }
  }

  /** Files dropped on the dashboard: asks for the tool (UX-3). Nothing is
   * uploaded before. */
  async dropOnHome(files) {
    const list = toolsFor(files.map((f) => f.name));
    if (!list.length) return this.pages.home.result.error(S.noToolForAll);
    const id = await choose(S.whichTool(files.length === 1 ? files[0].name : S.droppedFiles(files.length)),
      list.map((t) => ({ id: t.id, text: t.category === "images" ? `${t.name} pictures` : t.name, desc: t.desc })), S.cancel);
    if (!id) return;
    this.open(id);
    if (this.currentId !== id) return;
    this.current.source?.toFiles();
    this.current.drop(files);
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
      const home = this.currentId === "home";
      overlay.hidden = this.busy || !home && !this.current.actions || this.target.noDrop;
      overlay.querySelector("[data-drop-text]").textContent = home ? S.dropAny : this.current.dropText || S.dropPdfs;
    });
    addEventListener("dragleave", () => { if (--depth <= 0) { depth = 0; overlay.hidden = true; } });
    addEventListener("dragover", (e) => { if (hasFiles(e)) { e.preventDefault(); e.dataTransfer.dropEffect = this.busy ? "none" : "copy"; } });
    addEventListener("drop", (e) => {
      e.preventDefault();
      depth = 0; overlay.hidden = true;
      if (this.busy) return;
      const files = [...e.dataTransfer.files];
      const p = this.target;
      if (document.querySelector("dialog[open]")) return;
      if (this.currentId === "home") { if (files.length) this.dropOnHome(files); return; } // UX-3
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
