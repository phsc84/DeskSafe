// Run: node --test web/test/*.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { select, key, dropIndex } from "../js/gridnav.js";
import { Thumbs } from "../js/thumbs.js";
import { moveTo } from "../js/lists.js";

const st = (over = {}) => ({ n: 10, cols: 4, sel: new Set(), caret: -1, anchor: -1, ...over });
const sel = (s) => [...s.sel].sort((a, b) => a - b);

test("tile selection (VU-4)", () => {
  let s = select(st(), 2);
  assert.deepEqual([sel(s), s.caret], [[2], 2]);
  s = select(s, 5, { extend: true });
  assert.deepEqual([sel(s), s.caret, s.anchor], [[2, 3, 4, 5], 5, 2]);
  s = select(s, 1, { extend: true }); // from the anchor, the other way
  assert.deepEqual(sel(s), [1, 2]);
  s = select(s, 8, { toggle: true });
  s = select(s, 1, { toggle: true });
  assert.deepEqual(sel(s), [2, 8]);
  assert.equal(select(s, 99), s);
});

test("tile keys (VU-5)", () => {
  const at = (i, k, more = {}) => key(st({ caret: i, anchor: i, sel: new Set([i]) }), { key: k, ...more });
  const caret = (i, k) => at(i, k).caret;
  assert.equal(key(st(), { key: "ArrowRight" }).caret, 0); // nothing focused yet
  assert.deepEqual([caret(1, "ArrowDown"), caret(5, "ArrowUp"), caret(1, "ArrowUp")], [5, 1, 1]);
  assert.equal(caret(7, "ArrowDown"), 9); // the last row is shorter
  assert.equal(caret(8, "ArrowDown"), 8);
  assert.deepEqual([caret(0, "ArrowLeft"), caret(9, "ArrowRight"), caret(4, "Home"), caret(4, "End")], [0, 9, 0, 9]);
  assert.deepEqual(sel(at(2, "ArrowDown", { shiftKey: true })), [2, 3, 4, 5, 6]);
  const moved = at(2, "ArrowRight", { ctrlKey: true });
  assert.deepEqual([sel(moved), moved.caret], [[2], 3]);
  assert.deepEqual(sel(key(moved, { key: " ", ctrlKey: true })), [2, 3]);
  assert.equal(at(2, "a", { ctrlKey: true }).sel.size, 10);
  assert.equal(at(2, "ArrowLeft", { altKey: true }), null);
  assert.equal(at(2, "x"), null);
  assert.equal(key(st({ n: 0 }), { key: "End" }), null);
});

test("where a drop goes (VU-7)", () => {
  // Two rows of three, 100 × 100, 10 apart; the last row has two.
  const r = [0, 1, 2, 3, 4].map((i) => {
    const left = (i % 3) * 110, top = Math.floor(i / 3) * 110;
    return { left, top, right: left + 100, bottom: top + 100 };
  });
  assert.equal(dropIndex(r, 10, 50), 0);
  assert.equal(dropIndex(r, 80, 50), 1);
  assert.equal(dropIndex(r, 400, 50), 3); // right of the first row
  assert.equal(dropIndex(r, 10, 105), 3); // between the rows
  assert.equal(dropIndex(r, 10, 150), 3);
  assert.equal(dropIndex(r, 300, 150), 5);
  assert.equal(dropIndex(r, 10, 900), 5);
});

test("moving a block to a place", () => {
  const items = ["a", "b", "c", "d", "e"];
  assert.deepEqual(moveTo(items, [0, 1], 4), [["c", "d", "a", "b", "e"], [2, 3]]);
  assert.deepEqual(moveTo(items, [3, 1], 0), [["b", "d", "a", "c", "e"], [0, 1]]);
  assert.deepEqual(moveTo(items, [1, 2], 2), [items, [1, 2]]); // onto itself
  assert.deepEqual(moveTo(items, [0], 5), [["b", "c", "d", "e", "a"], [4]]);
});

test("loading previews (PV-6, VU-8)", async () => {
  const started = [], aborted = [], ready = [], freed = [];
  const waiting = new Map();
  const t = new Thumbs((item, signal) => new Promise((ok, no) => {
    started.push(item.key);
    waiting.set(item.key, { ok, no });
    signal.addEventListener("abort", () => { aborted.push(item.key); no(new Error("aborted")); });
  }), (k, r) => ready.push([k, r.url || r.error]), (u) => freed.push(u));
  const want = (...keys) => t.want(keys.map((key) => ({ key })));
  const tick = () => new Promise((r) => setTimeout(r));

  want(..."abcdefghij");
  assert.equal(started.join(""), "abcdef"); // six at a time
  want(..."jfgh"); // scrolled: j is in view now, the others aren't wanted
  assert.equal(aborted.join(""), "abcde");
  assert.equal(started.join(""), "abcdefjgh");
  waiting.get("j").ok("url-j");
  waiting.get("f").no(new Error("broken"));
  await tick();
  assert.deepEqual(ready, [["j", "url-j"], ["f", "broken"]]); // nothing for the cancelled ones
  want(..."jf");
  assert.equal(started.length, 9); // both are known, the failure too
  t.clear();
  assert.deepEqual(freed, ["url-j"]);
  assert.equal(t.get("j"), undefined);

  // Tiles in view push others aside, the least urgent first, and only as
  // many as they need.
  started.length = aborted.length = 0;
  want(..."abcdef");
  t.want([..."xyabcdef"].map((key) => ({ key })), 2);
  assert.equal(aborted.join(""), "fe");
  assert.equal(started.join(""), "abcdefxy");
});
