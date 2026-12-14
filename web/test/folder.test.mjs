// Run: node --test web/test/*.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { scanLine, confirmText, permanentText, progressLines, percent, clock, heading, totals } from "../js/foldertext.js";

const scan = { files: 1204, folders: 1, bytes: 1258291, skipped: { "already converted": 3 }, unreadable: 0, noRecycleBin: [], tooMany: false };
const p = { done: 163, total: 412, converted: 158, skipped: 3, failed: 2, recycled: 100, deletedPermanently: 55, kept: 0, before: 1258291, after: 820, etaMs: 110000 };

test("scan line (FR-4, FR-5)", () => {
  assert.equal(scanLine(scan), "1,204 files in 1 folder · 1.2 MB · 3 already converted");
  assert.equal(scanLine({ ...scan, files: 0, unreadable: 2 }), "Nothing to convert · 3 already converted · 2 folders can't be read");
  assert.match(scanLine({ tooMany: true }), /More than 20,000 files/);
});

test("confirmations (FR-12, FR-12a)", () => {
  assert.match(confirmText("convert", scan)[0], /^1,204 originals will be moved to the Recycle Bin/);
  assert.ok(confirmText("convert", scan).some((t) => t.includes("HDR and depth")));
  assert.ok(confirmText("pdfa", scan).some((t) => t.includes("hours")));
  assert.equal(permanentText(scan), null);
  const nas = { ...scan, files: 1, noRecycleBin: [{ drive: "\\\\NAS\\Photos", files: 1 }] };
  assert.doesNotMatch(confirmText("pdfa", nas)[0], /moved to the Recycle Bin/);
  assert.match(permanentText(nas), /^1 original is on a drive without a Recycle Bin \(\\\\NAS\\Photos\)\. It will be deleted permanently/);
});

test("progress (FR-15)", () => {
  assert.equal(percent(p), 39);
  assert.equal(percent({ done: 0, total: 0 }), 0);
  assert.deepEqual(progressLines(p, 72000, true), [
    "Converted 158 · Skipped 3 · Failed 2 · Originals deleted 155",
    "1.2 MB → 820 B · 1 min 12 s elapsed · about 1 min 50 s left",
  ]);
  assert.deepEqual(progressLines({ ...p, converted: 0, etaMs: 0 }, 900, false), ["Converted 0 · Skipped 3 · Failed 2", "1 s elapsed"]);
  assert.equal(clock(3600000 * 2 + 300000), "2 h 5 min");
});

test("summary (FR-20, FR-21)", () => {
  const job = { state: "done", ms: 261000, progress: { ...p, failed: 0 } };
  assert.equal(heading(job), "Done");
  assert.equal(heading({ ...job, progress: { ...p, kept: 1, failed: 0 } }), "Done with problems");
  assert.equal(heading({ ...job, progress: p }), "Done with problems");
  assert.equal(heading({ ...job, state: "failed", error: "Cancelled." }), "Cancelled");
  assert.equal(heading({ ...job, state: "failed", error: "The folder can't be reached any more." }), "Failed");
  assert.deepEqual(totals(job, true), ["158 converted · 3 skipped · 0 failed · 4 min 21 s", "1.2 MB → 820 B",
    "Originals: 100 moved to the Recycle Bin · 55 deleted permanently · 0 kept"]);
  assert.equal(totals(job, false).length, 2);
});
