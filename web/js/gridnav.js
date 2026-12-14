// Selection and keyboard moves of the tile grid (docs/SPEC-preview.md VU-4,
// VU-5), without the page. State: {n, cols, sel: Set, caret, anchor}.

const clamp = (i, n) => Math.max(0, Math.min(n - 1, i));

/** Selects tile i: alone, extending from the anchor, or toggling it. */
export function select(st, i, { extend = false, toggle = false } = {}) {
  if (i < 0 || i >= st.n) return st;
  if (extend && st.anchor >= 0) {
    const [a, b] = [Math.min(st.anchor, i), Math.max(st.anchor, i)];
    return { ...st, sel: new Set(Array.from({ length: b - a + 1 }, (_, k) => a + k)), caret: i };
  }
  if (toggle) {
    const sel = new Set(st.sel);
    if (sel.has(i)) sel.delete(i); else sel.add(i);
    return { ...st, sel, caret: i, anchor: i };
  }
  return { ...st, sel: new Set([i]), caret: i, anchor: i };
}

/** The state after a key, or null when the grid doesn't use it. */
export function key(st, e) {
  if (e.altKey || !st.n) return null; // Alt+arrows move tiles, the page does that
  const ctrl = e.ctrlKey || e.metaKey;
  if (ctrl && (e.key === "a" || e.key === "A")) return { ...st, sel: new Set(Array.from({ length: st.n }, (_, i) => i)) };
  if (ctrl && e.key === " ") return select(st, Math.max(st.caret, 0), { toggle: true });
  const at = st.caret;
  const to = {
    ArrowLeft: at - 1, ArrowRight: at + 1, Home: 0, End: st.n - 1,
    ArrowUp: at - st.cols, ArrowDown: at + st.cols, PageUp: at - 3 * st.cols, PageDown: at + 3 * st.cols,
  }[e.key];
  if (to === undefined) return null;
  let i = at < 0 ? 0 : clamp(to, st.n);
  // Up and down stay in the column; from the last full row, down goes to the
  // end of a shorter last row.
  if (at >= 0 && e.key === "ArrowUp" && to < 0) i = at;
  if (at >= 0 && e.key === "ArrowDown" && to >= st.n && Math.floor(at / st.cols) === Math.floor((st.n - 1) / st.cols)) i = at;
  if (ctrl) return { ...st, caret: i }; // the focus alone
  return select(st, i, { extend: e.shiftKey });
}

/** Where a drop at (x, y) goes: the index before which to insert. rects are
 * the tiles' boxes in order. */
export function dropIndex(rects, x, y) {
  for (let i = 0; i < rects.length; i++) {
    const r = rects[i];
    if (y > r.bottom) continue;
    if (y < r.top) return i; // between two rows
    if (x < (r.left + r.right) / 2) return i;
    const next = rects[i + 1];
    if (!next || next.top > r.top + 1) return i + 1; // end of the row
  }
  return rects.length;
}
