// What folder runs say (docs/SPEC-folders.md FR-4, FR-12, FR-20, FR-21):
// texts built from scans and counters, without touching the page.

import { S } from "./strings.js";
import { size, plural, count, duration } from "./format.js";

/** The line under the options: what a scan found. */
export function scanLine(scan) {
  if (scan.tooMany) return S.scanTooMany;
  const parts = [scan.files
    ? S.scanFound(plural(scan.files, S.unitFile), plural(scan.folders, S.unitFolder), size(scan.bytes))
    : S.scanNothing];
  for (const [reason, n] of Object.entries(scan.skipped || {})) parts.push(`${count(n)} ${reason}`);
  if (scan.unreadable) parts.push(S.scanUnreadable(plural(scan.unreadable, S.unitFolder)));
  return parts.join(" · ");
}

/** The paragraphs of the first confirmation (FR-12). */
export function confirmText(tool, scan) {
  const n = plural(scan.files, S.unitOriginal);
  return [scan.noRecycleBin?.length ? S.confirmNoBin(n) : S.confirmBin(n), S.confirmKept, ...S.confirmNotes[tool]];
}

/** The second confirmation (FR-12a), or null when every drive has a bin. */
export function permanentText(scan) {
  const drives = scan.noRecycleBin || [];
  if (!drives.length) return null;
  const n = drives.reduce((a, d) => a + d.files, 0);
  return S.permanentText(n, plural(n, S.unitOriginal), drives.map((d) => d.drive).join(", "));
}

export const percent = (p) => (p.total ? Math.floor((100 * p.done) / p.total) : 0);

/** The lines of the progress window (FR-15). */
export function progressLines(p, elapsedMs, deleting) {
  let counters = S.runCounters(count(p.converted), count(p.skipped), count(p.failed));
  if (deleting) counters += S.runDeleted(count(p.recycled + p.deletedPermanently));
  const last = [];
  if (p.converted) last.push(`${size(p.before)} → ${size(p.after)}`);
  last.push(S.runElapsed(clock(elapsedMs)));
  if (p.etaMs) last.push(S.runLeft(clock(p.etaMs)));
  return [counters, last.join(" · ")];
}

/** "12 s", "4 min 21 s", "2 h 5 min": whole seconds, for running times. */
export function clock(ms) {
  const s = Math.round(ms / 1000);
  if (s < 60) return `${s} s`;
  if (s < 3600) return `${Math.floor(s / 60)} min ${s % 60} s`;
  return `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min`;
}

/** Heading of the summary (FR-20). */
export function heading(job) {
  if (job.error === "Cancelled.") return S.sumCancelled;
  if (job.state !== "done") return S.sumFailed;
  return job.progress.failed || job.progress.kept ? S.sumProblems : S.sumDone;
}

/** Totals of the summary (FR-21). */
export function totals(job, deleting) {
  const p = job.progress;
  const time = job.ms < 60000 ? duration(job.ms) : clock(job.ms);
  const lines = [S.sumTotals(count(p.converted), count(p.skipped), count(p.failed), time)];
  if (p.converted) lines.push(`${size(p.before)} → ${size(p.after)}`);
  if (deleting && p.converted) {
    const list = [];
    if (p.recycled || !p.deletedPermanently) list.push(S.sumRecycled(count(p.recycled)));
    if (p.deletedPermanently) list.push(S.sumDeleted(count(p.deletedPermanently)));
    list.push(S.sumKept(count(p.kept)));
    lines.push(S.sumOriginals(list.join(" · ")));
  }
  return lines;
}
