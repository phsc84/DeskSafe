// Run: node --test web/test/*.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { moveUp, moveDown, moveTop, moveBottom, remove, movedMarks } from "../js/lists.js";
import { size, plural, duration, change } from "../js/format.js";

const items = [1, 2, 3, 4, 5];

test("moves", () => {
  const cases = [
    ["up", moveUp, [2], [1, 3, 2, 4, 5], [1]],
    ["up block", moveUp, [3, 2], [1, 3, 4, 2, 5], [1, 2]],
    ["up at top", moveUp, [0, 2], [1, 3, 2, 4, 5], [0, 1]],
    ["down", moveDown, [2], [1, 2, 4, 3, 5], [3]],
    ["down at bottom", moveDown, [4], [1, 2, 3, 4, 5], [4]],
    ["down gaps", moveDown, [1, 3], [1, 3, 2, 5, 4], [2, 4]],
    ["top", moveTop, [4, 2], [3, 5, 1, 2, 4], [0, 1]],
    ["bottom", moveBottom, [0, 2], [2, 4, 5, 1, 3], [3, 4]],
    ["bad indices", moveUp, [-1, 9, 1, 1], [2, 1, 3, 4, 5], [0]],
  ];
  for (const [name, f, sel, want, wantSel] of cases) {
    assert.deepEqual(f(items, sel), [want, wantSel], name);
  }
  assert.deepEqual(items, [1, 2, 3, 4, 5], "input unchanged");
  assert.deepEqual(remove(items, [0, 4, 4]), [2, 3, 4]);
});

test("moved marks", () => {
  assert.deepEqual(movedMarks([1, 3, 4]), [false, false, false]);
  assert.deepEqual(movedMarks([4, 1, 3]), [true, true, true]);
  assert.deepEqual(movedMarks([1, 3, 2]), [false, true, true]);
});

test("formats", () => {
  assert.equal(size(820), "820 B");
  assert.equal(size(1258291), "1.2 MB");
  assert.equal(size(19418000), "19 MB");
  assert.equal(plural(1, "page"), "1 page");
  assert.equal(plural(1240, "page"), "1,240 pages");
  assert.equal(duration(120), "0.1 s");
  assert.equal(duration(125000), "2 min 5 s");
  assert.equal(change(1000, 12), "−98.8 %");
  assert.equal(change(1000, 1001), "+0.1 %");
  assert.equal(change(0, 5), "0.0 %");
});

import { search, tools } from "../js/tools.js";

test("tool search (DB-3)", () => {
  assert.deepEqual(search("").map((t) => t.id), tools.map((t) => t.id));
  assert.deepEqual(search("pdf").length, 3);
  assert.deepEqual(search("shrink").map((t) => t.id), ["compress"]);
  assert.deepEqual(search("DELETE pages").map((t) => t.id), ["pages"]);
  assert.deepEqual(search("Mérge").map((t) => t.id), ["merge"]);
  assert.deepEqual(search("merge nothing"), []);
});
