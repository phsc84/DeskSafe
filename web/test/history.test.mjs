// Undo and redo of the lists (SPEC-webui UI-10a).
import test from "node:test";
import assert from "node:assert/strict";
import { History } from "../js/history.js";

test("undo and redo", () => {
  const h = new History();
  assert.equal(h.undo("a"), null);
  h.push("a"); h.push("b"); // now "c"
  assert.equal(h.undo("c"), "b");
  assert.equal(h.undo("b"), "a");
  assert.equal(h.undo("a"), null);
  assert.equal(h.redo("a"), "b");
  assert.deepEqual([h.canUndo, h.canRedo], [true, true]);
  h.push("b"); // another change ends the redo
  assert.deepEqual([h.canRedo, h.redo("x")], [false, null]);
  h.clear();
  assert.equal(h.canUndo, false);
});

test("at most 100 steps", () => {
  const h = new History();
  for (let i = 0; i < 150; i++) h.push(i);
  assert.equal(h.states().length, 100);
  assert.equal(h.states()[0], 50);
});
