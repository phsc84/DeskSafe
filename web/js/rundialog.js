// The window of a folder run (docs/SPEC-folders.md): confirmations (FR-12,
// FR-12a), progress (section 5) and summary (section 6), all in one modal
// <dialog> inside the page.

import * as api from "./api.js";
import { S } from "./strings.js";
import { confirmText, permanentText, progressLines, percent, heading, totals } from "./foldertext.js";

const MAX_ROWS = 500; // per list (FR-22)

const make = (tag, cls, text) => {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (text !== undefined) el.textContent = text;
  return el;
};

/** A path that is cut at its start, so the file name stays visible. */
function pathLine(text) {
  const el = make("div", "file-path");
  el.append(make("bdi", "", text));
  el.title = text;
  return el;
}

class RunDialog {
  constructor() {
    this.el = document.getElementById("run-dialog");
    this.title = this.el.querySelector("h2");
    this.body = this.el.querySelector("[data-body]");
    this.buttons = this.el.querySelector("[data-buttons]");
    this.open = false;
    this.escape = null;
    this.el.addEventListener("cancel", (e) => { e.preventDefault(); this.escape?.(); });
    // Chrome closes a dialog on a second Esc whatever the page says.
    this.el.addEventListener("close", () => { if (this.open) this.el.showModal(); });
  }

  /** Shows one step: buttons are [text, class, action]; the first `left`
   * ones stand on the left, a status text between them and the rest.
   * Returns the button elements. */
  step(title, body, buttons, { left = 0, escape }) {
    this.title.textContent = title;
    this.body.replaceChildren(...body);
    const els = buttons.map(([text, cls, action]) => {
      const b = make("button", cls, text);
      b.addEventListener("click", action);
      return b;
    });
    this.status = make("span", "spacer");
    this.status.setAttribute("role", "status");
    this.buttons.replaceChildren(...els.slice(0, left), this.status, ...els.slice(left));
    this.escape = escape;
    this.open = true;
    if (!this.el.open) this.el.showModal();
    return els;
  }

  close() {
    this.open = false;
    this.escape = null;
    this.el.close();
  }

  /** Both confirmations: resolves with {permanently}, or null for Back. */
  async confirm(tool, scan) {
    for (;;) {
      const go = await new Promise((done) => {
        const [back] = this.step(S.confirmTitle, confirmText(tool, scan).map((t) => make("p", "", t)),
          [[S.back, "", () => done(false)], [S.goOn, "primary", () => done(true)]], { escape: () => done(false) });
        back.focus();
      });
      if (!go) {
        this.close();
        return null;
      }
      const text = permanentText(scan);
      if (!text) return { permanently: false };
      const answer = await new Promise((done) => {
        const label = make("label", "check");
        const box = make("input");
        box.type = "checkbox";
        label.append(box, make("span", "", S.permanentCheck));
        const [, del, keep] = this.step(S.permanentTitle, [make("p", "", text), label],
          [[S.back, "", () => done("back")], [S.permanentDelete, "danger", () => done("delete")],
            [S.permanentKeep, "primary", () => done("keep")]], { left: 1, escape: () => done("back") });
        del.disabled = true;
        box.addEventListener("change", () => { del.disabled = !box.checked; });
        keep.focus();
      });
      if (answer !== "back") return { permanently: answer === "delete" };
    }
  }

  /** Runs the job with the progress window, then shows the summary; resolves
   * with the finished job when the window is closed. */
  async run(tool, request) {
    const deleting = request.deleteOriginals;
    const tab = document.title;
    const bar = make("span", "progress determinate");
    bar.setAttribute("role", "progressbar");
    bar.setAttribute("aria-label", S.runTitle[tool]);
    bar.setAttribute("aria-valuemin", "0");
    bar.setAttribute("aria-valuemax", "100");
    const fill = bar.appendChild(make("i"));
    const n = make("span", "rd-count", S.runPreparing);
    const line = make("div", "rd-line");
    line.append(bar, n);
    const current = make("div");
    const counters = make("p"), times = make("p", "muted");

    let id = null, wanted = false;
    const cancel = () => { // FR-17
      wanted = true;
      button.disabled = true;
      button.textContent = S.cancelling;
      if (id) api.cancelJob(id).catch(() => {});
    };
    const [button] = this.step(S.runTitle[tool], [line, current, counters, times],
      [[S.cancel, "", cancel]], { escape: cancel });
    button.focus();

    const start = Date.now();
    let job;
    try {
      job = await api.runJob(request, (x) => { id = x; if (wanted) cancel(); }, ({ progress: p }) => {
        if (!p) return;
        const pct = percent(p);
        fill.style.width = pct + "%";
        bar.setAttribute("aria-valuenow", String(pct));
        n.textContent = S.runCount(p.done, p.total, pct);
        current.replaceChildren(pathLine(p.current || " "));
        [counters.textContent, times.textContent] = progressLines(p, Date.now() - start, deleting);
        document.title = S.tabProgress(pct); // FR-16
      }, { interval: 500 }); // FR-19
    } catch (e) {
      this.close();
      throw e;
    } finally {
      document.title = tab;
    }
    job.progress ||= { converted: 0, skipped: 0, failed: 0, recycled: 0, deletedPermanently: 0, kept: 0 };
    await this.summary(job, deleting);
    return job;
  }

  async summary(job, deleting) {
    const p = job.progress;
    const body = totals(job, deleting).map((t) => make("p", "", t));
    if (heading(job) === S.sumFailed) body.unshift(make("p", "rd-error", job.error));
    const lists = make("div", "rd-lists");
    body.push(lists);
    const closed = new Promise((done) => {
      const reveal = () => api.reveal(job.output.handle).catch(() => {});
      const report = async () => {
        try {
          const r = await api.saveReport(job.id);
          if (r.output) this.status.textContent = S.reportSaved(r.output.name);
        } catch (e) {
          this.status.textContent = S.failReport;
          this.status.title = e.message;
        }
      };
      const els = this.step(heading(job), body,
        [[S.showInExplorer, "", reveal], [S.saveReport, "", report], [S.close, "primary", done]],
        { left: 2, escape: done });
      els[2].focus();
    });
    for (const group of ["failed", "kept", "skipped"]) {
      if (p[group]) lists.append(this.group(job.id, group, p[group]));
    }
    await closed;
    this.close();
  }

  /** One problem list (FR-22); its rows are loaded when it is first open. */
  group(id, group, total) {
    const d = make("details");
    d.append(make("summary", "", S.groupTitle(S.groups[group], total)));
    const load = async () => {
      d.removeEventListener("toggle", load);
      const ul = make("ul");
      d.append(ul);
      try {
        const r = await api.jobResults(id, group, MAX_ROWS);
        r.rows.sort((a, b) => a.reason.localeCompare(b.reason)); // by reason; paths stay in order
        ul.append(...r.rows.map((row) => {
          const li = make("li");
          li.append(pathLine(row.path), make("span", "", row.reason));
          return li;
        }));
        if (r.total > r.rows.length) d.append(make("p", "muted", S.sumMore(r.total - r.rows.length)));
      } catch {
        d.append(make("p", "muted", S.failResults));
      }
    };
    d.addEventListener("toggle", load);
    d.open = group !== "skipped";
    return d;
  }
}

let dialog;
export const runDialog = () => (dialog ||= new RunDialog());
